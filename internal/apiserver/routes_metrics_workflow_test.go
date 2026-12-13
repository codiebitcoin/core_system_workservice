// routes_metrics_workflow_test.go —— issue #354 读面验收：
// `GET /v1/metrics/workflows?wf=&from=&to=` per-workflow 日曲线 + P50/P95 + 缺参 400 + 诚实空态。
package apiserver

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/runtimestore"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/scheme"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/workflow"
)

type metricsRunFace struct{ st workflow.RunState }

func (f metricsRunFace) State() workflow.RunState { return f.st }

func Test354MetricsWorkflowsAggregateAndDayCurve(t *testing.T) {
	base := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	mk := func(n int64, tokens int64, at time.Time) workflow.RunRecord {
		return workflow.RunRecord{
			Run: n, Workflow: "gh-issue-trigger", Status: workflow.RunConverged, StartedAt: at,
			LLMSnapshots: []workflow.LLMSnapshot{{
				Node: "judge", Op: "judge", Model: "m",
				Usage:       &workflow.LLMUsage{PromptTokens: tokens, CompletionTokens: 10, TotalTokens: tokens + 10, Source: "openai-usage"},
				ContextSize: &workflow.ContextSize{TotalBytes: 1000, EstTokens: 500},
				Relevance:   &workflow.Relevance{Injected: 2, Low: 1, Mean: 50, Buckets: map[string]int{"20-39": 1, "60-79": 1}},
			}},
			History: []workflow.HistoryRow{{From: "Idle", To: "Reporting", On: "advance", At: at.Add(time.Minute).Format(time.RFC3339Nano)}},
		}
	}
	st := workflow.RunState{Runs: []workflow.RunRecord{
		mk(1, 100, base), mk(2, 200, base), mk(3, 300, base.AddDate(0, 0, 1)),
		mk(4, 40, base.AddDate(0, 0, 2)), // 窗口外（to=12-09）
	}}
	srv := httptest.NewServer(New(&scheme.Scheme{}, nil, nil, nil, nil, metricsRunFace{st}, nil, nil, nil))
	defer srv.Close()

	resp, err := srv.Client().Get(srv.URL + "/v1/metrics/workflows?wf=gh-issue-trigger&from=2026-12-08&to=2026-12-09")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("status=%d", resp.StatusCode)
	}
	var body struct {
		Workflows []workflowMetricsRow `json:"workflows"`
		Scanned   int                  `json:"scanned"`
		Total     int                  `json:"total"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Total != 1 || body.Scanned != 3 {
		t.Fatalf("窗口过滤失配: total=%d scanned=%d", body.Total, body.Scanned)
	}
	row := body.Workflows[0]
	if row.Runs != 3 || row.TotalTokens != 630 || row.PromptTokens != 600 || row.CompletionTokens != 30 {
		t.Fatalf("聚合失配: %+v", row)
	}
	if row.P50Tokens != 210 || row.P95Tokens != 310 {
		t.Fatalf("P50/P95 失配: %+v", row)
	}
	if len(row.Days) != 2 || row.Days[0].Day != "2026-12-08" || row.Days[1].Runs != 1 {
		t.Fatalf("日曲线失配: %+v", row.Days)
	}
	if row.LowShare != 0.5 || row.ReuseRate != 0 {
		t.Fatalf("相关性聚合失配: %+v", row)
	}
}

func Test354MetricsWorkflowsBadDateAndEmpty(t *testing.T) {
	srv := httptest.NewServer(New(&scheme.Scheme{}, nil, nil, nil, nil, metricsRunFace{}, nil, nil, nil))
	defer srv.Close()
	resp, err := srv.Client().Get(srv.URL + "/v1/metrics/workflows?from=not-a-date")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 400 {
		t.Fatalf("坏日期应 400，得 %d", resp.StatusCode)
	}
	resp2, err := srv.Client().Get(srv.URL + "/v1/metrics/workflows")
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	var body map[string]any
	if err := json.NewDecoder(resp2.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body["total"] != float64(0) {
		t.Fatalf("空投影 total 应为 0，得 %v", body["total"])
	}
}

func TestWorkflowMetricsCompletionCoverageAndCalendarDay(t *testing.T) {
	base := time.Date(2026, 12, 8, 17, 0, 0, 0, time.UTC)
	receipt := workflow.LLMSnapshot{
		Node: "judge", Model: "m", Prompt: "private example",
		Usage: &workflow.LLMUsage{PromptTokens: 100, CompletionTokens: 20, TotalTokens: 120, Source: "openai-usage"},
	}
	end := workflow.HistoryRow{From: "Verifying", To: "Reporting", On: "converged", At: base.Add(time.Minute).Format(time.RFC3339)}
	postEnd := workflow.HistoryRow{From: "Reporting", To: "Reporting", On: "delivery-pushed", At: base.Add(2 * time.Hour).Format(time.RFC3339)}
	runs := []workflow.RunRecord{
		{Run: 1, Workflow: "verify", WorkflowScope: "devops", StartedAt: base, Status: workflow.RunConverged,
			History: []workflow.HistoryRow{end, postEnd}, LLMSnapshots: []workflow.LLMSnapshot{receipt}},
		{Run: 2, Workflow: "verify", WorkflowScope: "devops", StartedAt: base, Status: workflow.RunSuspended,
			LLMSnapshots: []workflow.LLMSnapshot{receipt, {Node: "retry-without-receipt"}}},
		{Run: 3, Workflow: "verify", WorkflowScope: "devops", StartedAt: base, Status: workflow.RunFailed},
		{Run: 4, Workflow: "verify", WorkflowScope: "other", StartedAt: base, Status: "canceled"},
		{Run: 5, Workflow: "verify", WorkflowScope: "devops", StartedAt: base.Add(23 * time.Hour), Status: workflow.RunFailed},
	}
	srv := httptest.NewServer(New(&scheme.Scheme{}, nil, nil, nil, nil, metricsRunFace{workflow.RunState{Runs: runs}}, nil, nil, nil))
	defer srv.Close()
	read := func(path string, dst any) {
		t.Helper()
		res, err := srv.Client().Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			t.Fatalf("%s = HTTP %d", path, res.StatusCode)
		}
		if err := json.NewDecoder(res.Body).Decode(dst); err != nil {
			t.Fatal(err)
		}
	}
	var group struct {
		Workflows []workflowMetricsRow `json:"workflows"`
		Summary   workflowMetricStats  `json:"summary"`
	}
	window := "wf=verify&from=2026-12-09&to=2026-12-10&tz=Asia%2FShanghai&exclusive=1"
	read("/v1/metrics/workflows?"+window, &group)
	if len(group.Workflows) != 2 || group.Summary.Runs != 4 {
		t.Fatalf("inclusive/exclusive boundary or scope collapsed: %+v", group)
	}
	row := group.Workflows[0]
	if row.Scope != "devops" || row.DurationSamples != 1 || row.AvgDurationMS == nil || *row.AvgDurationMS != 60000 ||
		row.P50DurationMS == nil || *row.P50DurationMS != 60000 || row.P95DurationMS == nil || *row.P95DurationMS != 60000 ||
		row.RecordedCalls != 2 || row.EligibleCalls != 3 || row.CoverageStatus != "partial" ||
		row.AvgTokens == nil || *row.AvgTokens != 120 || row.WaitingRuns != 1 ||
		len(row.Days) != 1 || row.Days[0].Day != "2026-12-09" {
		t.Fatalf("bad completion or coverage metrics: %+v", row)
	}
	var page struct {
		Items []workflowMetricRun `json:"items"`
		Next  int64               `json:"nextCursor"`
		More  bool                `json:"hasMore"`
	}
	read("/v1/metrics/workflows/runs?"+window+"&scope=devops&limit=1", &page)
	if len(page.Items) != 1 || page.Items[0].Run != 3 || !page.More || page.Next != 3 || page.Items[0].ElapsedMS != nil {
		t.Fatalf("bad run window or cursor: %+v", page)
	}
	read("/v1/metrics/workflows/runs?"+window+"&scope=devops&limit=1&before=3", &page)
	if len(page.Items) != 1 || page.Items[0].Run != 2 || page.Items[0].UsageStatus != "partial" {
		t.Fatalf("bad cursor continuation: %+v", page)
	}
	var detail map[string]json.RawMessage
	read("/v1/metrics/workflows/runs/1", &detail)
	if string(detail["calls"]) == "" || strings.Contains(string(detail["calls"]), "private example") {
		t.Fatal("numeric metric detail must not return prompts")
	}
}

func TestWorkflowMetricsWindowStoreAndHotOverlay(t *testing.T) {
	store, err := runtimestore.Open("sqlite", "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	base := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	for _, row := range []runtimestore.RunRow{
		{Run: 1, Workflow: "verify", StartedAt: base.Add(-time.Nanosecond).Format(time.RFC3339Nano), Status: workflow.RunConverged},
		{Run: 2, Workflow: "verify", StartedAt: base.Format(time.RFC3339Nano), Status: workflow.RunConverged},
		{Run: 3, Workflow: "verify", StartedAt: base.Add(time.Nanosecond).Format(time.RFC3339Nano), Status: workflow.RunConverged},
		{Run: 4, Workflow: "verify", StartedAt: base.Add(time.Second).Format(time.RFC3339Nano), Status: workflow.RunConverged},
	} {
		if err := store.AppendRun(row); err != nil {
			t.Fatal(err)
		}
	}
	d := &deps{
		o: &options{runStore: store},
		runs: metricsRunFace{workflow.RunState{Runs: []workflow.RunRecord{{
			Run: 3, Workflow: "verify", StartedAt: base.Add(time.Nanosecond), Status: workflow.RunRunning,
		}}}},
	}
	f := workflowMetricQuery{workflow: "verify", from: base, to: base.Add(time.Second), exclusive: true, location: time.UTC}
	got, degraded := metricsRunState(d, f, 0, 0)
	if degraded || len(got) != 2 || got[0].Run != 3 || got[0].Status != workflow.RunRunning || got[1].Run != 2 {
		t.Fatalf("persistent window or hot overlay failed: %+v (degraded=%t)", got, degraded)
	}
	got, degraded = metricsRunState(d, f, 3, 2)
	if degraded || len(got) != 1 || got[0].Run != 2 {
		t.Fatalf("persistent cursor window failed: %+v (degraded=%t)", got, degraded)
	}
}
