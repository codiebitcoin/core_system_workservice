package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/workflow"
	"gopkg.in/yaml.v3"
)

func TestConnectorAgentRequestCarriesProviderInferenceSettings(t *testing.T) {
	var provider agentCLIProvider
	if err := yaml.Unmarshal([]byte("spec:\n  config:\n    defaultModel: gpt-6.2-sol\n    reasoningEffort: xhigh\n"), &provider); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ model, want string }{
		{"", "gpt-6.2-sol"}, {"workflow-model", "workflow-model"},
	} {
		req := provider.sessionRequest("verify", tc.model)
		if req.Model != tc.want || req.ReasoningEffort != "xhigh" {
			t.Fatalf("unexpected ConnectorOps request: %+v", req)
		}
	}
	unset, err := json.Marshal((agentCLIProvider{}).sessionRequest("verify", ""))
	if err != nil || strings.Contains(string(unset), "reasoningEffort") {
		t.Fatalf("unset effort must preserve the connector default: %s, %v", unset, err)
	}
}

func TestCodexReceiptKeepsRequestedAndObservedModel(t *testing.T) {
	snapshot := workflow.LLMSnapshot{Model: "provider-alias", RequestedModel: "provider-alias", ModelSource: "configured", RequestedReasoningEffort: "xhigh"}
	connectorAgentReceipt{SessionID: "session", Model: "gpt-example", ReasoningEffort: "high"}.applyRuntimeModel(&snapshot)
	if snapshot.Model != "gpt-example" || snapshot.RequestedModel != "provider-alias" ||
		snapshot.ModelSource != "codex-session" || snapshot.ReasoningEffort != "high" || snapshot.RequestedReasoningEffort != "xhigh" {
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

func TestAgentAdaptersExposeVisibleReply(t *testing.T) {
	codex := codexAgentSession{prompt: "Inspect the dependency", receipt: connectorAgentReceipt{
		SessionID: "019a8790-3551-70ff-9ca9-4c321feb750d", Messages: []string{"Starting inspection", "The dependency timed out"},
	}}
	conversation, err := codex.Conversation()
	if err != nil || conversation.Reply != "The dependency timed out" || !strings.Contains(conversation.Transcript, "Starting inspection") {
		t.Fatalf("invalid Codex conversation: %+v, error %v", conversation, err)
	}
	raw := []byte(`{"type":"assistant/message","data":{"message":{"content":[{"type":"reasoning","text":"debug internal"},{"type":"text","text":"The probe failed"},{"type":"tool-call","name":"probe","arguments":"fixture"}]}}}`)
	transcript, reply := extractDshConversation(raw)
	if reply != "The probe failed" || !strings.Contains(transcript, "The probe failed") {
		t.Fatalf("invalid dsh visible reply %q", reply)
	}
}
