// nodeexecuterun_test.go —— unit: nodeExecute 独立执行面验收：落点挂起（nodeExecute-run）
// → 回执续行（nodeExecute-resume + sha Note）/ 失败留挂起（nodeExecute-error）；
// 零翻转=Runner 缺席照旧纯查表推进。与 connectops 形态零复用。
package workflow

import (
	"strings"
	"sync"
	"testing"
	"time"
)

var nodeExecSpec = SpecView{
	Phases: []string{"Idle", "Executing", "Reporting"},
	Transitions: []TransitionRow{
		{From: "Idle", On: "advance", To: "Executing"},
		{From: "Executing", On: "advance", To: "Reporting"},
	},
	Nodes: []NodeView{
		{Name: "lint-quick", Phase: "Executing", Unit: "nodeExecute", NodeExecute: "lint-quick",
			Op: "run", Params: map[string]any{"target": "worktrees/issue-59"}},
	},
}

func nodeExecRunRec() TriggerRecord {
	return TriggerRecord{
		Seq: 1, EventID: "evt-ne-1", Type: "ReconcileTick", DedupKey: "d-ne-1",
		At: time.Now(), ReceivedAt: time.Now(), Route: "workflows/dev-loop",
		Involved: "Task/global/t-ne", Exec: ExecutorBinding{Executor: ExecWorkflow, Target: "workflows/dev-loop"},
	}
}

type fakeNodeExecRunner struct {
	mu   sync.Mutex
	seen []struct {
		run  RunRecord
		node NodeView
	}
}

func (f *fakeNodeExecRunner) RunNode(run RunRecord, node NodeView) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seen = append(f.seen, struct {
		run  RunRecord
		node NodeView
	}{run, node})
}

