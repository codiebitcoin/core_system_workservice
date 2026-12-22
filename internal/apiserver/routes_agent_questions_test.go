package apiserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/agentquestions"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/scheme"
)

func newQuestionFixture(t *testing.T, token string) (http.Handler, *agentquestions.Store) {
	t.Helper()
	sch := &scheme.Scheme{}
	store := agentquestions.New("")
	sink := &fakeQuestionSink{}
	answerer := func(ctx context.Context, rec *agentquestions.Record, answers []agentquestions.AnswerItem, text string) (map[string]any, int) {
		return map[string]any{"ok": true, "echo": text, "answers": len(answers)}, http.StatusOK
	}
	handler := New(sch, nil, nil, nil, nil, nil, nil, nil, nil,
		WithAgentQuestions(store, token, sink, answerer))
	return handler, store
}

func sampleQuestionBody() string {
	return `{"callId":"call-w1","agent":"Agent/global/codex","connector":"connectops-agent-codex",
		"op":"codex-waiting-input","resumeKey":"abc123","run":42,"workflow":"review","node":"judge",
		"questions":[{"id":"q1","question":"部署到哪个环境？","options":[{"label":"staging","description":"预发"},{"label":"prod"}]}],
		"expiresInMinutes":10}`
}

func TestAgentQuestionsWebhookAndAnswerFlow(t *testing.T) {
	handler, store := newQuestionFixture(t, "tok-1")
	// 清单缺席态防御：未上报前 pending 为空。
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/agent-questions", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("pending list failed: %d %s", rec.Code, rec.Body)
	}

	// token 错=401。
	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/agent-questions/webhook", strings.NewReader(sampleQuestionBody()))
	req.Header.Set("X-Agent-Question-Token", "wrong")
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong token should 401, got %d", rec.Code)
	}

	// 正确 token 上报成功。
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/v1/agent-questions/webhook?token=tok-1", strings.NewReader(sampleQuestionBody()))
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("webhook failed: %d %s", rec.Code, rec.Body)
	}
	if store.Get("call-w1") == nil {
		t.Fatal("webhook record missing")
	}

	// pending 清单含该问询，且 openBrowser/terminalRoute 等锚随行。
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/agent-questions", nil))
	if !strings.Contains(rec.Body.String(), "call-w1") || !strings.Contains(rec.Body.String(), "connectops-agent-codex") {
		t.Fatalf("pending list missing record: %s", rec.Body)
	}

	// 错配答案=400。
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/agent-questions/call-w1/answer",
		strings.NewReader(`{"answers":[{"id":"nope","selected":["x"]}]}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("mismatched answer should 400, got %d", rec.Code)
	}

	// 正确作答 → answerer（connector 续行）被调用，resumed=true。
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/agent-questions/call-w1/answer",
		strings.NewReader(`{"answers":[{"id":"q1","selected":["staging"],"custom":"先冒烟"}]}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("answer failed: %d %s", rec.Code, rec.Body)
	}
	var out struct {
		Resumed         bool           `json:"resumed"`
		AnswerText      string         `json:"answerText"`
		ConnectorResume map[string]any `json:"connectorResume"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || !out.Resumed {
		t.Fatalf("unexpected response: %s", rec.Body)
	}
	if !strings.Contains(out.AnswerText, "回答：staging") || !strings.Contains(out.AnswerText, "补充：先冒烟") {
		t.Fatalf("answerText missing formatted answer: %s", out.AnswerText)
	}
	if out.ConnectorResume == nil {
		t.Fatal("connectorResume missing")
	}
	if got := store.Get("call-w1"); got == nil || !got.Resumed || got.AnsweredBy == "" {
		t.Fatalf("store record not settled correctly: %+v", got)
	}
	// 已决清单可见。
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/agent-questions?state=decided", nil))
	if !strings.Contains(rec.Body.String(), "call-w1") {
		t.Fatalf("decided list missing record: %s", rec.Body)
	}
	// 重复作答=409。
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/agent-questions/call-w1/answer",
		strings.NewReader(`{"answers":[{"id":"q1","selected":["prod"]}]}`)))
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate answer should 409, got %d", rec.Code)
	}
}

func TestAgentQuestionsWebhookReplyPollAndLongWait(t *testing.T) {
	handler, store := newQuestionFixture(t, "")
	body := `{"callId":"call-w2","questions":[{"id":"q1","question":"继续吗？"}]}`
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/agent-questions/webhook", strings.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("webhook failed: %d %s", rec.Code, rec.Body)
	}

	// 未作答轮询=404。
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/agent-questions/webhook/reply",
		strings.NewReader(`{"callId":"call-w2"}`)))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unsettled poll should 404, got %d", rec.Code)
	}

	// 长 wait：goroutine 里作答，reply 拉取应被唤醒。
	done := make(chan struct{})
	go func() {
		defer close(done)
		time.Sleep(100 * time.Millisecond)
		if _, err := store.Settle("call-w2", []agentquestions.AnswerItem{{ID: "q1", Selected: []string{"yes"}}}); err != nil {
			t.Errorf("settle failed: %v", err)
		}
	}()
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/agent-questions/webhook/reply",
		strings.NewReader(`{"callId":"call-w2","wait":true,"waitSeconds":5}`)))
	<-done
	if rec.Code != http.StatusOK {
		t.Fatalf("long-poll reply failed: %d %s", rec.Code, rec.Body)
	}
	if !strings.Contains(rec.Body.String(), `"settled":true`) || !strings.Contains(rec.Body.String(), "yes") {
		t.Fatalf("reply payload wrong: %s", rec.Body)
	}
}

type fakeQuestionSink struct {
	lastSession string
	lastCall    string
	response    map[string]any
	code        int
}

func (f *fakeQuestionSink) AnswerQuestion(ctx context.Context, sessionID, callID string, answers []agentquestions.AnswerItem) (map[string]any, int) {
	f.lastSession, f.lastCall = sessionID, callID
	if f.response == nil {
		return map[string]any{"ok": true, "resumed": true}, http.StatusOK
	}
	return f.response, f.code
}

func TestAgentQuestionsSessionSinkWired(t *testing.T) {
	sch := &scheme.Scheme{}
	store := agentquestions.New("")
	sink := &fakeQuestionSink{}
	answerer := func(ctx context.Context, rec *agentquestions.Record, answers []agentquestions.AnswerItem, text string) (map[string]any, int) {
		return map[string]any{"ok": true}, http.StatusOK
	}
	handler := New(sch, nil, nil, nil, nil, nil, nil, nil, nil, WithAgentQuestions(store, "", sink, answerer))
	body := `{"callId":"call-s1","sessionId":"sc-1","questions":[{"id":"q1","question":"选哪个？"}]}`
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/agent-questions/webhook", strings.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("webhook failed: %d %s", rec.Code, rec.Body)
	}
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/agent-questions/call-s1/answer",
		strings.NewReader(`{"answers":[{"id":"q1","selected":["main"]}]}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("answer failed: %d %s", rec.Code, rec.Body)
	}
	if sink.lastSession != "sc-1" || sink.lastCall != "call-s1" {
		t.Fatalf("sink not wired: session=%q call=%q", sink.lastSession, sink.lastCall)
	}
}

func TestAgentQuestionsPollOnlyConnector(t *testing.T) {
	h, store := newQuestionFixture(t, "")
	post := func(path, body string) string {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/v1/agent-questions/"+path, strings.NewReader(body)))
		if w.Code != http.StatusOK {
			t.Fatalf("%s returned %d: %s", path, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	post("webhook", strings.Replace(sampleQuestionBody(), "abc123", "poll:call-w1", 1))
	got := post("call-w1/answer", `{"answers":[{"id":"q1","selected":["staging"]}]}`)
	if strings.Contains(got, "connectorResume") || !strings.Contains(got, `"awaitingPickup":true`) || store.Get("call-w1").Resumed {
		t.Fatalf("premature push: %s", got)
	}
	for i := 0; i < 2; i++ {
		got = post("webhook/reply", `{"callId":"call-w1"}`)
		if !strings.Contains(got, "staging") || !store.Get("call-w1").Resumed {
			t.Fatalf("missing pickup: %s", got)
		}
	}
}
