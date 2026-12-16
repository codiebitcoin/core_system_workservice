package main

import (
	"encoding/json"
	"testing"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/opslog"
)

func TestMonitorEvidenceStaysOutOfExecutionPayload(t *testing.T) {
	event := opslog.EventLog{
		Source: "connector", DedupKey: "inner-devops:test",
		Note: `{"id":"test","group":{"fields":{"reason":"application-error"},"evidence":{"type":"Error","object":"api-pod","container":"api","message":"fixture private log"}}}`,
	}
	var note struct {
		ID    string                     `json:"id"`
		Group map[string]json.RawMessage `json:"group"`
	}
	if err := json.Unmarshal([]byte(innerDevOpsExecutionNote(event)), &note); err != nil {
		t.Fatal(err)
	}
	if note.ID != "test" || note.Group["fields"] == nil || note.Group["evidence"] != nil {
		t.Fatalf("unexpected workflow trigger context: %+v", note)
	}
	var observation map[string]string
	if err := json.Unmarshal(note.Group["observation"], &observation); err != nil ||
		observation["type"] != "Error" || observation["object"] != "api-pod" ||
		observation["container"] != "api" || observation["message"] != "" {
		t.Fatalf("invalid observation metadata: %+v, error: %v", observation, err)
	}
	event.DedupKey = "another-connector"
	if innerDevOpsExecutionNote(event) != event.Note {
		t.Fatal("unrelated event was changed")
	}
}

func TestMonitorJudgeRoutesAffectedCases(t *testing.T) {
	for _, row := range []struct {
		name, kind, category, reason, repository, blocked, policy, want string
	}{
		{"generic error", "DevOpsIncidentRequested", "ops", "application-error", "", "", "", "observe-only"},
		{"dependency down", "DevOpsIncidentRequested", "ops", "dependency-unavailable", "", "", "", "operations"},
		{"missing repo", "BugRepairRequested", "bug", "uncaught-exception", "", "repository-unresolved", "", "observe-only"},
		{"mapped defect", "BugRepairRequested", "bug", "uncaught-exception", "Ref/global/app", "", "", "development"},
		{"scope-specific policy", "DevOpsIncidentRequested", "ops", "Unhealthy", "", "", `,"judgePolicy":{"operationsReasons":[]}`, "observe-only"},
	} {
		t.Run(row.name, func(t *testing.T) {
			note, err := json.Marshal(map[string]any{
				"id": "test", "eventType": row.kind, "category": row.category, "blocked": row.blocked,
				"group":      map[string]any{"fields": map[string]string{"reason": row.reason}},
				"repository": map[string]string{"ref": row.repository},
			})
			if err != nil {
				t.Fatal(err)
			}
			trigger, err := json.Marshal(map[string]string{"type": row.kind, "source": "connector", "dedupKey": "inner-devops:test", "note": string(note)})
			if err != nil {
				t.Fatal(err)
			}
			out, err := judgeInnerDevOps(t.Context(), "judge", json.RawMessage(`{"trigger":`+string(trigger)+row.policy+`}`))
			if err != nil {
				t.Fatal(err)
			}
			var receipt struct{ Decision string }
			if err := json.Unmarshal(out, &receipt); err != nil || receipt.Decision != row.want {
				t.Fatalf("decision %q, want %q (err=%v)", receipt.Decision, row.want, err)
			}
		})
	}
}
