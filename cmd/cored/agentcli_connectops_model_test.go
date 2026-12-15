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
