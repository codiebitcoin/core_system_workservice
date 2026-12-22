package workflow

import (
	"encoding/json"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/runtimestore"
)

// MetricRunFromRow reads just the inputs to BuildRunMetrics and the metrics
// list. The detail endpoint still restores the full run. Do not reuse the stored
// aggregate here: older rows may lack it and active durations depend on now.
func MetricRunFromRow(row runtimestore.RunRow) RunRecord {
	type metricSpec struct {
		WorkflowScope, SuspendWhy, LLMSnapshots, NodeArtifacts, RawSessions, Interventions string
	}
	spec := parseJSONT[metricSpec](row.SpecJSON)
	r := RunRecord{
		Run: row.Run, Workflow: row.Workflow, WorkflowScope: spec.WorkflowScope,
		Phase: row.Phase, Status: row.Status, Title: row.Title, SuspendWhy: spec.SuspendWhy,
		SpecSource: row.SpecSource, Involved: row.Involved, StartedAt: parseNano(row.StartedAt),
		NodeArtifacts: parseJSONT[[]NodeArtifact](spec.NodeArtifacts),
		RawSessions:   parseJSONT[[]RawSessionRef](spec.RawSessions),
		Interventions: parseJSONT[[]HumanIntervention](spec.Interventions),
	}
	_ = json.Unmarshal([]byte(row.HistoryJSON), &r.History)
	// Skip prompts, responses and context packs even on the first cold read.
	type snapshot struct {
		Node, Op, Kind, Model string
		Usage                 *LLMUsage
		Tokens                map[string]any
		Refs                  []string
		ContextSize           *ContextSize
		Relevance             *Relevance
	}
	for _, s := range parseJSONT[[]snapshot](spec.LLMSnapshots) {
		r.LLMSnapshots = append(r.LLMSnapshots, LLMSnapshot{
			Node: s.Node, Op: s.Op, Kind: s.Kind, Model: s.Model,
			Usage: s.Usage, Tokens: s.Tokens, Refs: s.Refs, ContextSize: s.ContextSize, Relevance: s.Relevance,
		})
	}
	return r
}
