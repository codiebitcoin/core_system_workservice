#!/usr/bin/env python3
"""Read-only ConnectOps CLI for iKuai. Endpoint and session are operator-bound."""
import http.client
import ipaddress
import json
import os
import re
import sys
from urllib.parse import urlsplit


class Unsupported(Exception):
    pass


def require(condition, message):
    if not condition:
        raise Unsupported(message)


def ipv4(value):
    require(isinstance(value, str), "缺少 IPv4 地址")
    addr = ipaddress.IPv4Address(value)
    require(not addr.is_multicast and not addr.is_unspecified and not addr.is_loopback
            and not addr.is_reserved, "无效 IPv4 地址")
    return str(addr)


def mac(value):
    require(isinstance(value, str) and re.fullmatch(r"[0-9a-fA-F]{2}([:-][0-9a-fA-F]{2}){5}", value),
            "缺少有效 MAC 地址")
    value = value.lower().replace("-", ":")
    require(value != "00:00:00:00:00:00" and not int(value[:2], 16) & 1, "无效单播 MAC 地址")
    return value


class Gateway:
    def __init__(self, endpoint):
        url = urlsplit(endpoint)
        require(url.scheme in ("http", "https") and url.hostname and url.path in ("", "/")
                and not (url.query or url.fragment or url.netloc.count("@")), "Provider 端点无效")
        if url.scheme == "http":
            require(ipaddress.ip_address(url.hostname).is_private, "HTTP 仅限受管内网地址")
        self.url = url
        self.origin = url.scheme + "://" + url.netloc

    def request(self, query=None):
        cls = http.client.HTTPSConnection if self.url.scheme == "https" else http.client.HTTPConnection
        client = cls(self.url.hostname, self.url.port, timeout=5)
        try:
            if query is None:
                client.request("GET", "/login")
            else:
                session = os.environ.get("IKUAI_SESSION", "")
                require(re.fullmatch(r"[A-Za-z0-9._~-]{16,256}", session), "缺少有效的受管 iKuai 只读会话")
                require(self.url.scheme == "https" or os.environ.get("IKUAI_ALLOW_PRIVATE_HTTP") == "1",
                        "需 HTTPS 管理端点或运维明确授权内网 HTTP")
                client.request("POST", "/Action/call", json.dumps(query), {
                    "Cookie": "sess_key=" + session,
                    "Content-Type": "application/json",
                    "Referer": self.origin + "/",
                    "Origin": self.origin,
                })
            response = client.getresponse()
            require(response.status == 200, "网关拒绝请求或返回重定向")
            if query is None:
                require("text/html" in response.getheader("Content-Type", ""), "管理页响应类型未知")
                return {"loginPageHTTP": response.status, "authenticated": False, "changed": False}
            body = response.read(1024 * 1024 + 1)
            require(len(body) <= 1024 * 1024, "网关响应超出上限")
            result = json.loads(body)
            require(isinstance(result, dict) and result.get("Result") == 30000, "会话无效、未授权或固件协议不兼容")
            data = result.get("Data")
            require(isinstance(data, dict), "固件未返回 DHCP 数据")
            return data
        finally:
            client.close()

    def rows(self, table):
        # One bounded snapshot per table. Partial results must never imply a free address.
        data = self.request({"func_name": table, "action": "show",
                             "param": {"TYPE": "total,data", "limit": "0,4096"}})
        rows = data.get("data")
        require(isinstance(rows, list) and len(rows) <= 4096 and str(len(rows)) == str(data.get("total")),
                "DHCP 数据不完整或固件格式未知")
        return {(ipv4(row.get("ip_addr") or row.get("ip")),
                 mac(row.get("mac") or row.get("mac_addr"))) for row in rows}


def execute(envelope):
    require(isinstance(envelope, dict) and not set(envelope) - {"op", "payload", "scheme"}, "非标准信封")
    op = envelope.get("op")
    require(op in ("gateway-check", "dhcp-lookup", "dhcp-plan"), "仅支持网关检查、DHCP 查询和静态分配预检")
    params = envelope.get("payload", {})
    require(isinstance(params, dict) and not set(params) - {"ip", "mac"}, "禁止传入自定义端点、凭据、操作或其他参数")
    gateway = Gateway(os.environ.get("IKUAI_ENDPOINT", ""))
    if op == "gateway-check":
        require(not params, "网关检查无需参数")
        return gateway.request()
    ip = ipv4(params["ip"]) if "ip" in params else None
    address = mac(params["mac"]) if "mac" in params else None
    require((ip or address) if op == "dhcp-lookup" else ip and address, "查询需指定 IP 或 MAC，预检需同时指定")
    leases = gateway.rows("dhcp_lease")
    static = gateway.rows("dhcp_static")
    selected = sorted((a, b) for a, b in leases | static if a == ip or b == address)
    # Only return matching mappings. No hostnames, sessions, raw MACs, or unrelated leases.
    result = {"changed": False, "matches": [
        {"ip": a, "macSuffix": b[-8:], "lease": (a, b) in leases, "static": (a, b) in static}
        for a, b in selected]}
    if ip and address:
        conflicts = sum(pair != (ip, address) for pair in selected)
        result["state"] = ("conflict" if conflicts else "already-bound" if (ip, address) in static
                           else "manual-review")
    return result


def main():
    try:
        raw = sys.stdin.buffer.read(16385)
        require(len(raw) <= 16384, "输入超限")
        envelope = json.loads(raw)
        if len(sys.argv) > 1:
            require(isinstance(envelope, dict) and sys.argv[1:] == [envelope.get("op"), "--payload-file", "-"],
                    "命令行和信封不匹配")
        output = {"ok": True, "result": execute(envelope)}
    except Unsupported as exc:
        output = {"ok": False, "error": "不支持该操作，" + str(exc)}
    except (ValueError, TypeError, AttributeError, OSError, http.client.HTTPException, RecursionError):
        output = {"ok": False, "error": "不支持该操作，输入、网关连接或固件数据校验失败"}
    print(json.dumps(output, ensure_ascii=False, separators=(",", ":")))


if __name__ == "__main__":
    main()
