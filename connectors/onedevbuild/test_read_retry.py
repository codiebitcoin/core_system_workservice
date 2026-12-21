import unittest
from unittest.mock import Mock, call, patch
from urllib.error import HTTPError, URLError
from urllib.request import Request
from read_retry import with_read_retry


class ReadRetry(unittest.TestCase):
    def setUp(self):
        self.r = Request("https://ci.invalid/api/builds")

    @patch("read_retry.time.sleep")
    def test_read_recovers(self, sleep):
        send = Mock(side_effect=[URLError("down"), TimeoutError(), [1]])
        self.assertEqual(with_read_retry(self.r, send), [1])
        self.assertEqual(sleep.call_args_list, [call(1), call(2)])

    @patch("read_retry.time.sleep")
    def test_finite(self, sleep):
        send = Mock(side_effect=TimeoutError())
        with self.assertRaises(TimeoutError):
            with_read_retry(self.r, send)
        self.assertEqual(send.call_count, 3)

    def test_no_write_or_auth_retry(self):
        for data in (None, b"rebuild"):
            send = Mock(side_effect=HTTPError("", 403, "denied", {}, None) if data is None else TimeoutError())
            self.r.data = data
            with self.assertRaises(OSError):
                with_read_retry(self.r, send)
            send.assert_called_once()

    @patch("read_retry.time.sleep")
    def test_provider_client_boundaries(self, sleep):
        from build_client import OneDev
        client = OneDev("https://ci.invalid", "fixture")
        with patch.object(client, "_send", side_effect=[TimeoutError(), {"number": 14}]) as send:
            self.assertEqual(client.build(8), {"number": 14})
            self.assertEqual(send.call_count, 2)
        with patch.object(client, "_send", side_effect=TimeoutError()) as send:
            with self.assertRaises(TimeoutError):
                client.rebuild(dict(id=8))
            send.assert_called_once()

    def test_permanent_and_slow_provider(self):
        from ssl import SSLCertVerificationError
        for error, label in [(URLError(SSLCertVerificationError()), "certificate"),
                             (HTTPError("", 429, "", {"Retry-After":"60"}, None), "http-429")]:
            send = Mock(side_effect=error)
            metrics = {}
            with self.assertRaises(OSError):
                with_read_retry(self.r, send, metrics=metrics)
            send.assert_called_once()
            self.assertEqual(metrics["cause"], label)
            self.assertTrue(metrics["failed"])
