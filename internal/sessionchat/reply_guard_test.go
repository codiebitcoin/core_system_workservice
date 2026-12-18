package sessionchat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

const leakedCalls = "<｜｜DSML｜｜ calls>\n<｜｜DSML｜｜ invoke name=\"context.find\">\n<｜｜DSML｜｜ parameter name=\"query\" string=\"true\">secret-query</｜｜DSML｜｜ parameter>\n</｜｜DSML｜｜ invoke>\n</｜｜DSML｜｜ calls>"

func TestTextOnlyTurnNeverExecutesOrPublishesModelCalls(t *testing.T) {
	for _, recoverReply := range []bool{true, false} {
		t.Run(fmt.Sprint("recovered=", recoverReply), func(t *testing.T) {
			var calls atomic.Int32
			model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var payload struct{ Messages []map[string]string }
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || len(payload.Messages) != 2 {
					t.Errorf("unexpected request: %v", err)
					return
				}
				n := calls.Add(1)
				if n > 2 || payload.Messages[1]["content"] != "你好" || strings.Contains(payload.Messages[0]["content"], "secret-query") {
					t.Errorf("retried with unsafe content or extra requests")
				}
				text := leakedCalls
				if n == 2 && recoverReply {
					text = "你好，请问需要什么帮助？"
				}
				fmt.Fprintf(w, `{"choices":[{"message":{"content":%q}}]}`, text)
			}))
			defer model.Close()
			s := New("", fakeObjects{content: fmt.Sprintf(providerYAML, model.URL)}, fakeSecrets{val: "test"})
			s.sessions()["x"] = &Session{ID: "x", Title: "test"}
			mux := http.NewServeMux()
			s.Register(mux)
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, httptest.NewRequest("POST", "/v1/chat/sessions/x/messages", strings.NewReader(`{"text":"你好"}`)))
			ev := s.sessions()["x"].Events
			raw, _ := json.Marshal(ev)
			if calls.Load() != 2 || len(ev) != 4 || ev[1].Type != "user/message" || ev[3].Type != "turn/end" || strings.Contains(string(raw)+w.Body.String(), "DSML") || strings.Contains(string(raw)+w.Body.String(), "secret-query") {
				t.Fatalf("requests=%d, events=%s, http=%d", calls.Load(), raw, w.Code)
			}
			if recoverReply {
				if w.Code != 200 || ev[2].Type != "assistant/message" || ev[3].Data["reason"] != "completed" {
					t.Fatal(string(raw))
				}
			} else if w.Code != 502 || ev[2].Type != "notice/error" || ev[3].Data["reason"] != "error" || ev[3].Data["code"] != unexecutedCall {
				t.Fatal(string(raw))
			}
		})
	}
}

func TestLegacyCallProjectionIncludesCursorBoundary(t *testing.T) {
	s := New("", nil, nil)
	message := map[string]any{"content": []any{map[string]any{"type": "text", "text": leakedCalls}}}
	ev := []Event{
		{Seq: 89, Type: "turn/start"},
		{Seq: 90, Type: "user/message", Data: map[string]any{"content": []any{map[string]any{"type": "text", "text": "解释 DSML"}}}},
		{Seq: 91, Type: "assistant/message", Data: message},
		{Seq: 92, Type: "turn/end", Data: map[string]any{"turn": 89, "reason": "completed"}},
	}
	s.sessions()["legacy"] = &Session{ID: "legacy", Seq: 92, Events: ev}
	mux := http.NewServeMux()
	s.Register(mux)
	for _, q := range []string{"", "?since=90", "?since=91", "?since=92"} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", "/v1/chat/sessions/legacy"+q, nil))
		var res struct{ Events []Event }
		if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil || w.Code != 200 || strings.Contains(w.Body.String(), "secret-query") {
			t.Fatal(w.Body.String())
		}
		if q == "?since=92" {
			if len(res.Events) != 0 {
				t.Fatal(w.Body.String())
			}
			continue
		}
		if q == "?since=91" && len(res.Events) != 1 {
			t.Fatal(w.Body.String())
		}
		if q == "" && !strings.Contains(w.Body.String(), "解释 DSML") {
			t.Fatal("user message changed")
		}
		end := res.Events[len(res.Events)-1]
		if end.Seq != 92 || end.Data["reason"] != "error" || end.Data["code"] != unexecutedCall {
			t.Fatal(w.Body.String())
		}
	}
	if ev[2].Type != "assistant/message" || ev[3].Data["reason"] != "completed" {
		t.Fatal("historical journal mutated")
	}
}

func TestNoPlaintextOrNativeCallsAsAnswer(t *testing.T) {
	for _, raw := range []string{
		`{"message":{"content":"<||DSML||tool_calls>"}}`,
		`{"message":{"content":"prefix <｜ ｜ DSML ｜ ｜ invoke name=\"x\">"}}`,
		`{"message":{"tool_calls":[{}],"content":"ok"}}`,
		`{"message":{"function_call":{"name":"x"}}}`,
		`{"finish_reason":"tool_calls","message":{"content":"pending"}}`,
	} {
		var c completionChoice
		if err := json.Unmarshal([]byte(raw), &c); err != nil {
			t.Fatal(err)
		}
		if answer, err := c.reply(); !errors.Is(err, errUnexecutedCall) || answer != "" {
			t.Errorf("accepted %s", raw)
		}
	}
	if out, err := checkedReply("DSML 是一种标记，context.find 是工具名称", nil); err != nil || out == "" {
		t.Fatal("ordinary discussion suppressed")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	n := 0
	s := &Service{postChatHook: func(context.Context, resolvedCfg, map[string]any) (string, error) {
		n++
		cancel()
		return leakedCalls, nil
	}}
	if _, err := s.chatWith(ctx, resolvedCfg{}, "", "test"); n != 1 || !errors.Is(err, errUnexecutedCall) {
		t.Fatal("retry after cancellation")
	}
}