func TestNodeExecuteSuspendResume(t *testing.T) {
	runner := &fakeNodeExecRunner{}
	runs := NewRunLog(&RunOptions{Specs: SpecFunc(func(string) SpecView { return nodeExecSpec }), NodeExecuteRunner: runner})
	runs.StartRun(nodeExecRunRec(), ExecutorBinding{Executor: ExecWorkflow, Target: "workflows/dev-loop"})
	runs.Advance()

	st := runs.State()
	last := st.Runs[len(st.Runs)-1]
	if last.Phase != "Executing" || last.Status != RunSuspended || last.SuspendWhy != SuspendNodeExecute {
		t.Fatalf("落点相位/状态/原因=%s/%s/%s，欲 Executing/suspended/nodeExecute", last.Phase, last.Status, last.SuspendWhy)
	}
	if h := last.History[len(last.History)-1]; h.On != EdgeNodeExecuteRun {
		t.Fatalf("落点行 on=%s，欲 %s", h.On, EdgeNodeExecuteRun)
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		runner.mu.Lock()
		n := len(runner.seen)
		runner.mu.Unlock()
		if n > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("执行面未派发（2s 超时）")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if runner.seen[0].node.NodeExecute != "lint-quick" || runner.seen[0].node.Op != "run" {
		t.Fatalf("未按 nodeExecute/op 派发: %+v", runner.seen[0].node)
	}

	runs.NodeExecuteSignal(last.Run, last.Workflow, "sha=abc123 run", true, "")
	st = runs.State()
	last = st.Runs[len(st.Runs)-1]
	if last.Status != RunRunning || last.SuspendWhy != "" {
		t.Fatalf("续行状态=%s/%s", last.Status, last.SuspendWhy)
	}
	if h := last.History[len(last.History)-1]; h.On != EdgeNodeExecuteResume || h.Note != "sha=abc123 run" {
		t.Fatalf("续行行 on/note=%s/%q", h.On, h.Note)
	}
	runs.Advance()
	runs.Advance()
	if last = runs.State().Runs[len(runs.State().Runs)-1]; last.Status != RunConverged {
		t.Fatalf("末步应收束，得 %s", last.Status)
	}
}

func TestNodeExecuteFailureStaysSuspended(t *testing.T) {
	runs := NewRunLog(&RunOptions{Specs: SpecFunc(func(string) SpecView { return nodeExecSpec }), NodeExecuteRunner: &fakeNodeExecRunner{}})
	runs.StartRun(nodeExecRunRec(), ExecutorBinding{Executor: ExecWorkflow, Target: "workflows/dev-loop"})
	runs.Advance()
	last := runs.State().Runs[len(runs.State().Runs)-1]
	runs.NodeExecuteSignal(last.Run, last.Workflow, "script 退出码 1", false, "")
	last = runs.State().Runs[len(runs.State().Runs)-1]
	if last.Status != RunSuspended || last.SuspendWhy != SuspendNodeExecute {
		t.Fatalf("失败应保持挂起，得 %s/%s", last.Status, last.SuspendWhy)
	}
	if h := last.History[len(last.History)-1]; h.On != EdgeNodeExecuteError || h.Note != "script 退出码 1" {
		t.Fatalf("失败行 on/note=%s/%q", h.On, h.Note)
	}
}

func TestNodeExecuteRejectsOutputsFromRetriedDispatch(t *testing.T) {
	runs := NewRunLog(&RunOptions{Specs: SpecFunc(func(string) SpecView { return nodeExecSpec }), NodeExecuteRunner: &fakeNodeExecRunner{}})
	runs.StartRun(nodeExecRunRec(), ExecutorBinding{Executor: ExecWorkflow, Target: "workflows/dev-loop"})
	runs.Advance()
	initial := runs.State().Runs[0]
	clock := time.Now()
	runs.mu.Lock()
	runs.ring[0].StartedAt = clock.Add(-time.Hour)
	runs.mu.Unlock()
	if candidates, _ := runs.SweepStaleSuspended(time.Minute, clock, true); candidates != 0 {
		t.Fatal("a newly dispatched node cannot be stale")
	}
	if retry := runs.ManualResume(initial.Run, "respawn", "operator", ""); !retry.Applied {
		t.Fatalf("node retry was rejected: %s", retry.Reason)
	}
	current := runs.State().Runs[0]
	art := NodeArtifact{Node: "lint-quick", Kind: "NodeResult", Name: "lint-quick:result", Role: "result", Summary: "old result"}
	runs.CompleteNodeExecution(initial, "late result", true, "", []NodeArtifact{art})
	state := runs.State().Runs[0]
	if state.Status != RunSuspended || len(state.History) != len(current.History) || len(state.NodeArtifacts) != 0 {
		t.Fatal("a superseded result changed the active node")
	}
	art.Summary = "current result"
	runs.CompleteNodeExecution(current, "current result", true, "", []NodeArtifact{art})
	state = runs.State().Runs[0]
	if state.Status != RunRunning || len(state.NodeArtifacts) != 1 || state.NodeArtifacts[0].Summary != art.Summary {
		t.Fatal("the active node did not advance with its own output")
	}
}

type nodeExecuteServiceProbe struct {
	runs *RunLog
	seen chan RunRecord
}

func (probe *nodeExecuteServiceProbe) SpawnFromRun(run RunRecord, _ NodeView) {
	current, _ := probe.runs.RunOf(run.Run)
	probe.seen <- current
}

func TestNodeExecuteDecisionReleasesRunLockBeforeServiceSpawn(t *testing.T) {
	probe := &nodeExecuteServiceProbe{seen: make(chan RunRecord, 1)}
	spec := SpecView{
		Phases: []string{"Idle", "Analyzing", "Executing"},
		Transitions: []TransitionRow{
			{From: "Idle", On: "advance", To: "Analyzing"},
			{From: "Analyzing", On: "agent-ready", To: "Executing"},
		},
		Nodes: []NodeView{
			{Name: "prepare", Phase: "Analyzing", Unit: "nodeExecute", NodeExecute: "prepare", Op: "run"},
			{Name: "repair", Phase: "Executing", Unit: "service", Service: "example-service", Op: "repair"},
		},
	}
	runs := NewRunLog(&RunOptions{Specs: SpecFunc(func(string) SpecView { return spec }),
		NodeExecuteRunner: &fakeNodeExecRunner{}, ServiceSpawns: probe})
	probe.runs = runs
	start := runs.StartRunOutcome(nodeExecRunRec(), ExecutorBinding{Executor: ExecWorkflow, Target: "dev-loop"})
	if !start.Accepted {
		t.Fatalf("start rejected: %+v", start)
	}
	go runs.NodeExecuteSignal(start.RunID, "dev-loop", "prepared", true, "agent-ready")
	select {
	case current := <-probe.seen:
		if current.Phase != "Executing" || current.SuspendWhy != SuspendService {
			t.Fatalf("service saw a stale workflow state: %+v", current)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("service spawn could not read committed workflow state")
	}
}

func TestNodeExecuteNilRunnerZeroFlip(t *testing.T) {
	runs := NewRunLog(&RunOptions{Specs: SpecFunc(func(string) SpecView { return nodeExecSpec })})
	runs.StartRun(nodeExecRunRec(), ExecutorBinding{Executor: ExecWorkflow, Target: "workflows/dev-loop"})
	runs.Advance()
	last := runs.State().Runs[len(runs.State().Runs)-1]
	if last.Status == RunSuspended || last.SuspendWhy != "" {
		t.Fatalf("nil runner 零翻转应不挂起纯查表推进，得 %s/%s", last.Status, last.SuspendWhy)
	}
}

// 写路径声明准入：unit=nodeExecute 合法；connectops dispatch 非三通道词=拒。
func TestValidateDeclNewUnits(t *testing.T) {
	good := []byte("spec:\n  phases:\n    - {name: lint, phase: Executing, unit: nodeExecute, nodeExecute: lint-quick, op: run}\n")
	if err := ValidateDecl(good, nil); err != nil {
		t.Fatalf("unit=nodeExecute 声明应过: %v", err)
	}
	bad := []byte("spec:\n  phases:\n    - {name: gh, phase: Idle, unit: connectops, connector: connectops-gh, op: issue-list, dispatch: grpc}\n")
	if err := ValidateDecl(bad, nil); err == nil || !strings.Contains(err.Error(), "interface|cli|http") {
		t.Fatalf("非法 dispatch 应拒，得 %v", err)
	}
}

func TestUnsupportedReceiptEndsWithoutSuccessOrRetry(t *testing.T) {
	runs := NewRunLog(&RunOptions{Specs: SpecFunc(func(string) SpecView { return nodeExecSpec }), NodeExecuteRunner: &fakeNodeExecRunner{}})
	runs.StartRun(nodeExecRunRec(), ExecutorBinding{Executor: ExecWorkflow, Target: "workflows/dev-loop"})
	runs.Advance()
	last := runs.State().Runs[len(runs.State().Runs)-1]
	runs.NodeExecuteSignal(last.Run, last.Workflow, "comparison unavailable", true, "unsupported")
	runs.Advance()
	last = runs.State().Runs[len(runs.State().Runs)-1]
	h := last.History[len(last.History)-1]
	if last.Status != RunFailed || last.SuspendWhy != "" || h.On != "unsupported" || h.Note != "comparison unavailable" {
		t.Fatalf("%s %s %+v", last.Status, last.SuspendWhy, h)
	}
}
