package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestQuestionOperationForwardsOrigin(t *testing.T) {
	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var rec map[string]any
		if json.NewDecoder(r.Body).Decode(&rec) != nil || rec["attempt"] != "attempt-1" || rec["target"] != "test/registry" || rec["pod"] != "dev/worker" || r.URL.Path != "/webhook" || r.Header.Get("X-Agent-Question-Token") != "test-value" {
			t.Errorf("wrong question origin")
		}
		called = true
		w.Write([]byte(`{"ok":true,"callId":"call"}`))
	}))
	defer srv.Close()
	data, _ := json.Marshal(map[string]any{"op": "codex-waiting-input", "payload": map[string]string{"callId": "call", "attempt": "attempt-1", "pod": "dev/worker", "action": "push", "target": "test/registry"}, "runtime": map[string]string{"questionsWebhook": srv.URL, "questionsToken": "test-value"}})
	var out bytes.Buffer
	if err := run(context.Background(), "codex-waiting-input", bytes.NewReader(data), &out); err != nil || !called || bytes.Contains(out.Bytes(), []byte("test-value")) {
		t.Fatal(err, out.String())
	}
}
