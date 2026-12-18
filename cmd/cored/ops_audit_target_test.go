package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/workflow"
)

func TestResolveAuditTarget(t *testing.T) {
	b := &opsRunBridge{memo: workflow.NewRunMemo()}
	run := workflow.RunRecord{Run: 9, ParentRun: 8}
	base := t.TempDir()
	params := map[string]any{"target": base}
	if err := b.resolveAuditTarget(run, params); err != nil || params["target"] != base {
		t.Fatalf("no plan: %v, %v", params, err)
	}
	b.memo.Set(run.Run, "planItem", map[string]any{"key": "17", "action": "fix"})
	if err := b.resolveAuditTarget(run, params); err == nil {
		t.Fatal("missing worktree must not pass a fix audit")
	}
	wt := filepath.Join(base, "worktrees", "issue-17")
	if err := os.MkdirAll(wt, 0700); err != nil {
		t.Fatal(err)
	}
	if err := b.resolveAuditTarget(run, params); err != nil || params["target"] != wt {
		t.Fatalf("expected %s, got %v, %v", wt, params, err)
	}
}
