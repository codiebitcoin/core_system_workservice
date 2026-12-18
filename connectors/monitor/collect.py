"""Read-only upstream adapters. Stdin is private. Only counts and enumerated findings leave this process."""
import base64
import concurrent.futures
import hashlib
import json
import os
import re
import subprocess
import sys
import tempfile
import urllib.error
import urllib.parse
import urllib.request

NS = {"test": ("test", "dev", "test-dev", "third-test"),
      "pressure": ("pressure", "dev", "test", "test-a", "test-b", "test-dev")}
ERRORS = (("panic", r"(?i)panic:|fatal error:|runtime error:|uncaught exception"),
          ("schema", r"(?i)Data too long for column|SQLSTATE\[22001\]|Error 1406"),
          ("database", r"(?i)deadlock found|too many connections|unknown column|duplicate entry"),
          ("network", r"(?i)connection refused|no such host|context deadline exceeded|upstream timed out"),
          ("server-error", r"(?i)\b(?:ERROR|FATAL|SEVERE)\b|\bstatus[= :]+5\d\d\b"))
FAILURES = {"CrashLoopBackOff", "ImagePullBackOff", "ErrImagePull", "CreateContainerConfigError", "OOMKilled"}


def token(s):
    return bool(re.fullmatch(r"[a-z0-9][-a-z0-9.]{0,119}", s or ""))


def allowed(env, ns):
    return token(ns) and (env == "bi" or ns in NS.get(env, ()))


def classify(text):
    for label, pattern in ERRORS:
        if re.search(pattern, text):
            return label
    return "unclassified"


def frame(text):
    m = re.search(r"\b((?:internal|pkg)/(?:[A-Za-z0-9_-]+/)*[A-Za-z0-9_-]+\.go:[1-9]\d{0,5})\b", text)
    return m[1][:150] if m else ""


def finding(env, ns, service, rule, count, location=""):
    if not allowed(env, ns) or not token(service):
        return []
    return [dict(environment=env, namespace=ns, service=service, rule=rule, count=count, frame=location)]


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args, **kw):
        return None


def request(c, path, body=None):
    basic = base64.b64encode((c["username"] + ":" + c["password"]).encode()).decode()
    req = urllib.request.Request(c["url"] + path, data=body, headers={
        "Authorization": "Basic " + basic, "Content-Type": "application/json", "kbn-xsrf": "true"})
    with urllib.request.build_opener(NoRedirect(), urllib.request.ProxyHandler({})).open(req, timeout=15) as resp:
        return json.load(resp)


def elk(env, c):
    filters = [{"range": {"@timestamp": {"gte": "now-5m", "lt": "now"}}},
               {"terms": {"kubernetes.namespace.keyword": list(NS[env])}}]
    samples = {"top_hits": {"size": 3, "_source": ["message", "log.level"],
                            "sort": [{"@timestamp": "desc"}]}}
    errors = {"filter": {"bool": {"should": [
        {"match": {"message": "error fatal panic exception"}},
        {"terms": {"log.level.keyword": ["error", "ERROR", "fatal", "FATAL"]}}],
        "minimum_should_match": 1}}, "aggs": {"samples": samples}}
    query = {"size": 0, "track_total_hits": True, "query": {"bool": {"filter": filters}},
             "aggs": {"namespaces": {"terms": {"field": "kubernetes.namespace.keyword", "size": 20},
                       "aggs": {"services": {"terms": {"field": "_index", "size": 256}, "aggs": {"errors": errors}}}}}}
    j = request(c, "/api/console/proxy?path=*%2F_search&method=POST", json.dumps(query).encode())
    stats = dict(logs=j["hits"]["total"]["value"], indices=0, errorMatches=0, partial=bool(
        j.get("timed_out") or j.get("_shards", {}).get("failed")))
    findings = []
    for bucket in j["aggregations"]["namespaces"]["buckets"]:
        stats["partial"] |= bool(bucket["services"].get("sum_other_doc_count"))
        for index in bucket["services"]["buckets"]:
            stats["indices"] += 1
            n = index["errors"]["doc_count"]
            stats["errorMatches"] += n
            if not n:
                continue
            service = re.sub(r"-\d{4}\.\d{2}\.\d{2}$", "", index["key"])
            msgs = [str(h["_source"].get("message", "")) for h in index["errors"]["samples"]["hits"]["hits"]]
            kind = next((k for k, pat in ERRORS if any(re.search(pat, x) for x in msgs)), "unclassified")
            if kind in ("panic", "schema") or (kind != "unclassified" and n >= 5 and n * 100 >= index["doc_count"]):
                findings += finding(env, bucket["key"], service, kind, n, frame("\n".join(msgs)))
    return stats, findings


