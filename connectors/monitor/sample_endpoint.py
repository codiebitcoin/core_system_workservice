"""Cluster-local read-only adapter. No timer, SQL input, raw log response or write API."""
import hmac
import json
import os
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path

import collect


def sample(source, reader):
    env = source["environment"]
    options = dict(reader, collectorNamespaces=source["namespaces"],
                   collectorChecks=source.get("checks", []), collectorLogTable=source["logTable"])
    collect.NS[env] = tuple(options["collectorNamespaces"])
    stats, items = collect.clickhouse(env, options)
    stats.setdefault("status", "ok")
    return dict(source=source["name"], environment=env, namespaces=source["namespaces"],
                stats=stats, items=items)


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def do_GET(self):
        if self.path != self.server.path:
            return self.send_error(404)
        if not hmac.compare_digest(self.headers.get("Authorization", "").encode(), self.server.auth):
            return self.send_error(403)
        try:
            data = json.dumps(sample(self.server.source, self.server.reader), separators=(",", ":")).encode()
        except Exception:
            return self.send_error(503)
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Cache-Control", "no-store")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)


def serve():
    conf = json.loads(Path(os.environ["CONFIG"]).read_text())
    token = os.environ["SAMPLE_TOKEN"]
    if len(token) < 32 or not conf["path"].startswith("/") or not conf["source"]["namespaces"]:
        raise ValueError("invalid sample binding")
    with HTTPServer(("", conf["port"]), Handler) as server:
        server.reader = dict(url=conf["endpoint"], username=conf["reader"],
                             password=os.environ["READER_PASSWORD"])
        server.source = conf["source"]
        server.path = conf["path"]
        server.auth = ("Bearer " + token).encode()
        server.serve_forever()


if __name__ == "__main__":
    serve()
