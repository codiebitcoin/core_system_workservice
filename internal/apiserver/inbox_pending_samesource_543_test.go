package apiserver

// inbox_pending_samesource_543_test.go —— #543 五处待审数字同源收口（API 字段面回归锚）：
// R-ENG-20 badge/tab/API 字段同源同值——同一载荷里 approvals.pending 必须恒等于
// len(approvals.items)（消费面读 items.length 或 pending 恒同值），且顶层 asOf 在册
// （前端缓存回写代次闸时钟，旧 snapshot 晚到不得复活旧数）。
// 文档依据：core_design concepts/notification.md §6 规则 7 + rule_eng.md R-ENG-20。
import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/flowbind"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/proposal"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/repository"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/scheme"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/workflow"
)

// TestInboxPendingEqualsItemsLength543 —— #543 判定句②③：pending==items.length 且 asOf 可解析。
func TestInboxPendingEqualsItemsLength543(t *testing.T) {
	content := "---\napiVersion: core/v1\nkind: Proposal\nmetadata: {name: prop-543, scope: global}\nspec:\n  title: 待批提案\n  status: submitted\n---\n正文\n"
	if _, ok := proposal.Parse([]byte(content)); !ok {
		t.Fatalf("夹具 Proposal 解析失败——形态漂移")
	}
	objs := &fakeObjSrc{objs: []*repository.Object{{Kind: "Proposal", Scope: "global", Name: "prop-543", Content: []byte(content)}}}
	sch := &scheme.Scheme{}
	sync := &flowbind.SyncApprovals{Log: flowbind.NewApprovalLog(nil)}
	ts := httptest.NewServer(New(sch, objs, nil, nil, workflow.NewTriggerHub(nil), nil, nil, nil, nil,
		WithInboxFace(sync)))
	defer ts.Close()
	code, box := get(t, ts, "/v1/inbox")
	if code != 200 {
		t.Fatalf("inbox 应 200，得 %d", code)
	}
	ap, _ := box["approvals"].(map[string]any)
	if ap == nil {
		t.Fatalf("approvals 桶缺席: %v", box)
	}
	items, _ := ap["items"].([]any)
	pending, _ := ap["pending"].(float64)
	if int(pending) != len(items) {
		t.Fatalf("#543 approvals.pending=%d != items.length=%d（API 字段面同源同值失守）", int(pending), len(items))
	}
	if len(items) != 1 {
		t.Fatalf("夹具应恰 1 条待批行，得 %d", len(items))
	}
	// 判定句③：asOf 在册且可解析（前端代次闸时钟——缺席=旧 snapshot 无法判别）。
	asOf, _ := box["asOf"].(string)
	if asOf == "" {
		t.Fatalf("#543 顶层 asOf 缺席——前端缓存回写代次闸无时钟")
	}
	if _, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(asOf)); err != nil {
		t.Fatalf("#543 asOf 不可解析（%q）: %v", asOf, err)
	}
}
