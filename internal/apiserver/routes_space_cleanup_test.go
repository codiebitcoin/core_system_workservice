package apiserver

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/permission"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/repository"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/runtimestore"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/scheme"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/workflow"
)

func TestSpaceCleanupPreservesActiveRunsAndRejectsStalePlans(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "setup", "default_scheme.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	sch, err := scheme.Load(raw)
	if err != nil {
		t.Fatal(err)
	}
	docs, err := repository.OpenSQLite(filepath.Join(t.TempDir(), "docs.db"), sch, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = docs.Close() })
	store, err := runtimestore.Open("sqlite", filepath.Join(t.TempDir(), "runs.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	for _, row := range []runtimestore.RunRow{{Run: 1, Status: "suspended"}, {Run: 2, Status: "converged"}} {
		if err := store.AppendRun(row); err != nil {
			t.Fatal(err)
		}
	}
	runs := workflow.NewRunLog(&workflow.RunOptions{Store: store})
	for _, name := range []string{"session-raw-run1-node", "session-raw-run2-node", "run2-briefing-node"} {
		content := fmt.Sprintf("apiVersion: core/v1\nkind: SessionLog\nmetadata:\n  name: %s\n  scope: global\nspec:\n  format: text\n  raw: sample\n", name)
		if _, _, err := docs.Write(context.Background(), &repository.Object{Kind: "SessionLog", Scope: "global", Name: name, Content: []byte(content)}, "test", "fixture"); err != nil {
			t.Fatal(err)
		}
	}
	mux := http.NewServeMux()
	registerSpaceCleanupRoutes(&deps{objects: docs, runs: runs, applier: &fakeWriteApplier{}, o: &options{runStore: store, perm: permission.NewLoadedSystem()}}, mux)
	call := func(method string, body []byte, admin bool, status int) map[string]any {
		t.Helper()
		req := httptest.NewRequest(method, "/v1/system/space-cleanup", bytes.NewReader(body))
		if admin {
			req.Header.Set(SubjectHeader, subjHeader("operator", "global/admin"))
		}
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, req)
		if res.Code != status {
			t.Fatalf("%s = %d, want %d: %s", method, res.Code, status, res.Body.String())
		}
		var values map[string]any
		if err := json.Unmarshal(res.Body.Bytes(), &values); err != nil {
			t.Fatal(err)
		}
		return values
	}
	call("GET", nil, false, http.StatusForbidden)
	call("POST", []byte("{}"), true, http.StatusBadRequest)
	before := call("GET", nil, true, http.StatusOK)
	if before["activeRuns"] != float64(1) || before["endedRuns"] != float64(1) || before["rawSessions"] != float64(1) || before["activeRawSessions"] != float64(1) || before["otherSessionLogs"] != float64(1) {
		t.Fatalf("unexpected cleanup preview %#v", before)
	}
	post := func(preview map[string]any) []byte {
		body, err := json.Marshal(map[string]any{"runsVersion": preview["runsVersion"], "rawVersion": preview["rawVersion"]})
		if err != nil {
			t.Fatal(err)
		}
		return body
	}
	if err := store.AppendRun(runtimestore.RunRow{Run: 3, Status: "failed"}); err != nil {
		t.Fatal(err)
	}
	call("POST", post(before), true, http.StatusConflict)
	latest := call("GET", nil, true, http.StatusOK)
	result := call("POST", post(latest), true, http.StatusOK)
	if result["deletedRuns"] != float64(2) || result["deletedRawSessions"] != float64(1) {
		t.Fatalf("unexpected cleanup result %#v", result)
	}
	if err := store.AppendRun(runtimestore.RunRow{Run: 3, Status: "failed"}); err != nil {
		t.Fatal(err)
	}
	remaining := call("GET", nil, true, http.StatusOK)
	if remaining["activeRuns"] != float64(1) || remaining["endedRuns"] != float64(0) || remaining["rawSessions"] != float64(0) || remaining["activeRawSessions"] != float64(1) || remaining["otherSessionLogs"] != float64(1) {
		t.Fatalf("unexpected cleanup remainder %#v", remaining)
	}
	restored := workflow.NewRunLog(&workflow.RunOptions{Store: store})
	started := restored.StartRunOutcome(workflow.TriggerRecord{Type: "ManualRun", Route: "workflows/audit"}, workflow.ExecutorBinding{Executor: workflow.ExecWorkflow, Target: "workflows/audit"})
	if started.RunID <= 3 {
		t.Fatalf("reused deleted run number, got %d", started.RunID)
	}
}
