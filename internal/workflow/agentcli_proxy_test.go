package workflow

import (
	"strings"
	"testing"
	"time"
)

const failedProxyReceipt = `{"sessionId":"s","status":"failed","summary":"Codex did not return a completed session (model proxy HTTP 502)","successfulCommands":0,"steps":[{"type":"error"}]}`

func TestTransientModelFailure(t *testing.T) {
	for _, status := range []string{"502", "503", "504"} {
		if !transientModelFailure(strings.Replace(failedProxyReceipt, "502", status, 1)) {
			t.Fatal(status)
		}
	}
	for _, change := range [][2]string{{"502", "401"}, {"failed", "completed"}, {"Commands\":0", "Commands\":1"}, {"successfulCommands", "unknown"}, {"error", "command"}, {`"steps":`, `"stepsOmitted":1,"steps":`}, {`"steps":`, `"delivery":{},"steps":`}} {
		if transientModelFailure(strings.Replace(failedProxyReceipt, change[0], change[1], 1)) {
			t.Fatal(change)
		}
	}
}
func TestAgentCLIProxyRetryUsesCurrentReceiptAndBudget(t *testing.T) {
	r := newAgentCLIRunLog(t, NewAgentCLISpawnLog(nil))
	r.StartRun(TriggerRecord{Seq: 1, Type: "GhIssueEvent", DedupKey: "proxy:1", ReceivedAt: time.Now(), Route: "workflows/agentcli-wf", Owner: "core"}, ExecutorBinding{Executor: ExecWorkflow, Target: "agentcli-wf"})
	r.Advance()
	run := &r.ring[0]
	fail := func() {
		now := time.Now()
		run.History[len(run.History)-1].At = stampNano(now.Add(-time.Minute))
		run.History = append(run.History, HistoryRow{To: run.Phase, On: EdgeAgentCLIError, At: stampNano(now.Add(-31 * time.Second))})
		run.NodeArtifacts = append(run.NodeArtifacts, NodeArtifact{Node: "cli-agent", Phase: run.Phase, Kind: "AgentSessionReceipt", Summary: failedProxyReceipt, At: stampNano(now.Add(-32 * time.Second))})
		if agentCLIProxyRetryDue(run, now.Add(-5*time.Second)) {
			t.Fatal("no backoff")
		}
	}
	fail()
	r.Advance()
	if run.Status != RunSuspended || agentCLIRetryCount(run.History) != 1 {
		t.Fatalf("no retry: %+v", run.History)
	}
	run.History = append(run.History, HistoryRow{To: run.Phase, On: EdgeAgentCLIError, At: stampNano(time.Now())})
	if agentCLIProxyRetryDue(run, time.Now().Add(time.Minute)) {
		t.Fatal("stale receipt")
	}
	run.History = run.History[:len(run.History)-1]
	fail()
	r.Advance()
	if run.Status != RunFailed || agentCLIRetryCount(run.History) != 1 {
		t.Fatal("retry limit exceeded")
	}
}
