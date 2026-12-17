// inner_judge231_test.go —— issue #231 inner judge 守卫判据：独立 per-call 超时（scheme
// runtime.innerJudge.timeout 声明可收紧——2026-12-17 用户令「没有 env 不读 env」，测试
// 收紧改走 SetScheme 声明注入）+ 超时 Escalate error 事件
// （dedupKey=inner-judge-timeout:<run>:<attempt>）+ 新 context 重试一次后收敛失败形态。
package approvaldiff

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/eventbus"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/scheme"
)

type memEventSink struct{ events []*eventbus.Event }

func (s *memEventSink) Publish(e *eventbus.Event) error {
	s.events = append(s.events, e)
	return nil
}

// withInnerJudgeTimeout scheme 声明注入（runtime.innerJudge.timeout——env 形态作废后的
// 测试收紧单点；Cleanup 归 nil 防跨用例泄漏）。
func withInnerJudgeTimeout(t *testing.T, d time.Duration) {
	t.Helper()
	s := &scheme.Scheme{}
	s.Spec.Runtime = map[string]any{"innerJudge": map[string]any{"timeout": d.String()}}
	SetScheme(s)
	t.Cleanup(func() { SetScheme(nil) })
}

func TestJudgeChatGuardedTimesOutAndEscalates(t *testing.T) {
	withInnerJudgeTimeout(t, 150*time.Millisecond)
	// 桩网关：接收请求但永不回执——#231 挂死形状的最小复现。
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}))
	t.Cleanup(srv.Close)
	sink := &memEventSink{}
	g := &Generator{Events: sink, Logf: func(string, ...any) {}}
	cfg := providerCfg{BaseURL: srv.URL, Model: "stub"}
	start := time.Now()
	out := g.judgeChatGuarded(context.Background(), 42, cfg, "sys", "user", "user")
	elapsed := time.Since(start)
	if !strings.Contains(out, "inner judge") || !strings.Contains(out, "独立超时") {
		t.Fatalf("终态应为失败形态（不编造判决）：%s", out)
	}
	if elapsed >= 2*time.Second {
		t.Fatalf("独立超时应收敛（两次 150ms + 少许开销），实际 %s", elapsed)
	}
	if len(sink.events) != 2 {
		t.Fatalf("应 2 条超时 Escalate（attempt=1 重试 + attempt=2 终炸），got=%d", len(sink.events))
	}
	for i, want := range []string{"inner-judge-timeout:42:1", "inner-judge-timeout:42:2"} {
		e := sink.events[i]
		if e.DedupKey != want || e.Level != "error" || e.Type != "Escalate" {
			t.Fatalf("事件 %d 形态不符（want dedup=%s）：%+v", i, want, e)
		}
	}
}

func TestInnerJudgeTimeoutParsing(t *testing.T) {
	g := &Generator{}
	withInnerJudgeTimeout(t, 3*time.Second)
	if got := g.innerJudgeTimeout(); got != 3*time.Second {
		t.Fatalf("scheme 声明形态应生效: %s", got)
	}
	SetScheme(nil) // 声明缺席=显式注入下一级
	g.InnerJudgeTimeout = 90 * time.Second
	if got := g.innerJudgeTimeout(); got != 90*time.Second {
		t.Fatalf("显式注入应生效: %s", got)
	}
	g.InnerJudgeTimeout = 0
	if got := g.innerJudgeTimeout(); got != innerJudgeTimeoutDefault {
		t.Fatalf("缺省应 60s: %s", got)
	}
}

// TestChatErrWordformUnchanged 既有 chat 消费方形态不翻——chatErr 重构后 chat 包装形态同源。
func TestChatErrWordformUnchanged(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		fmt.Fprint(w, `{"code":0,"reply":""}`)
	}))
	t.Cleanup(srv.Close)
	g := &Generator{Sleep: func(time.Duration) {}, Logf: func(string, ...any) {}}
	cfg := providerCfg{BaseURL: srv.URL, Model: "stub"}
	out := g.chat(context.Background(), cfg, "m", "s", "u")
	if !strings.Contains(out, "LLM 调用失败") {
		t.Fatalf("chat 失败形态应保持：%s", out)
	}
}
