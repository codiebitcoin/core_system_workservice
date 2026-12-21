package workflow

import (
	"testing"
	"time"
)

func TestScheduledCollectionReceipt(t *testing.T) {
	for _, tc := range []struct {
		op, kind, note   string
		closed, external bool
	}{
		{"collect", timerTickType, "reader: URLError", true, true},
		{"collect", timerTickType, "reader: TimeoutError", true, true},
		{"collect", timerTickType, "HTTPError 503", true, true},
		{"collect", timerTickType, "invalid output", true, false},
		{"publish", timerTickType, "TimeoutError", false, false},
		{"collect", "TaskRequested", "TimeoutError", false, false},
	} {
		r := &RunLog{ring: []RunRecord{{Run: 1, Workflow: "sample", Type: tc.kind, Status: RunSuspended, SuspendWhy: SuspendNodeExecute, Phase: "sample", Phases: []string{"sample"}, Nodes: []NodeView{{Phase: "sample", Unit: "nodeExecute", Op: tc.op}}}}}
		r.NodeExecuteSignal(1, "sample", tc.note, false, "")
		got := r.ring[0]
		if (got.Status == RunFailed && got.SuspendWhy == "") != tc.closed || ExternalCollectionFailure(got) != tc.external {
			t.Fatalf("%+v: %v, %v", tc, got.Status, got.History)
		}
		if tc.closed {
			r.NodeExecuteSignal(1, "sample", "late", true, "")
			if r.ring[0].Status != RunFailed {
				t.Fatal("late completion reopened failed tick")
			}
		}
	}
}
func TestInterruptedCollectorKeepsErrorReceipt(t *testing.T) {
	r := RunRecord{Type: timerTickType, Phase: "fetch", Nodes: []NodeView{{Unit: "nodeExecute", Phase: "fetch", Op: "collect"}}, History: []HistoryRow{{To: "fetch", On: EdgeNodeExecuteError, At: time.Now().Format(time.RFC3339Nano), Note: "collector-transport"}}}
	if !closeCollectionError(&r) || !ExternalCollectionFailure(r) {
		t.Fatal("did not retire old failure")
	}
	r.ParentRun = 1
	if closeCollectionError(&r) || ExternalCollectionFailure(r) {
		t.Fatal("nested workflow changed")
	}
}

func TestUnsupportedOutcome(t *testing.T) {
	for _, tc := range []struct {
		edge, note string
		want       bool
	}{
		{"unsupported", "", true}, {EdgeOpsFatal, "不支持操作", true},
		{EdgeNodeExecuteError, "不支持操作", false}, {EdgeOpsFatal, "transport error", false}, {"failed", "unsupported", false},
	} {
		r := RunRecord{Status: RunFailed, History: []HistoryRow{{On: tc.edge, Note: tc.note}, {On: EdgeChildConverged}}}
		if UnsupportedOutcome(r) != tc.want {
			t.Fatal(tc)
		}
		r.Status = RunSuspended
		if UnsupportedOutcome(r) {
			t.Fatal("active node suppressed")
		}
	}
}

func TestTypedReadOnlyJudgeFailure(t *testing.T) {
	for _, tc := range []struct {
		op, node, note string
		want           bool
	}{
		{"judge", "reader", "collector-transport step=judge stage=log cause=reset", true},
		{"judge", "other", "collector-transport step=judge stage=log cause=reset", false},
		{"judge", "reader", "TimeoutError", false},
		{"verify", "reader", "collector-transport step=judge stage=log cause=reset", false},
	} {
		r := RunRecord{Type: timerTickType, Phase: "Check", Nodes: []NodeView{
			{Phase: "Read", Unit: "nodeExecute", NodeExecute: "reader", Op: "collect"},
			{Phase: "Check", Unit: "nodeExecute", NodeExecute: tc.node, Op: tc.op}},
			History: []HistoryRow{{To: "Check", On: EdgeNodeExecuteError, Note: tc.note}}}
		if closeCollectionError(&r) != tc.want || ExternalCollectionFailure(r) != tc.want {
			t.Errorf("unexpected result for %+v", tc)
		}
	}
}
