package apiserver

import (
	"testing"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/runtimestore"
)

// TestJudgeOnlyRowFlag proposal judge-run-visibility：持久行证据还原判定（HistoryJSON +
// SpecJSON 侧车 → workflow.IsJudgeOnlyRun 单点）。
func TestJudgeOnlyRowFlag(t *testing.T) {
	judgeHist := `[{"from":"Idle","to":"Analyzing","on":"advance"},{"from":"Analyzing","to":"Reporting","on":"observe-only"},{"from":"Reporting","to":"Reporting","on":"converged"}]`
	devHist := `[{"from":"Idle","to":"Analyzing","on":"advance"},{"from":"Analyzing","to":"AwaitingApproval","on":"worth_fixing"},{"from":"AwaitingApproval","to":"Reporting","on":"advance"},{"from":"Reporting","to":"Reporting","on":"converged"}]`
	row := func(hist, spec string) runtimestore.RunRow {
		return runtimestore.RunRow{Run: 9, Workflow: "core-system-developer-loop", Phase: "Reporting", Status: "converged", HistoryJSON: hist, SpecJSON: spec}
	}
	if !judgeOnlyRowFlag(row(judgeHist, "")) {
		t.Fatalf("observe-only 直迁收敛行应判仅判定")
	}
	if judgeOnlyRowFlag(row(devHist, "")) {
		t.Fatalf("经 AwaitingApproval 的执行行不应判仅判定")
	}
	// 侧车：子 run 在册=保留（侧车值=JSON 字符串词形——persist.go mustJSON 同源）
	spec := `{"subRuns":"[{\"run\":10,\"status\":\"spawned\"}]"}`
	if judgeOnlyRowFlag(row(judgeHist, spec)) {
		t.Fatalf("侧车 subRuns 在册应保留")
	}
	// 侧车：parentRun>0=子 run 本体，保留
	if judgeOnlyRowFlag(row(judgeHist, `{"parentRun":"3"}`)) {
		t.Fatalf("parentRun 行应保留")
	}
	// 侧车：执行面产物=保留
	if judgeOnlyRowFlag(row(judgeHist, `{"nodeArtifacts":"[{\"kind\":\"WorkflowPlan\",\"role\":\"plan\",\"name\":\"p\"}]"}`)) {
		t.Fatalf("plan 产物行应保留")
	}
	// 坏 JSON=证据不全，保留（不误收）
	if judgeOnlyRowFlag(row("{bad", "{bad")) {
		t.Fatalf("坏 JSON 证据不全应保留")
	}
	// 在途/失败恒 false
	r := row(judgeHist, "")
	r.Status = "failed"
	if judgeOnlyRowFlag(r) {
		t.Fatalf("failed 行应保留")
	}
}

// TestApplyJudgeOnlyMeta proposal judge-run-visibility：载荷根元数据词形（mode 原样随行 +
// collapse 态 hidden 计数；非 collapse 恒 hidden=0）。
func TestApplyJudgeOnlyMeta(t *testing.T) {
	p := map[string]any{"runs": []map[string]any{
		{"run": int64(1), "judgeOnly": true},
		{"run": int64(2), "judgeOnly": false},
		{"run": int64(3)}, // 键缺席（default-visible 瘦行词形）
	}}
	applyJudgeOnlyMeta(p, true, "default-hidden")
	meta, _ := p["judgeOnly"].(map[string]any)
	if meta["collapse"] != true || meta["mode"] != "default-hidden" || meta["hidden"] != 1 {
		t.Fatalf("collapse 元数据不符：%v", meta)
	}
	p2 := map[string]any{"runs": p["runs"]}
	applyJudgeOnlyMeta(p2, false, "default-visible")
	meta2, _ := p2["judgeOnly"].(map[string]any)
	if meta2["collapse"] != false || meta2["hidden"] != 0 {
		t.Fatalf("default-visible 应完整列表 hidden=0：%v", meta2)
	}
}
