package workflow

import (
	"testing"
	"time"
)

func systemFailure() RunRecord {
	now := time.Now()
	return RunRecord{Run: 42, Involved: "ChangePlan/test/a", Workflow: "release", Phase: "Publish", Status: RunSuspended, SuspendWhy: SuspendAgentCLI,
		Nodes:         []NodeView{{Name: "publish", Phase: "Publish", Unit: "agent", Provider: ProviderOpenAICLI}},
		History:       []HistoryRow{{From: "Publish", To: "Publish", On: EdgeAgentCLISpawn, At: stampNano(now.Add(-3 * time.Second))}, {From: "Publish", To: "Publish", On: EdgeAgentCLIError, At: stampNano(now)}},
		NodeArtifacts: []NodeArtifact{{Kind: "AgentSessionReceipt", Phase: "Publish", Node: "publish", At: stampNano(now.Add(-time.Second)), Summary: `{"status":"failed","decision":"blocked","sessionId":"sess","summary":"check mismatch"}`}}}
}
func TestSystemExitPollFences(t *testing.T) {
	live := []AgentCLISpawnRecord{{Run: 42, Workflow: "release", Phase: "Publish", Node: "publish", Status: SpawnAgentCLIStarted, At: time.Now()}}
	if _, ok := PollSystemExit(systemFailure(), live); ok {
		t.Fatal("live worker")
	}
	for name, change := range map[string]func(*RunRecord){
		"prior":      func(r *RunRecord) { r.NodeArtifacts[0].At = stampNano(time.Now().Add(-time.Minute)) },
		"wrong node": func(r *RunRecord) { r.NodeArtifacts[0].Node = "build" },
		"new attempt": func(r *RunRecord) {
			r.History = append(r.History, HistoryRow{From: r.Phase, To: r.Phase, On: EdgeAgentCLIRetry, At: stampNano(time.Now())})
		},
		"proxy":     func(r *RunRecord) { r.NodeArtifacts[0].Summary = failedProxyReceipt },
		"bad":       func(r *RunRecord) { r.NodeArtifacts[0].Summary = "{" },
		"approval":  func(r *RunRecord) { r.SuspendWhy = "approval" },
		"other":     func(r *RunRecord) { r.Involved = "Session/cored/chat" },
		"completed": func(r *RunRecord) { r.NodeArtifacts[0].Summary = `{"status":"completed","sessionId":"other"}` },
	} {
		r := systemFailure()
		change(&r)
		if _, ok := PollSystemExit(r, nil); ok {
			t.Error(name)
		}
	}
	r := systemFailure()
	r.History = r.History[:1]
	if _, ok := PollSystemExit(r, nil); ok {
		t.Fatal("exit not confirmed")
	}
	live[0].Status = SpawnAgentCLIFailed
	if x, ok := PollSystemExit(r, live); !ok || !x.Blocked {
		t.Fatalf("dropped event %+v", x)
	}
	r.NodeArtifacts = nil
	if x, ok := PollSystemExit(r, live); !ok || x.Blocked || x.Session != "" {
		t.Fatal("missing receipt must go to review")
	}
}
func TestSystemExitCloseOnce(t *testing.T) {
	run := systemFailure()
	log := &RunLog{ring: []RunRecord{run}}
	exit, ok := PollSystemExit(run, nil)
	if !ok || !exit.Blocked || exit.Session != "sess" {
		t.Fatal(exit)
	}
	log.ring[0].Status = RunRunning
	if ok, _ := log.CloseSystemExit(run, exit, nil); ok {
		t.Fatal("raced resume")
	}
	log.ring[0] = run
	if ok, e := log.CloseSystemExit(run, exit, nil); !ok || e != nil {
		t.Fatal(e)
	}
	if ok, _ := log.CloseSystemExit(run, exit, nil); ok || log.ring[0].Status != RunFailed {
		t.Fatal("unfenced double close")
	}
	if again, ok := PollSystemExit(log.ring[0], nil); !ok || again != exit {
		t.Fatal("lost after restart")
	}
}