def grafana(env, c):
    if request(c, "/api/health").get("database") != "ok":
        return {"status": "database-unhealthy"}, []
    uid = next(x["uid"] for x in request(c, "/api/datasources") if x["type"] == "prometheus")
    url = "/api/datasources/proxy/uid/" + urllib.parse.quote(uid, safe="") + "/api/v1/query?query="
    selector = 'alertstate="firing"'
    if env != "bi":
        selector += ',namespace=~"' + "|".join(NS[env]) + '"'
    rows = request(c, url + urllib.parse.quote("ALERTS{" + selector + "}"))["data"]["result"]
    findings = []
    for row in rows:
        labels = row["metric"]
        ns = labels.get("namespace", "cluster" if env == "bi" else "")
        name = labels.get("alertname", "")
        if name in ("Watchdog", "InfoInhibitor") or not name:
            continue
        service = labels.get("service") or labels.get("deployment") or "cluster"
        findings += finding(env, ns, service, "grafana-" + hashlib.sha256(name.encode()).hexdigest()[:12], 1)
    return dict(firing=len(rows), actionable=len(findings)), findings


def clickhouse(env, c):
    # Only check a log table known to the deployment. Do not search business tables.
    j = request(c, "/", b"SELECT count() AS n FROM system.tables WHERE database='logs' AND name='events' FORMAT JSON")
    if int(j["data"][0]["n"]) == 0:
        return dict(status="missing-log-table", connected=True), []
    cols = request(c, "/", b"SELECT name FROM system.columns WHERE database='logs' AND table='events' FORMAT JSON")
    fields = {x["name"] for x in cols["data"]}
    if not {"timestamp", "namespace", "service", "message"} <= fields:
        return dict(status="unmapped-log-schema", connected=True), []
    sql = b"""SELECT namespace,service,count() AS n,countIf(match(message, '(?i)error|fatal|panic')) AS errors
        FROM logs.events WHERE timestamp >= now() - INTERVAL 5 MINUTE AND timestamp < now()
        GROUP BY namespace,service LIMIT 1000 FORMAT JSON"""
    rows = request(c, "/", sql)["data"]
    findings = []
    for row in rows:
        if int(row["errors"]) >= 5:
            findings += finding(env, row["namespace"], row["service"], "clickhouse-error", int(row["errors"]))
    return dict(services=len(rows), logs=sum(int(x["n"]) for x in rows), partial=len(rows) == 1000), findings


