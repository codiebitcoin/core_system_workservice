"""Retry bounded, read-only requests. Diagnostics never include URLs or payloads."""
import http.client
import socket
import ssl
import time
import urllib.error


def classify_failure(exc):
    if isinstance(exc, urllib.error.HTTPError):
        return "http-%d" % exc.code, exc.code in (408, 429, 500, 502, 503, 504)
    cause = exc.reason if isinstance(exc, urllib.error.URLError) else exc
    if isinstance(cause, ssl.SSLCertVerificationError):
        return "certificate", False
    for kind, name in ((socket.gaierror, "dns"), (TimeoutError, "timeout"),
                       (ConnectionRefusedError, "refused"), (ConnectionResetError, "reset"),
                       (ssl.SSLError, "tls"), (http.client.IncompleteRead, "incomplete")):
        if isinstance(cause, kind):
            return name, True
    return "connection", True


def with_read_retry(request, send, delays=(1, 2), metrics=None):
    if request.get_method() != "GET" or request.data is not None:
        return send(request)
    if metrics is None:
        metrics = {}
    attempts = iter(delays)
    while True:
        metrics["attempts"] = metrics.get("attempts", 0) + 1
        try:
            result = send(request)
        except (urllib.error.URLError, TimeoutError, ConnectionError, socket.gaierror,
                ssl.SSLError, http.client.IncompleteRead) as exc:
            cause, transient = classify_failure(exc)
            metrics.update(cause=cause, transient=transient)
            delay = next(attempts, None)
            if isinstance(exc, urllib.error.HTTPError):
                # Respect the provider's deadline, including HTTP date values.
                if exc.headers and exc.headers.get("Retry-After"):
                    delay = None
                exc.close()
            if delay is None or not transient:
                metrics["failed"] = True
                raise
            metrics["retries"] = metrics.get("retries", 0) + 1
            time.sleep(delay)
        else:
            return result
