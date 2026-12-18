package workflow

import (
	"testing"
	"time"
)

func TestStartEntryApproval(t *testing.T) {
	for _, tc := range []struct{ mode, status, actor string }{
		{"human", RunSuspended, ""},
		{"auto", RunRunning, "workflow:auto"},
		{"agent", RunRunning, "workflow:auto"}, // No judge installed.
	} {
		r := NewRunLog(&RunOptions{})
		phase := string(AwaitingApproval)
		plan := &startPlan{wf: "check", phases: []string{"Idle", phase}, entryPhase: phase, spec: SpecView{ApprovalMode: tc.mode}}
		r.mu.Lock()
		run, inner, agentPlan := r.newRunLocked(plan, TriggerRecord{Type: "SourceChanged", ReceivedAt: time.Unix(17, 0)}, ExecutorBinding{})
		r.mu.Unlock()
		if run.Status != tc.status || run.Phase != phase || inner != nil || agentPlan != nil || len(run.History) != 1 ||
			run.History[0].Actor != tc.actor || run.History[0].On != "entry:SourceChanged" {
			t.Errorf("mode=%s status=%s phase=%s history=%v", tc.mode, run.Status, run.Phase, run.History)
		}
	}
}
