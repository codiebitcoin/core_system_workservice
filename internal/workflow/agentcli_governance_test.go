package workflow

import (
	"testing"
	"time"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/scheme"
)

func TestAgentCLILiveSuspendBudgetDuringAdvance(t *testing.T) {
	r := newAgentCLIRunLog(t, NewAgentCLISpawnLog(nil))
	s := &scheme.Scheme{}
	s.Spec.Runtime = map[string]any{"runGovernance": map[string]any{
		"agentCli": map[string]any{"suspendTimeout": "6h30m"},
	}}
	r.opts.Scheme = s
	r.StartRun(TriggerRecord{
		Seq: 1, Type: "GhIssueEvent", DedupKey: "agentcli-budget:1", ReceivedAt: time.Now(),
		Route: "workflows/agentcli-wf", Owner: "core",
	}, ExecutorBinding{Executor: ExecWorkflow, Target: "agentcli-wf"})
	r.Advance()
	history := r.ring[0].History
	i := len(history) - 1
	if i < 0 || history[i].On != EdgeAgentCLISpawn {
		t.Fatal("expected CLI spawn")
	}
	history[i].At = time.Now().Add(-21 * time.Minute).Format(time.RFC3339Nano)
	r.Advance()
	if got := r.State().Runs[0]; got.Status != RunSuspended || agentCLIRetryCount(got.History) != 0 {
		t.Fatal("CLI was reaped before the configured deadline")
	}
	s.Replace(&scheme.Scheme{})
	r.Advance()
	if agentCLIRetryCount(r.State().Runs[0].History) != 1 {
		t.Fatal("restoring the default deadline should trigger one retry")
	}
}
