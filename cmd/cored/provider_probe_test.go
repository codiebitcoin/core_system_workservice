package main

import "testing"

func TestProviderModelProbeChecksEvidence(t *testing.T) {
	for _, c := range []struct{ reply, want string }{
		{`{"status":"completed","sessionId":"fresh","messages":["OK_t"],"successfulCommands":0}`, "model-confirmed"},
		{`{"status":"completed","sessionId":"fresh","summary":"OK_t","successfulCommands":0,"steps":[{"type":"mcp_tool_call"}]}`, "model-invalid-response"},
		{`{"status":"completed","sessionId":"fresh","messages":["OK_t"],"successfulCommands":1}`, "model-invalid-response"},
		{`{"status":"completed","sessionId":"fresh","summary":"stale","successfulCommands":0}`, "model-invalid-response"},
		{`{"status":"present"}`, "probe-failed"},
		{`{"status":"failed","summary":"model proxy HTTP 502"}`, "model-gateway"},
		{`{"status":"failed","summary":"model proxy HTTP 401"}`, "authorization-required"},
		{`{"status":"failed","summary":"credential text must never escape"}`, "probe-failed"},
	} {
		if got := modelProbeReason([]byte(c.reply), "OK_t"); got != c.want {
			t.Errorf("got %s, want %s", got, c.want)
		}
	}
}
