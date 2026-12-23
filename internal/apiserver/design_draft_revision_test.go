package apiserver

import "testing"

func TestDesignDraftVersionedEditAndApply(t *testing.T) {
	ts, _, _ := designDocsServer(t)
	const doc = "/v1/design-docs/core_design/concepts/proposal.md"
	const draftPath = "/v1/design-docs/draft/core_design/concepts/proposal.md"
	_, before := get(t, ts, doc)
	stage := map[string]any{"repo": "core_design", "path": "concepts/proposal.md", "fieldManager": "console:editor", "baseSha": before["sha"], "content": "# 草稿一\n", "expectedUpdatedAt": ""}
	code, first := postDesignDoc(t, ts, "/v1/design-docs/draft", stage)
	if code != 200 || first["updatedAt"] == nil {
		t.Fatal(code, first)
	}
	if code, _ = postDesignDoc(t, ts, "/v1/design-docs/draft", stage); code != 409 {
		t.Fatal("stale create", code)
	}
	stage["expectedUpdatedAt"] = first["updatedAt"]
	stage["content"] = "# 设计草稿二\n"
	code, second := postDesignDoc(t, ts, "/v1/design-docs/draft", stage)
	if code != 200 || second["updatedAt"] == first["updatedAt"] {
		t.Fatal(code, second)
	}
	if code, _ = postDesignDoc(t, ts, "/v1/design-docs/draft", stage); code != 409 {
		t.Fatal("lost update", code)
	}
	_, restored := get(t, ts, draftPath)
	if restored["content"] != stage["content"] || restored["baseSha"] != before["sha"] {
		t.Fatal(restored)
	}
	apply := map[string]any{"repo": stage["repo"], "path": stage["path"], "baseSha": before["sha"], "expectedDraftAt": first["updatedAt"], "fromDraft": true, "fieldManager": stage["fieldManager"]}
	if code, _ = postDesignDoc(t, ts, "/v1/design-docs/apply", apply); code != 409 {
		t.Fatal("applied unseen changes", code)
	}
	apply["expectedDraftAt"] = second["updatedAt"]
	apply["dryRun"] = true
	if code, out := postDesignDoc(t, ts, "/v1/design-docs/apply", apply); code != 200 {
		t.Fatal(code, out)
	}
	if code, _ := get(t, ts, draftPath); code != 200 {
		t.Fatal("dry run consumed draft")
	}
	if _, curr := get(t, ts, doc); curr["sha"] != before["sha"] {
		t.Fatal("draft changed HEAD")
	}
	apply["dryRun"] = false
	if code, out := postDesignDoc(t, ts, "/v1/design-docs/apply", apply); code != 200 {
		t.Fatal(code, out)
	}
	if code, _ := get(t, ts, draftPath); code != 404 {
		t.Fatal("draft not consumed")
	}
	if _, curr := get(t, ts, doc); curr["content"] != stage["content"] {
		t.Fatal(curr["content"])
	}
}
