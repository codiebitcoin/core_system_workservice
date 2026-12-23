package setup

import "testing"

func TestBuiltinAgentQuestions(t *testing.T) {
	specs, err := BuiltinWorkflowSpecs()
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for name, spec := range specs {
		phases, _ := spec["phases"].([]any)
		for _, raw := range phases {
			n, _ := raw.(map[string]any)
			if n["unit"] != "agent" {
				continue
			}
			count++
			p, _ := n["params"].(map[string]any)
			if p["agentQuestions"] != true {
				t.Errorf("%s/%v does not enable questions", name, n["name"])
			}
		}
	}
	if count == 0 {
		t.Fatal("no agent nodes")
	}
}
