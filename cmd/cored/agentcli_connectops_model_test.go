package main

import (
	"testing"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/workflow"
)

func TestCodexReceiptKeepsRequestedAndObservedModel(t *testing.T) {
	snapshot := workflow.LLMSnapshot{Model: "provider-alias", RequestedModel: "provider-alias", ModelSource: "configured"}
	connectorAgentReceipt{SessionID: "session", Model: "gpt-example", ReasoningEffort: "high"}.applyRuntimeModel(&snapshot)
	if snapshot.Model != "gpt-example" || snapshot.RequestedModel != "provider-alias" ||
		snapshot.ModelSource != "codex-session" || snapshot.ReasoningEffort != "high" {
		t.Fatalf("invalid model snapshot: %+v", snapshot)
	}
	connectorAgentReceipt{SessionID: "session", Model: "sk-00000000000000000000"}.applyRuntimeModel(&snapshot)
	if snapshot.Model != "gpt-example" {
		t.Fatal("model-like credential replaced the observed model")
	}
}

func TestWorkflowAgentInputsCarriesContent(t *testing.T) {
	run := workflow.RunRecord{Run: 7, Type: "sub:plan-item", EventID: "evt-1",
		NodeArtifacts: []workflow.NodeArtifact{
			{Kind: "NodeResult", Role: "event", Summary: `{"id":"evt-1","type":"DevOpsIncidentRequested"}`},
			{Kind: "NodeResult", Role: "planItem", Summary: `{"problem":"dependency unavailable"}`},
			{Kind: "NodeResult", Role: "diff", Summary: `{"patch":[]}`},
		},
		LLMSnapshots: []workflow.LLMSnapshot{{Node: "plan", Kind: "connector-agent", Response: "verify dependency"}},
	}
	node := workflow.NodeView{ContextFields: []string{"trigger", "event", "planItem", "diff", "verification"}, ContextPreviousRound: true}
	got := workflowAgentInputs(run, node, nil)
	if got["trigger"].(map[string]string)["type"] != "DevOpsIncidentRequested" ||
		got["planItem"].(map[string]any)["problem"] != "dependency unavailable" ||
		got["previousRound"].(map[string]any)["reply"] != "verify dependency" ||
		got["missingContextFields"].([]string)[0] != "verification" {
		t.Fatalf("unexpected context: %#v", got)
	}
}
