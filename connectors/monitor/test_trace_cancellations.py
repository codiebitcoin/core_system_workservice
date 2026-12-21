import json
import unittest
from unittest.mock import patch

import collect


class CancellationContract(unittest.TestCase):
    def setUp(self):
        self.rule = dict(kind="client-cancellation", namespace="lab", service="worker",
                         traceField="request_id", resourceField="handle", acquired="take",
                         released="release", disconnect="client left", completed="done")
        self.events = [
            (dict(msg="take", handle="A"), "INFO"),
            (dict(msg="client left"), "WARN"),
            (dict(msg="cancel", error="dial: context canceled"), "ERROR"),
            (dict(msg="release", handle="A"), "INFO"),
            (dict(msg="done"), "DEBUG"),
        ]

    def test_all_evidence_required(self):
        self.assertTrue(collect.clean_disconnect(self.events, self.rule, 1))
        for i in range(len(self.events)):
            self.assertFalse(collect.clean_disconnect(self.events[:i] + self.events[i+1:], self.rule, 1))
        for extra in [(dict(msg="failure", status=503), "INFO"), (dict(msg="HTTP 500"), "WARN"),
                      (dict(msg="server canceled"), "INFO"), (dict(msg="oops"), "ERROR"),
                      (dict(msg="take", handle="B"), "DEBUG"), (dict(msg="timeout"), "PANIC"),
                      (dict(msg="release", handle="unknown"), "INFO")]:
            self.assertFalse(collect.clean_disconnect(self.events+[extra], self.rule, 1))
        self.assertFalse(collect.clean_disconnect(self.events, self.rule, 2))

    def test_contract_scoped_query_and_fail_open(self):
        table = dict(Database="db", Table="logs", Timestamp="ts", Namespace="ns", Service="service",
                     Level="lvl", Message="msg", Minutes=5, MaxRows=5)
        binding = dict(collectorLogTable=table, collectorChecks=[self.rule], collectorNamespaces=["lab"])
        candidate = dict(ns_="lab", app_="worker", level_="ERROR", at_="1790000000100",
                         message_=json.dumps(dict(request_id="valid_id", error="context canceled")))
        evidence = []
        for event, level in self.events:
            d = dict(request_id="valid_id", **event)
            row = {"severity_": level}
            for i,k in enumerate(("request_id", "handle", "msg", "message", "error", "err", "level",
                                  "status", "statusCode", "http_status", "code")):
                row["f"+str(i)] = json.dumps(d[k]) if k in d else ""
            evidence.append(row)

        def run(sample, detail):
            def read(c, path, query):
                if b"system.columns" in query:
                    return {"data": [dict(name=x) for x in ("ts","ns","service","lvl","msg")]}
                if b"count()" in query:
                    return {"data": [dict(n=10, boundary=1790000010)]}
                if b"JSONExtractString" in query:
                    self.assertIn(b"toDateTime(1790000010)", query)
                    self.assertIn(b"IN ('valid_id')", query)
                    if detail is None:
                        raise TimeoutError()
                    return {"data": detail}
                return {"data": sample}
            with patch.object(collect, "request", side_effect=read):
                return collect.clickhouse("any", binding)

        stats, findings = run([candidate], evidence)
        self.assertEqual((stats.get("confirmedCancellations"), findings), (1, []))
        for sample, trace in [([candidate], []), ([candidate], evidence[:-1]),
                              ([candidate], evidence*11), ([candidate]*6, evidence),
                              ([dict(candidate, app_="elsewhere")], evidence),
                              ([dict(candidate, message_=candidate["message_"].replace("valid_id","bad'id"))], evidence)]:
            self.assertTrue(run(sample, trace)[1])
        stats, findings = run([candidate], None)
        self.assertTrue(stats["partial"] and findings)
        self.assertNotIn("valid_id", str(findings))
