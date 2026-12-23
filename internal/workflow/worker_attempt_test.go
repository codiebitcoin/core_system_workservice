package workflow

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/delivery"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/runtimestore"
)

func TestWorkerObservationFencesRecovery(t *testing.T) {
	run := systemFailure()
	run.Delivery = &delivery.Assignment{Stage: "development"}
	r := &RunLog{ring: []RunRecord{run}}
	w := WorkerReport{Run: run.Run, Plan: run.Involved, Attempt: AttemptID(run), Node: "publish", Session: "sess", Process: "running", WorkspaceLock: "held", ObservedAt: time.Now().UTC()}
	if err := r.ObserveWorker(w); err != nil {
		t.Fatal(err)
	}
	w.Process = "exited"
	w.ObservedAt = w.ObservedAt.Add(time.Millisecond)
	if err := r.ObserveWorker(w); err != nil || RecoveryReady(r.ring[0]) {
		t.Fatal(err)
	}
	a := &r.ring[0].NodeArtifacts[0]
	var raw map[string]any
	_ = json.Unmarshal([]byte(a.Summary), &raw)
	raw["attempt"] = w.Attempt
	b, _ := json.Marshal(raw)
	a.Summary = string(b)
	if RecoveryReady(r.ring[0]) {
		t.Fatal("locked")
	}
	w.WorkspaceLock = "released"
	w.ObservedAt = w.ObservedAt.Add(time.Millisecond)
	if err := r.ObserveWorker(w); err != nil || !RecoveryReady(r.ring[0]) {
		t.Fatal(err)
	}
	raw["status"], raw["decision"] = "completed", "advance"
	completed, _ := json.Marshal(raw)
	a.Summary = string(completed)
	if RecoveryReady(r.ring[0]) {
		t.Fatal("a successful receipt must never authorize a second dispatch")
	}
	a.Summary = string(b)
	restored := runFromRow(runToRow(r.ring[0]))
	restored.Nodes = restored.TraceNodes
	if restored.Delivery.Stage != "development" || !RecoveryReady(restored) {
		t.Fatal(restored)
	}
	w.ObservedAt = w.ObservedAt.Add(time.Millisecond)
	w.Process = "running"
	if r.ObserveWorker(w) == nil {
		t.Fatal("terminal state resurrected")
	}
	r.ring[0].History = append(r.ring[0].History, HistoryRow{To: run.Phase, On: EdgeAgentCLIRetry, At: time.Now().Add(time.Second).UTC().Format(time.RFC3339Nano)})
	if r.ObserveWorker(w) == nil || RecoveryReady(r.ring[0]) {
		t.Fatal("stale attempt")
	}
}

func TestDeliveryRestoreUsesReviewedScopeAndVersion(t *testing.T) {
	view := SpecView{Scope: "app", Nodes: []NodeView{{Name: "work", Phase: "build"}}}
	run := RunRecord{Run: 3, Workflow: "build", WorkflowScope: "app", Status: RunSuspended, Phase: "build",
		PlanInputs: &delivery.Bindings{WorkflowDigest: ExecutionSpecDigest(view)}, Nodes: view.Nodes}
	store := &runtimestore.MemoryStore{}
	if err := store.AppendRun(runToRow(run)); err != nil {
		t.Fatal(err)
	}
	opts := RunOptions{Store: store, Specs: SpecFunc(func(string) SpecView { t.Fatal("name-only resolver used"); return SpecView{} }),
		ReviewedSpec: func(scope, name string) SpecView {
			if scope != "app" || name != "build" {
				t.Fatal(scope, name)
			}
			return view
		}}
	first, ok := NewRunLog(&opts).RunOf(3)
	if !ok || first.Status != RunSuspended || len(first.Nodes) != 1 {
		t.Fatal(first)
	}
	view.Nodes = []NodeView{{Name: "different", Phase: "build"}}
	second, ok := NewRunLog(&opts).RunOf(3)
	if !ok || second.Status != RunFailed || len(second.Nodes) != 1 || second.Nodes[0].Name != "work" {
		t.Fatal(second)
	}
}
