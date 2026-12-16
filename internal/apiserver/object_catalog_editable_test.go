package apiserver

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/repository"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/scheme"
)

func TestEditableObjectCatalogFiltersBeforePaging(t *testing.T) {
	sch, err := scheme.Load([]byte(`apiVersion: core/v1
kind: Scheme
metadata: {name: default, scope: builtin}
spec:
  version: core/v1
  kinds:
    - {kind: Workflow, builtin: true, builtinSet: [fixed, omega], storage: global/workflows/<name>.yaml}
    - {kind: Event, storage: global/events/<name>.yaml}
    - {kind: Secret, storage: global/secrets/<name>.yaml}
    - {kind: DocumentDiff, storage: global/diffs/<name>.yaml}
    - {kind: ReleaseNote, presentation: report, storage: global/notes/<name>.yaml}
  docTypes:
    - {name: DocumentDiff, category: runtime, writers: [workflow-engine]}
`))
	if err != nil {
		t.Fatal(err)
	}
	repo, err := repository.OpenSQLite(filepath.Join(t.TempDir(), "docs.db"), sch, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	for _, row := range []struct{ kind, name, spec string }{
		{"Workflow", "alpha", "enabled: true"},
		{"Workflow", "archived", "lifecycle: archived"},
		{"Workflow", "beta", "immutable: true"},
		{"Workflow", "fixed", "enabled: false"},
		{"Workflow", "omega", "immutableNodes: false"},
		{"Event", "event-fixture", "type: fixture"},
		{"Secret", "ref-fixture", "type: reference"},
		{"DocumentDiff", "generated-fixture", "verdict: passed"},
		{"ReleaseNote", "note-fixture", "title: A release note, summary: Validated"},
	} {
		content := fmt.Sprintf("apiVersion: core/v1\nkind: %s\nmetadata: {name: %s, scope: global}\nspec: {%s}\n", row.kind, row.name, row.spec)
		obj := &repository.Object{Kind: row.kind, Name: row.name, Scope: "global", Content: []byte(content)}
		if _, _, err := repo.Write(context.Background(), obj, "seed", ""); err != nil {
			t.Fatal(err)
		}
	}
	ts := httptest.NewServer(New(sch, repo, nil, nil, nil, nil, nil, nil, nil))
	t.Cleanup(ts.Close)

	path := "/v1/object-refs?view=editable&kind=Workflow&category=design&limit=1"
	status, first := get(t, ts, path)
	if status != http.StatusOK || first["count"] != float64(2) || first["hasMore"] != true {
		t.Fatalf("editable catalog: %d %v", status, first)
	}
	if got := first["items"].([]any)[0].(map[string]any)["name"]; got != "alpha" {
		t.Fatalf("first editable object = %v", got)
	}
	status, second := get(t, ts, path+"&cursor="+url.QueryEscape(first["nextCursor"].(string)))
	if status != http.StatusOK || second["hasMore"] == true || second["items"].([]any)[0].(map[string]any)["name"] != "omega" {
		t.Fatalf("second editable page: %d %v", status, second)
	}
	status, all := get(t, ts, "/v1/object-refs?view=editable&category=design,runtime")
	if status != http.StatusOK || all["count"] != float64(3) || len(all["kindCounts"].(map[string]any)) != 2 {
		t.Fatalf("editable catalog types: %d %v", status, all)
	}
	status, docs := get(t, ts, "/v1/object-refs?view=docs&category=design,runtime")
	if status != http.StatusOK || docs["count"] != float64(7) {
		t.Fatalf("document catalog: %d %v", status, docs)
	}
	status, traces := get(t, ts, "/v1/object-refs?view=traces&category=design,runtime")
	if status != http.StatusOK || traces["count"] != float64(1) || traces["items"].([]any)[0].(map[string]any)["kind"] != "DocumentDiff" {
		t.Fatalf("work traces: %d %v", status, traces)
	}

	status, reports := get(t, ts, "/v1/object-refs?view=browse&format=report&category=design,runtime")
	if status != http.StatusOK || reports["count"] != float64(3) {
		t.Fatalf("reports by scheme presentation: %d %v", status, reports)
	}
	for _, item := range reports["items"].([]any) {
		entry := item.(map[string]any)
		if entry["kind"] == "ReleaseNote" && entry["summary"] != "Validated" {
			t.Fatalf("scheme report summary = %v", entry)
		}
	}
	status, note := get(t, ts, "/v1/objects/ReleaseNote/note-fixture?scope=global&view=editor")
	if status != http.StatusOK || note["presentation"] != "report" {
		t.Fatalf("editor presentation = %d %v", status, note)
	}
	status, attention := get(t, ts, "/v1/objects/AttentionReport/global/current?view=editor")
	if status != http.StatusOK || attention["presentation"] != "report" || attention["editable"] != false ||
		attention["draftable"] != false || !strings.Contains(attention["content"].(string), "dataQuality:") {
		t.Fatalf("live attention report projection = %d %v", status, attention)
	}
}
