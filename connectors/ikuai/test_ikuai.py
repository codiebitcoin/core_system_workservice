import json
import os
import subprocess
import unittest
from unittest.mock import MagicMock, patch

import ikuai


HOST = "http://192.168.10.1/"
MAC = "02:00:00:00:00:01"
IP = "192.168.10.5"


def query(data, op="dhcp-lookup"):
    return ikuai.execute({"op": op, "payload": data})


def reply(rows):
    return {"total": len(rows), "data": rows}


@patch.dict(os.environ, {"IKUAI_ENDPOINT": HOST}, clear=True)
class Tests(unittest.TestCase):
    def test_no_injected_config_or_write(self):
        with patch.object(ikuai.Gateway, "request") as request:
            for extra in ("endpoint", "session", "action", "token", "allowWrite", "method"):
                with self.assertRaises(ikuai.Unsupported):
                    query({"ip": IP, extra: "untrusted"})
            for op in ("add", "dhcp-edit", "dhcp-delete", "arp-add", "anything"):
                with self.assertRaises(ikuai.Unsupported):
                    query({"ip": IP}, op)
            with self.assertRaises(ikuai.Unsupported):
                ikuai.execute({"op": "gateway-check", "runtime": {"url": HOST}})
            request.assert_not_called()

    def test_reject_empty_queries_or_partial_plans(self):
        for params, op in [({}, "dhcp-lookup"), ({"mac": MAC}, "dhcp-plan"),
                           ({"ip": IP}, "dhcp-plan"), ({"mac": "ff:ff:ff:ff:ff:ff"}, "dhcp-lookup")]:
            with self.assertRaises(ikuai.Unsupported):
                query(params, op)

    @patch.object(ikuai.Gateway, "request")
    def test_filtered_read(self, request):
        request.side_effect = [reply([{"mac_addr": MAC, "ip_addr": IP, "hostname": "sensitive"},
                                     {"mac": "02:ff:ff:ff:ff:ff", "ip": "192.168.10.99"}]),
                               reply([{"mac": MAC.replace(":", "-"), "ip": IP}])]
        result = query({"mac": MAC})
        self.assertEqual(result["matches"], [{"ip": IP, "macSuffix": "00:00:01", "lease": True, "static": True}])
        for value in ("hostname", "sensitive", MAC, "192.168.10.99"):
            self.assertNotIn(value, json.dumps(result))
        self.assertEqual([call.args[0]["action"] for call in request.call_args_list], ["show", "show"])

    @patch.object(ikuai.Gateway, "request")
    def test_previews(self, request):
        pair = {"ip": IP, "mac": MAC}
        other = {"ip": IP, "mac": "02:00:01:00:00:01"}  # same masked suffix
        for leases, fixed, state in [([], [pair], "already-bound"), ([pair], [], "manual-review"),
                                     ([], [], "manual-review"), ([other], [pair], "conflict"),
                                     ([], [dict(pair, ip="192.168.10.7")], "conflict")]:
            request.side_effect = [reply(leases), reply(fixed)]
            result = query(pair, "dhcp-plan")
            self.assertEqual(result["state"], state)
            self.assertFalse(result["changed"])

    def test_truncated_not_free(self):
        with patch.object(ikuai.Gateway, "request", return_value={"data": [], "total": 1}):
            with self.assertRaises(ikuai.Unsupported):
                query({"ip": IP, "mac": MAC}, "dhcp-plan")

    @patch("http.client.HTTPConnection")
    def test_no_credentials_or_transport_approval(self, http):
        with self.assertRaises(ikuai.Unsupported):
            query({"ip": IP})
        os.environ["IKUAI_SESSION"] = "fixture-for-testing-only"
        with self.assertRaises(ikuai.Unsupported):
            query({"ip": IP})
        http.return_value.request.assert_not_called()

    @patch("http.client.HTTPConnection")
    def test_no_redirect_or_error_leak(self, http):
        os.environ.update(IKUAI_ALLOW_PRIVATE_HTTP="1", IKUAI_SESSION="fixture-for-testing-only")
        response = http.return_value.getresponse.return_value
        response.status = 302
        with self.assertRaises(ikuai.Unsupported):
            query({"ip": IP})
        self.assertEqual(http.return_value.request.call_count, 1)
        response.status = 200
        response.read.return_value = b'{"Result":-1,"ErrMsg":"fixture-for-testing-only"}'
        with self.assertRaises(ikuai.Unsupported) as issue:
            query({"ip": IP})
        self.assertNotIn("fixture", str(issue.exception))

    @patch("http.client.HTTPConnection")
    def test_probe_no_cookie(self, http):
        response = http.return_value.getresponse.return_value
        response.status = 200
        response.getheader.return_value = "text/html"
        result = query({}, "gateway-check")
        self.assertEqual(result, {"loginPageHTTP": 200, "authenticated": False, "changed": False})
        http.return_value.request.assert_called_once_with("GET", "/login")

    def test_cli_mismatched_op(self):
        result = subprocess.run(["./ikuai.py", "dhcp-lookup", "--payload-file", "-"],
                                input=b'{"op":"gateway-check"}', capture_output=True, check=True)
        self.assertFalse(json.loads(result.stdout)["ok"])
        self.assertEqual(result.stderr, b"")


if __name__ == "__main__":
    unittest.main()
