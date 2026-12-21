"""Back off within a read. Never retry a workflow, rebuild or other write."""
import http.client
import time
import urllib.error


def with_read_retry(request, send, delays=(1, 2)):
    if request.get_method() != "GET" or request.data is not None:
        return send(request)
    attempts = iter(delays)
    while True:
        try:
            return send(request)
        except (urllib.error.URLError, TimeoutError, ConnectionError, http.client.IncompleteRead) as exc:
            if isinstance(exc, urllib.error.HTTPError):
                exc.close()
                if exc.code not in (408, 429, 500, 502, 503, 504):
                    raise
                # Defer long or date-based provider cool-downs to the next tick.
                if exc.headers and exc.headers.get("Retry-After"):
                    raise
            delay = next(attempts, None)
            if delay is None:
                raise
            time.sleep(delay)
