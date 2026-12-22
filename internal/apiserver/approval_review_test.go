package apiserver

import (
	"encoding/json"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/runtimestore"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/workflow"
	"testing"
)

type reviewRunSource struct{ run workflow.RunRecord }

func (s reviewRunSource) State() workflow.RunState {
	return workflow.RunState{Runs: []workflow.RunRecord{s.run}}
}
func (s reviewRunSource) RunOf(id int64) (workflow.RunRecord, bool) { return s.run, id == s.run.Run }

func TestApprovalReviewStoreAndLive(t *testing.T) {
	row := runtimestore.RunRow{Run: 42, Workflow: "check", Type: "Incident", Status: "suspended", Phase: "AwaitingApproval", EventID: "evt-7"}
	r := workflow.RunRecordFromRow(row)
	r.TraceNodes = []workflow.NodeView{{Name: "review", Unit: "gate", Title: "Confirm", Phase: r.Phase}, {Unit: "agent", Title: "Plan", AgentRef: "Agent/global/planner", Phase: "Planning"}}
	r.Nodes = append([]workflow.NodeView(nil), r.TraceNodes...)
	r.Nodes[0].Params = map[string]any{"approvalBriefs": map[string]any{"default": workflow.ApprovalBrief{Action: "Write plan", Scope: "Read only", Advice: "Review error rate", Risk: "Service failure", ApproveWhen: "Need a plan", RejectWhen: "Already fixed"}}}
	r.Transitions = []workflow.TransitionRow{{From: r.Phase, To: "Planning", On: workflow.SignalResume}, {From: r.Phase, To: "Failed", On: workflow.SignalReject}}
	r.NodeArtifacts = []workflow.NodeArtifact{{Kind: "NodeResult", Role: "result", Summary: `{"kind":"Collector","env":"west","namespace":"ns","service":"test","rule":"network","ticket":"INC-1","count":2}`}}
	source, _ := json.Marshal(r.NodeArtifacts)
	spec, _ := json.Marshal(map[string]string{"nodeArtifacts": string(source)})
	row.SpecJSON = string(spec)
	// The console builds its approval cards from snapshot.runs.recent,
	// including suspended runs older than the ten newest entries.
	state := workflow.RunState{Runs: []workflow.RunRecord{r}}
	for i := int64(1); i <= 12; i++ {
		state.Runs = append(state.Runs, workflow.RunRecord{Run: r.Run + i, Status: workflow.RunConverged})
	}
	recent := runsSummary(state)["recent"].([]map[string]any)
	item := recent[len(recent)-1]
	v, ok := item["approvalReview"].(*workflow.ApprovalReview)
	if !ok || !v.Complete || v.Run != r.Run || v.Advice != "Review error rate" || item["nodeArtifacts"] != nil || recent[0]["approvalReview"] != nil {
		t.Fatalf("pending approval lost from console snapshot: %+v", item)
	}
	rows := []runtimestore.RunRow{row}
	for _, payload := range []map[string]any{runsStorePayloadSlimWith(rows, nil, true), runsStorePayloadWith(rows, nil), runsStorePayloadBefore(rows, true, false, 0)} {
		m := payload["runs"].([]map[string]any)[0]
		wrong := r
		wrong.EventID = "other"
		enrichPendingReviews(payload, reviewRunSource{wrong})
		review, ok := m["approvalReview"].(*workflow.ApprovalReview)
		if !ok || review.Complete {
			t.Fatal("inconsistent review")
		}
		enrichPendingReviews(payload, reviewRunSource{r})
		if review = m["approvalReview"].(*workflow.ApprovalReview); !review.Complete || review.Scope != "Read only" {
			t.Fatalf("%+v", review)
		}
	}
}
