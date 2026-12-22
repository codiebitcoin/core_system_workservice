package apiserver

import (
	"testing"
)

func TestDesignVersionsReadCommittedText(t *testing.T) {
	ts, store, _ := designDocsServer(t)
	const path = "concepts/proposal.md"
	const route = "/v1/design-docs/history/core_design/concepts%2Fproposal.md"
	before, err := store.Read("core_design", path)
	if err != nil {
		t.Fatal(err)
	}
	code, body := postDesignDoc(t, ts, "/v1/design-docs/apply", map[string]any{"repo": "core_design", "path": path, "baseSha": before.Sha, "content": "# 第二版\n", "fieldManager": "console:editor"})
	if code != 200 {
		t.Fatalf("apply: %d %v", code, body)
	}
	code, list := get(t, ts, route+"?versions=1")
	if code != 200 {
		t.Fatalf("versions: %d %v", code, list)
	}
	rows := list["versions"].([]any)
	if len(rows) != 2 || rows[0].(map[string]any)["sha"] != body["sha"] || rows[1].(map[string]any)["sha"] != before.Sha || rows[1].(map[string]any)["subject"] != "seed 概念文档" {
		t.Fatalf("wrong history: %v", rows)
	}
	if code, resp := get(t, ts, route+"?version="+before.Sha); code != 200 || resp["content"] != before.ContentStr {
		t.Fatalf("content %d %v", code, resp)
	}
	if code, resp := get(t, ts, route+"?versions=1&offset=1"); code != 200 || len(resp["versions"].([]any)) != 1 {
		t.Fatalf("page: %d %v", code, resp)
	}
	other, _ := store.Read("core_design", "concepts/legacy-empty.md")
	if code, _ := get(t, ts, route+"?version="+other.Sha); code != 404 {
		t.Fatalf("unrelated blob: %d", code)
	}
	if code, _ := get(t, ts, route+"?version=HEAD"); code != 404 {
		t.Fatalf("arbitrary ref: %d", code)
	}
}
