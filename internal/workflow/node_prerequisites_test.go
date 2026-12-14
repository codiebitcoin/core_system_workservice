package workflow

import (
	"context"
	"errors"
	"testing"
	"time"
)

type prerequisiteFunc func(context.Context, RunRecord, NodeView) error

func (f prerequisiteFunc) EnsureNodePrerequisites(ctx context.Context, run RunRecord, node NodeView) error {
	return f(ctx, run, node)
}

type prerequisiteDispatch chan NodeView

func (c prerequisiteDispatch) RunNode(_ RunRecord, node NodeView) { c <- node }

func TestNodePrerequisitesGateOriginalDispatch(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{
		{name: "ready"},
		{name: "blocked", err: errors.New("dependency remains missing")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			spec := nodeExecSpec
			spec.Nodes = append([]NodeView(nil), spec.Nodes...)
			spec.Nodes[0].PrerequisiteRef = "NodeExecuteOps/global/worker-prerequisites"
			check := make(chan NodeView, 1)
			release := make(chan struct{})
			business := make(prerequisiteDispatch, 1)
			runs := NewRunLog(&RunOptions{
				Specs:             SpecFunc(func(string) SpecView { return spec }),
				NodeExecuteRunner: business,
				NodePrerequisites: prerequisiteFunc(func(_ context.Context, _ RunRecord, node NodeView) error {
					check <- node
					<-release
					return tc.err
				}),
			})
			start := runs.StartRunOutcome(nodeExecRunRec(), ExecutorBinding{Executor: ExecWorkflow, Target: "dev-loop"})
			runs.Advance()
			select {
			case checked := <-check:
				if checked.Name != spec.Nodes[0].Name || checked.PrerequisiteRef != spec.Nodes[0].PrerequisiteRef {
					t.Fatalf("checked the wrong node: %+v", checked)
				}
			case <-time.After(time.Second):
				t.Fatal("prerequisite check did not start")
			}
			runs.NodeExecuteSignal(start.RunID, "dev-loop", "stale completion", true, "")
			run, _ := runs.RunOf(start.RunID)
			if run.Status != RunSuspended || run.History[len(run.History)-1].On != EdgePrerequisiteCheck {
				t.Fatalf("run advanced before the prerequisite finished: %s", run.Status)
			}
			select {
			case <-business:
				t.Fatal("business executor started before prerequisites passed")
			default:
			}
			close(release)
			if tc.err != nil {
				deadline := time.Now().Add(time.Second)
				for time.Now().Before(deadline) {
					if run, _ = runs.RunOf(start.RunID); run.Status == RunFailed {
						break
					}
					time.Sleep(time.Millisecond)
				}
				if run.Status != RunFailed || run.History[len(run.History)-1].On != EdgePrerequisiteError {
					t.Fatalf("failed prerequisite left the run in %s", run.Status)
				}
				select {
				case <-business:
					t.Fatal("business executor started after a prerequisite failed")
				default:
				}
				return
			}
			select {
			case node := <-business:
				if node.Name != spec.Nodes[0].Name || node.Op != spec.Nodes[0].Op {
					t.Fatalf("dispatch changed the node: %+v", node)
				}
			case <-time.After(time.Second):
				t.Fatal("original node was not dispatched")
			}
			runs.NodeExecuteSignal(start.RunID, "dev-loop", "verified", true, "")
			runs.Advance()
			runs.Advance()
			if run, _ = runs.RunOf(start.RunID); run.Status != RunConverged {
				t.Fatalf("original workflow ended in %s", run.Status)
			}
		})
	}
}
