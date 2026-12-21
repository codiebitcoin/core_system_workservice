package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/friddle-self-recursive-agent/core_system_workservice/connectors/aliyunsystemone"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/nodeexecute"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/repository"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/workflow"
)

type systemOneWorkflowTransport func(*http.Request) (*http.Response, error)

func (transport systemOneWorkflowTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return transport(req)
}

func TestDeveloperWorkflowConvergesThroughSystemOne(t *testing.T) {
	t.Setenv("BAILIAN_WORKSPACE_ID", "llm-workflow-fixture")
	t.Setenv("DASHSCOPE_API_KEY", "synthetic-key")
	const name = "core-system-developer-loop"
	const involved = "DesignDoc/core/workflow/synthetic.md"
	const workflowYAML = `kind: Workflow
metadata: {name: core-system-developer-loop, scope: global}
spec:
  immutableNodes: false
  phases:
    - {name: event, phase: Idle, unit: gate}
    - name: judge
      phase: Analyzing
      unit: nodeExecute
      nodeExecute: NodeExecuteOps/global/core-development-judge
      op: judge
      contextPassing: {fields: [trigger]}
      outputs: [result]
      params: {repository: owner/app}
    - {name: close, phase: Reporting, unit: gate}
  entryPoints:
    - {node: judge, events: [SystemChannel], docTypes: [DesignDoc]}
  transitions:
    - {from: Idle, on: advance, to: Analyzing}
    - {from: Analyzing, on: close, to: Reporting}
`
	repo := &fakeSpec291Repo{objs: map[string]*repository.Object{
		"NodeExecuteOps/global/core-development-judge": {Kind: "NodeExecuteOps", Scope: "global", Name: developerLoopJudge,
			Content: []byte(`spec:
  name: core-development-judge
  ops: [judge]
  implementation: {type: builtin}
`)},
		"WorkflowPlan/global/plan-run1": {Content: []byte(`spec:
  items:
    - {"key":"fixture","action":"fix","involved":"` + involved + `","repo":"owner/app","reason":"A matching synthetic plan which no longer requires changes"}
`)},
	}}
	called := make(chan bool, 1)
	allowResponse := make(chan struct{})
	t.Cleanup(func() {
		select {
		case <-allowResponse:
		default:
			close(allowResponse)
		}
	})
	systemOne := aliyunsystemone.New(nil, systemOneWorkflowTransport(func(req *http.Request) (*http.Response, error) {
		var body struct {
			Model     string `json:"model"`
			Questions map[string]struct {
				Type     string            `json:"type"`
				Criteria map[string]string `json:"criteria"`
			} `json:"questions"`
		}
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			return nil, err
		}
		route := body.Questions["route"]
		valid := req.Method == http.MethodPost && req.URL.Path == "/compatible-mode/v1/systemone" &&
			body.Model == "decision-model" && route.Type == "choice" && len(route.Criteria) == 2 &&
			route.Criteria["development"] != "" && route.Criteria["close"] != ""
		select {
		case called <- valid:
		default:
			return nil, fmt.Errorf("workflow dispatched an extra System One call")
		}
		select {
		case <-allowResponse:
		case <-req.Context().Done():
			return nil, req.Context().Err()
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(
			`{"answers":{"route":{"type":"choice","choice":"close","confidence":0.96,"probabilities":{"close":0.96,"development":0.04}}}}`,
		))}, nil
	}))
	runner := nodeexecute.NewRunner(t.TempDir())
	registerBuiltinNodeExecutes(runner, builtinDeps{Repo: repo, WorkflowDecision: systemOne})
	bridge := &nodeExecuteBridge{repo: repo, runner: runner}
	resolver := workflow.DocsSpecs{Lookup: func(wf string) ([]byte, bool) { return []byte(workflowYAML), wf == name }}
	runs := workflow.NewRunLog(&workflow.RunOptions{Specs: resolver, NodeExecuteRunner: bridge})
	bridge.runs = runs
	started := runs.StartRunOutcome(workflow.TriggerRecord{
		Type: "SystemChannel", Source: "manual", Route: "workflows/" + name, Involved: involved,
	}, workflow.ExecutorBinding{Executor: workflow.ExecWorkflow, Target: name})
	if !started.Accepted {
		t.Fatalf("workflow start rejected: %+v", started)
	}
	select {
	case valid := <-called:
		if !valid {
			t.Fatal("judge generated an unexpected System One request")
		}
	case <-time.After(3 * time.Second):
		run, _ := runs.RunOf(started.RunID)
		t.Fatalf("judge did not reach System One: %s/%s, history=%+v", run.Status, run.Phase, run.History)
	}
	run, _ := runs.RunOf(started.RunID)
	if run.Phase != "Analyzing" || run.Status != workflow.RunSuspended || run.SuspendWhy != workflow.SuspendNodeExecute {
		t.Fatalf("unexpected state before System One response: %s/%s (%s)", run.Status, run.Phase, run.SuspendWhy)
	}
	t.Logf("run %d: %s/%s, waiting for System One", run.Run, run.Status, run.Phase)
	close(allowResponse)

	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	deadline := time.After(3 * time.Second)
	for run.Status != workflow.RunConverged {
		select {
		case <-tick.C:
			runs.Advance()
			run, _ = runs.RunOf(started.RunID)
		case <-deadline:
			t.Fatalf("workflow failed to converge: %s/%s, history=%+v", run.Status, run.Phase, run.History)
		}
	}
	var verdict struct {
		Route           string
		JudgeModel      string
		JudgeConfidence float64
	}
	if err := json.Unmarshal(nodeExecutionOutput(run, "result"), &verdict); err != nil ||
		run.Phase != "Reporting" || verdict.Route != "close" || verdict.JudgeModel != "decision-model" || verdict.JudgeConfidence != .96 {
		t.Fatalf("unexpected terminal result: %s/%s, verdict=%+v, error=%v", run.Status, run.Phase, verdict, err)
	}
	t.Logf("run %d: %s/%s, model=%s, decision=%s, confidence=%.2f", run.Run, run.Status, run.Phase, verdict.JudgeModel, verdict.Route, verdict.JudgeConfidence)
}
