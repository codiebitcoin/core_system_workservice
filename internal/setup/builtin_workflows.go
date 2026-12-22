package setup

import (
	"embed"
	"strings"

	"gopkg.in/yaml.v3"
)

//go:embed builtins/*.yaml
var workflowTemplates embed.FS

// BuiltinWorkflowSpecs contains editable declarations, never instance secrets
// or a request to install connectors. The installer shares the bug report spec.
func BuiltinWorkflowSpecs() (map[string]map[string]any, error) {
	out := map[string]map[string]any{}
	entries, err := workflowTemplates.ReadDir("builtins")
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		raw, err := workflowTemplates.ReadFile("builtins/" + entry.Name())
		if err != nil {
			return nil, err
		}
		var spec map[string]any
		if err = yaml.Unmarshal(raw, &spec); err != nil {
			return nil, err
		}
		out[strings.TrimSuffix(entry.Name(), ".yaml")] = spec
	}
	var doc struct{ Spec map[string]any }
	if err = yaml.Unmarshal(bugReportTemplate, &doc); err != nil {
		return nil, err
	}
	out["cored-bug-report"] = doc.Spec
	return out, nil
}
