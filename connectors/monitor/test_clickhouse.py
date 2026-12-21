import unittest
from unittest.mock import patch
import collect


class ClickHouseSource(unittest.TestCase):
    def setUp(self):
        self.binding = dict(Database="telemetry", Table="rows", Service="app", Namespace="scope",
                            Timestamp="ts", Message="body", Level="severity", Minutes=3, MaxRows=2)
        self.config = {"collectorNamespaces": ["lab"], "collectorLogTable": self.binding}
        self.cols = {"data": [{"name": col} for col in ["app", "scope", "ts", "body", "severity"]]}

    def test_evidence_with_no_raw_log(self):
        def query(c, _, sql):
            if b"system.columns" in sql:
                return self.cols
            self.assertIn(b"FROM `telemetry`.`rows`", sql)
            self.assertIn(b"IN ('lab')", sql)
            if b"count()" in sql:
                return {"data": [{"n": 4}]}
            return {"data": [dict(ns_="lab", app_="worker", message_="panic: sensitive",
                                  level_="ERROR", at_="1780000000111")]}
        with patch.object(collect, "request", query):
            _, stats, rows = collect.probe(("clickhouse-staging", self.config))
        self.assertEqual(stats["status"], "ok")
        self.assertEqual(rows[0]["rule"], "panic")
        self.assertTrue(rows[0]["observedAt"].endswith("+00:00"))
        self.assertNotIn("sensitive", str(rows))

    def test_invalid_identifier_or_empty_window_is_not_success(self):
        with patch.object(collect, "request", side_effect=[self.cols, {"data":[{"n":0}]}]):
            self.assertEqual(collect.probe(("clickhouse-staging", self.config))[1]["status"], "empty-log-window")
        self.binding["Table"] = "suffix; DROP"
        with patch.object(collect,"request") as query:
            self.assertEqual(collect.probe(("clickhouse-staging", self.config))[1]["status"], "unsupported-log-binding")
            query.assert_not_called()

    def test_timeout_and_filter(self):
        for message in ("context deadline exceeded", "i/o timeout", "upstream timed out",
                        "Client.Timeout exceeded", "请求超时", "request timeout"):
            self.assertEqual(collect.classify(message, "ERROR"), "network")
            self.assertEqual(collect.classify(message, "INFO"), "unclassified")
        self.assertEqual(collect.classify("timeoutSeconds=15", "INFO"), "unclassified")

    def test_scoped_adapter(self):
        import json
        from io import BytesIO
        binding = dict(transport="observations-v1", url="https://logs.invalid/reader",
                       username="source", password="test", collectorNamespaces=["lab"])
        item = dict(environment="lab", namespace="lab", service="svc", frame="",
                    count=1, observedAt="2026-01-01T00:01:00Z", rule="network", raw="private")
        result = dict(source="source", environment="lab", namespaces=["lab"],
                      stats=dict(status="ok", logs=3, sampled=1), items=[item])
        def read():
            with patch.object(collect.urllib.request, "build_opener") as client:
                client.return_value.open.return_value = BytesIO(json.dumps(result).encode())
                return collect.clickhouse("lab", binding)
        self.assertNotIn("private", str(read()))
        self.assertEqual(len(read()[1]), 1)
        item["namespace"] = "elsewhere"
        self.assertEqual(read()[1], [])
        result["source"] = "different"
        self.assertEqual(read()[0]["status"], "provider-mismatch")
        binding["url"] = "http://logs.invalid/"
        self.assertEqual(read()[0]["status"], "unsupported-log-binding")
