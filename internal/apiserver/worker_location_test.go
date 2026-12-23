package apiserver

import (
	"context"
	"testing"
	"time"

	aq "github.com/friddle-self-recursive-agent/core_system_workservice/internal/agentquestions"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/delivery"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/workflow"
)

func TestDeliveryAskAndWorkerLocation(t *testing.T) {
	at := time.Now().UTC().Format(time.RFC3339Nano)
	row := workflow.RunRecord{Run: 9, Involved: "ChangePlan/app/plan", Workflow: "build", Status: workflow.RunSuspended, SuspendWhy: workflow.SuspendAgentCLI, Phase: "Build",
		Delivery: &delivery.Assignment{Stage: "development"}, Nodes: []workflow.NodeView{{Phase: "Build", Name: "compile", AgentRef: "Agent/global/worker"}},
		History: []workflow.HistoryRow{{To: "Build", On: workflow.EdgeAgentCLISpawn, At: at}}}
	d := &deps{runs: &w7refRuns{st: workflow.RunState{Runs: []workflow.RunRecord{row}}}, o: &options{agentQuestions: aq.New("")}}
	state := func(want string) {
		t.Helper()
		loc := runLocation(context.Background(), d, row)
		if loc["state"] != want || loc["stage"] != "development" || loc["executor"] != "Agent/global/worker" {
			t.Fatal(loc)
		}
	}
	state("awaiting-receipt")
	row.Worker = &workflow.WorkerReport{Run: 9, Attempt: at, Node: "compile", Plan: row.Involved, Pod: "dev/build-5", Session: "session-4", Process: "running", WorkspaceLock: "held", ObservedAt: time.Now()}
	state("running")
	row.Worker.Process = "exited"
	state("exited")
	d.runs = &w7refRuns{st: workflow.RunState{Runs: []workflow.RunRecord{row}}}
	q := &aq.Record{Source: aq.SourceConnector, CallID: "grant", Run: 9, Node: "compile", Target: "artifacts/staging", Action: "upload", Preflight: true, Questions: []aq.Question{{ID: "upload", Question: "Upload?"}}}
	if bindQuestionOrigin(d, q) {
		t.Fatal("unattributed request accepted for a reviewed plan")
	}
	q.Attempt = at
	if !bindQuestionOrigin(d, q) || q.Pod != "dev/build-5" || q.Attempt != at || q.Plan != row.Involved || q.AgentSessionID != "session-4" {
		t.Fatal(q)
	}
	if err := d.o.agentQuestions.Put(q); err != nil {
		t.Fatal(err)
	}
	state("awaiting-authorization")
	q2 := *q
	q2.Attempt = "older"
	if bindQuestionOrigin(d, &q2) || d.o.agentQuestions.Put(&q2) == nil {
		t.Fatal("stale ask accepted")
	}
}