def kubernetes(env, c):
    ns = c["contexts"][0]["context"]["namespace"]
    if not allowed(env, ns):
        raise ValueError("namespace")
    with tempfile.TemporaryDirectory() as d:
        path = os.path.join(d, "config")
        with open(path, "x") as f:
            json.dump(c, f)

        def kube(*args):
            p = subprocess.run(["kubectl", "--kubeconfig", path, "--cache-dir", d, "--request-timeout=9s", *args],
                               capture_output=True, timeout=15)
            if p.returncode:
                raise PermissionError() if b"forbidden" in p.stderr.lower() else RuntimeError()
            return p.stdout

        try:
            pods = json.loads(kube("get", "pods", "-A" if env == "bi" else "-n", *([] if env == "bi" else [ns]), "-o", "json"))["items"]
            coverage = "*" if env == "bi" else ns
        except PermissionError:
            if env != "bi":
                raise
            pods = json.loads(kube("get", "pods", "-n", ns, "-o", "json"))["items"]
            coverage = ns
        stats = dict(pods=len(pods), coverage=coverage, logStreams=0, failedStreams=0, lines=0, errors=0)
        try:
            metrics = json.loads(kube("get", "--raw", "/apis/metrics.k8s.io/v1beta1/" +
                                      ("" if coverage == "*" else "namespaces/" + ns + "/") + "pods"))["items"]
            stats["metrics"] = len(metrics)
            stats["cpuMemorySamples"] = sum(1 for m in metrics for v in m.get("containers", [])
                                             if all(k in v["usage"] for k in ("cpu", "memory")))
        except (PermissionError, RuntimeError) as e:
            stats["metrics"] = "forbidden" if isinstance(e, PermissionError) else "unavailable"
        findings, streams = [], []
        for p in pods:
            m, s = p["metadata"], p["status"]
            if not allowed(env, m["namespace"]) or s["phase"] == "Succeeded" or m.get("deletionTimestamp"):
                continue
            owner = (m.get("ownerReferences") or [m])[0]
            service = re.sub(r"-[a-z0-9]{8,10}$", "", owner["name"]) if owner.get("kind") == "ReplicaSet" else owner["name"]
            for v in s.get("containerStatuses", []) + s.get("initContainerStatuses", []):
                state = v["state"]
                reason = (state.get("waiting") or state.get("terminated") or {}).get("reason")
                if reason in FAILURES:
                    findings += finding(env, m["namespace"], service, reason, 1)
                if env != "test" and "running" in state:
                    streams.append((m["namespace"], m["name"], v["name"], service))

        def stream(t):
            namespace, pod, container, service = t
            try:
                text = kube("logs", "-n", namespace, pod, "-c", container, "--since=5m", "--limit-bytes=524288").decode(errors="replace")
                cases = [classify(x) for x in text.splitlines()]
                n = sum(1 for x in cases if x != "unclassified")
                found = []
                for rule, _ in ERRORS:
                    count = cases.count(rule)
                    if count and (rule in ("panic", "schema") or count >= 5 and count * 100 >= len(cases)):
                        found += finding(env, namespace, service, rule, count, frame(text))
                return len(cases), n, found, len(text.encode()) >= 524288
            except Exception:
                return None
        with concurrent.futures.ThreadPoolExecutor(6) as pool:
            for sample in pool.map(stream, streams):
                if sample is None:
                    stats["failedStreams"] += 1
                    continue
                stats["logStreams"] += 1
                stats["lines"] += sample[0]
                stats["errors"] += sample[1]
                findings += sample[2]
                if sample[3]:
                    stats["truncated"] = stats.get("truncated", 0) + 1
        return stats, findings


def probe(t):
    name, c = t
    kind, env = name.split("-")
    try:
        stats, findings = {"kubernetes": kubernetes, "elk": elk, "grafana": grafana, "clickhouse": clickhouse}[kind](env, c)
        stats.setdefault("status", "ok")
        return name, stats, findings
    except urllib.error.HTTPError as e:
        return name, {"status": "http-" + str(e.code)}, []
    except Exception as e:
        return name, {"status": type(e).__name__}, []


def collect(configs):
    summary, items = {}, []
    with concurrent.futures.ThreadPoolExecutor(4) as pool:
        for k, stats, findings in pool.map(probe, configs.items()):
            summary[k] = stats
            items += findings
    return {"summary": summary, "items": items}


if __name__ == "__main__":
    print(json.dumps(collect(json.load(sys.stdin)), separators=(",", ":")))
