package main

import (
	"encoding/json"
	"testing"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/opslog"
)

func TestMonitorEvidenceStaysOutOfExecutionPayload(t *testing.T) {
	event := opslog.EventLog{
		Source: "connector", DedupKey: "inner-devops:test",
		Note: `{"id":"test","group":{"fields":{"reason":"application-error"},"evidence":{"message":"fixture private log"}}}`,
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
	event.DedupKey = "another-connector"
	if innerDevOpsExecutionNote(event) != event.Note {
		t.Fatal("unrelated event was changed")
	}
}
