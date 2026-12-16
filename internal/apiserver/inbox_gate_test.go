package apiserver

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/flowbind"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/opslog"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/runtimestore"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/scheme"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/workflow"
)

const gateInboxSpec = `apiVersion: core/v1
kind: Workflow
metadata: {name: gate-loop, scope: global}
spec:
  approval: {mode: human}
  phases:
    - {name: idle, phase: Idle, unit: connectops}
    - {name: judge, phase: Analyzing, unit: agent}
    - {name: gate, phase: AwaitingApproval, unit: gate}
    - {name: plan, phase: Planning, unit: agent}
    - {name: done, phase: Reporting, unit: agent}
  transitions:
    - {from: Idle, on: advance, to: Analyzing}
    - {from: Analyzing, on: advance, to: AwaitingApproval}
    - {from: AwaitingApproval, on: advance, to: Planning}
    - {from: AwaitingApproval, on: ApprovalGranted, to: Planning}
    - {from: AwaitingApproval, on: ApprovalRejected, to: Failed}
    - {from: Planning, on: advance, to: Reporting}
`

// TestInboxGatePendingRows #183：gate 型（run 审批闸挂起）待批在 inbox 投影有渲染通路
// （kind=workflow pending 行）——行集与计数同源，不再「计数 N 无卡可批」的幽灵计数。
func TestInboxGatePendingRows(t *testing.T) {
	sch := &scheme.Scheme{}
	log := flowbind.NewApprovalLog(nil)
	sync := &flowbind.SyncApprovals{Log: log}
	rl := workflow.NewRunLog(&workflow.RunOptions{Specs: workflow.SpecFunc(func(name string) workflow.SpecView {
		return workflow.DocsSpecs{Lookup: func(string) ([]byte, bool) { return []byte(gateInboxSpec), true }}.ResolveSpec(name)
	})})
	rl.StartRun(workflow.TriggerRecord{Seq: 1, Type: "GhIssueEvent", DedupKey: "gh:t:1", ReceivedAt: time.Now(),
		Route: "workflows/gate-loop", Involved: "Workflow/global/gate-loop"},
		workflow.ExecutorBinding{Executor: workflow.ExecWorkflow, Target: "gate-loop"})
	if n := rl.Advance(); n != 1 {
		t.Fatalf("推进应 1 步，得 %d", n)
	}
	if st := rl.State().Runs; len(st) != 1 || st[0].Status != workflow.RunSuspended {
		t.Fatalf("run 应闸挂起: %+v", rl.State())
	}

	ts := httptest.NewServer(New(sch, nil, nil, nil, workflow.NewTriggerHub(nil), rl, nil, nil, nil,
		WithInboxFace(sync)))
	defer ts.Close()
	code, box := get(t, ts, "/v1/inbox")
	if code != 200 {
		t.Fatalf("inbox 应 200，得 %d", code)
	}
	items, _ := box["items"].([]any)
	found := false
	for _, it := range items {
		row, _ := it.(map[string]any)
		k, _ := row["kind"].(string)
		dg, _ := row["digest"].(string)
		if k == "workflow" && strings.Contains(dg, "run=1") && strings.Contains(dg, "gate-loop") {
			found = true
		}
	}
	if !found {
		t.Fatalf("#183 闸挂起 run 应出 kind=workflow pending 行: %v", box)
	}
	if cl, _ := box["classes"].(map[string]any); cl != nil {
		if n, _ := cl["ApprovalNeeded"].(float64); n < 1 {
			t.Fatalf("classes.approvalNeeded 应≥1（行集与计数同源）: %v", cl)
		}
	}
}

func TestInboxRemovesCleanedRunsAndPassedApprovalGates(t *testing.T) {
	store, err := runtimestore.Open("sqlite", "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	for _, row := range []runtimestore.RunRow{
		{Run: 31, Phase: "Failed", Status: "failed"},
		{Run: 32, Phase: "Executing", Status: "suspended"},
		{Run: 33, Phase: "AwaitingApproval", Status: "suspended"},
	} {
		if err := store.AppendRun(row); err != nil {
			t.Fatal(err)
		}
	}
	cleaner := store.(interface {
		DeleteEndedRuns([]int64) ([]int64, error)
	})
	if _, err := cleaner.DeleteEndedRuns([]int64{31}); err != nil {
		t.Fatal(err)
	}
	eventLog, err := opslog.OpenSQLite("")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = eventLog.Close() })
	for _, event := range []opslog.EventLog{
		{EventID: "removed", DedupKey: "approval-needed:31"},
		{EventID: "passed", DedupKey: "approval-needed:32", Run: 32},
		{EventID: "waiting", DedupKey: "approval-needed:33", Run: 33},
		{EventID: "operation", DedupKey: "operation-approval", Run: 32},
		{EventID: "untracked", DedupKey: "approval-needed:34", Run: 34},
	} {
		event.Type = "ApprovalNeeded"
		event.Involved = "Workflow/global/gate-loop"
		event.Ts = time.Now()
		if err := eventLog.AppendEvent(event); err != nil {
			t.Fatal(err)
		}
	}
	face := &flowbind.SyncApprovals{Log: flowbind.NewApprovalLog(nil)}
	box := inboxPayload(nil, nil, face, eventLog, nil, store)
	if got := box["stale"]; got != 2 {
		t.Fatalf("stale = %v, want 2", got)
	}
	items := box["items"].([]flowbind.InboxRow)
	if len(items) != 3 || box["approvals"].(map[string]any)["pending"] != 3 {
		t.Fatalf("inbox did not retain the three remaining approvals: %v", box)
	}
	for _, item := range items {
		if item.EventID == "removed" || item.EventID == "passed" {
			t.Fatalf("stale event %q remained in the inbox", item.EventID)
		}
	}
	archived, err := eventLog.QueryEvents(opslog.EventQuery{Type: "ApprovalNeeded"})
	if err != nil || len(archived) != 5 {
		t.Fatalf("archived events = %d, error = %v", len(archived), err)
	}
}

// TestInboxApprovalsPendingSameSource #283：approvals.pending 必须与 items 同源——
// items 里的待批 Proposal（status=submitted）要计入 pending，不再出现
// 「approvals.pending=0 但 items 有 1 条 class=Proposal 待批」的两面账
// （2026-12-05 实测：旧口径只数派单批准投影 st.Records）。
func TestInboxApprovalsPendingSameSource(t *testing.T) {
	sch := &scheme.Scheme{}
	log := flowbind.NewApprovalLog(nil)
	sync := &flowbind.SyncApprovals{Log: log}
	rl := workflow.NewRunLog(&workflow.RunOptions{})
	ts := httptest.NewServer(New(sch, nil, nil, nil, workflow.NewTriggerHub(nil), rl, nil, nil, nil,
		WithInboxFace(sync)))
	defer ts.Close()
	code, box := get(t, ts, "/v1/inbox")
	if code != 200 {
		t.Fatalf("inbox 应 200，得 %d", code)
	}
	// 该夹具没有待批提案/挂起 run：pending 应与「可决行数」一致=0。
	ap, _ := box["approvals"].(map[string]any)
	if ap == nil {
		t.Fatalf("approvals 桶缺席: %v", box)
	}
	if p, _ := ap["pending"].(float64); p != 0 {
		t.Fatalf("空行集 pending 应 0: %v", ap)
	}
}
