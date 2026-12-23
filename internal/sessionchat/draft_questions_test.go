package sessionchat

import (
	"strings"
	"testing"
)

func TestWorkflowDraftQuestionDefaults(t *testing.T) {
	d := WorkflowDraft{Placement: "standalone", YAML: `apiVersion: core/v1
kind: Workflow
metadata: {name: example}
spec:
  phases:
    - {unit: gate}
    - {unit: agent}
    - {unit: agent, params: {existing: true}}
    - {unit: agent, params: {agentQuestions: false}}
`}
	for range 2 {
		if err := d.normalize("global"); err != nil {
			t.Fatal(err)
		}
		if strings.Count(d.YAML, "agentQuestions: true") != 2 || strings.Count(d.YAML, "agentQuestions: false") != 1 || !strings.Contains(d.YAML, "existing: true") {
			t.Fatal(d.YAML)
		}
	}
}
