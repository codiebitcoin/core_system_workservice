// handoff_test.go —— 类型化交接物契约回归（2026-12-17 用户裁定）：
//   - 解析：handoff: 标记行 + [handoff:<type>] 形态 + 证据段收口；
//   - 验收：code-change 零 commit 拒收（返工规则在案）／verify-only 须证据 ≥2／
//     defer-confirm 须依据／有 commit 时任何类型放行；
//   - 无标记=按 code-change 验收（缺省型）。
package workflow

import (
	"strings"
	"testing"
)

func TestParseHandoffVerifyOnlyWithEvidence(t *testing.T) {
	reply := "执行结论（#513 零改动重验）\n做了什么：领单核对发现修复已全数落在基线内——本会话零改动。\n" +
		"handoff: verify-only\n  - 修复 commit 5384f531b 已包含于 main（merge-base --is-ancestor 双向确认）\n" +
		"  - 回归用例 3/3 pass\n  - build 绿\n"
	h, ok := ParseHandoff(reply)
	if !ok || h.Type != HandoffVerifyOnly || len(h.Evidence) < 2 {
		t.Fatalf("verify-only 解析不符: ok=%v type=%s evidence=%v", ok, h.Type, h.Evidence)
	}
	if ok2, why := ValidateHandoff(h, false); !ok2 {
		t.Fatalf("verify-only 证据充足应放行: %s", why)
	}
}

func TestParseHandoffBracketForm(t *testing.T) {
	h, ok := ParseHandoff("核对完成\n[handoff:defer-confirm]\n- 依据：上游已 defer")
	if !ok || h.Type != HandoffDeferConfirm || len(h.Evidence) != 1 {
		t.Fatalf("形态解析不符: ok=%v type=%s evidence=%v", ok, h.Type, h.Evidence)
	}
	if ok, why := ValidateHandoff(h, false); !ok {
		t.Fatalf("defer-confirm 附依据应放行: %s", why)
	}
}

func TestValidateCodeChangeWithoutCommitRejected(t *testing.T) {
	// 无标记=缺省 code-change：零 commit 拒收。
	h, _ := ParseHandoff("执行结论 verdict done\nfilesTouched:")
	if ok, why := ValidateHandoff(h, false); ok {
		t.Fatalf("无标记零 commit 应拒收")
	} else if !strings.Contains(why, "commit") {
		t.Fatalf("拒收原因应指向 commit: %s", why)
	}
	// 有 commit 放行。
	if ok, _ := ValidateHandoff(Handoff{Type: HandoffCodeChange}, true); !ok {
		t.Fatalf("有 commit 应放行")
	}
}

func TestValidateVerifyOnlyInsufficientEvidence(t *testing.T) {
	h := Handoff{Type: HandoffVerifyOnly, Evidence: []string{"只写了一句"}}
	if ok, why := ValidateHandoff(h, false); ok {
		t.Fatalf("verify-only 证据不足应拒收")
	} else if why == "" {
		t.Fatalf("拒收原因应非空")
	}
}

func TestReworkRuleTextMentionsCommitAddress(t *testing.T) {
	txt := ReworkRuleText("core_system_workservice", "513")
	if !strings.Contains(txt, "commit 地址") || !strings.Contains(txt, "verify-only") {
		t.Fatalf("返工规则应含 commit 地址要求与 verify-only 出口: %s", txt)
	}
}
