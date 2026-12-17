// handoff.go —— 类型化交接物契约（2026-12-17 用户裁定）：
//
//	「交接产物要设置类型。原因交接物判断，上游做自己判断。」
//	「这种交接物有没有在 work scheme 做设置，或者单独的交接物 scheme。
//	  work scheme 的时候 llm 就制定返回必须按交接物返回。然后再后面判断。」
//
// 缘起：#513 重验会话零改动报 done 被 zero-commit-gap 闸一刀拒收——但「修复已在基线内」
// 的零改动重验是合法产出。根因=回执无类型：引擎无法区分「偷懒没写码」与「核验后确认无需写码」。
//
// 契约：developer 会话回执必须携带**类型化交接物**（回执文本尾部的 handoff 标记行）：
//
//	handoff: code-change     # 默认型：真实写码。验收=分支 diff/commit 在案（HasCommits），
//	                         #   回执须含 commit sha/地址；零 diff 即拒收并注入返工规则。
//	handoff: verify-only     # 零改动重验：合法零 diff。验收=回执附核对证据（≥2 条：
//	                         #   修复已在基线的 ancestry/commit 在册证据、回归用例绿、build/vet 基线）。
//	handoff: defer-confirm   # 确认 defer：上游自判无需修复。验收=附 defer 依据（原因+依据锚）。
//	handoff: doc-update      # 纯文档改动。验收=附文档清单（filesTouched 即证据）。
//
// 类型集即「交接物 scheme」的机读面：ServiceDesc/Agent 设计侧可按 op 配置允许类型集
// （AllowedHandoffTypes 缺省全集；job/briefing 注入 HandoffContractText 让会话第一次就按契约返回）。
// 验收失败=拒收 + 返工规则（ReworkRuleText）注入重派 briefing——「打回时返回规则让它重新给 commit」。
package workflow

import (
	"fmt"
	"strings"
)

// HandoffType 交接物类型闭合集。
type HandoffType string

const (
	HandoffCodeChange   HandoffType = "code-change"   // 真实写码（默认型：须 commit 证据）
	HandoffVerifyOnly   HandoffType = "verify-only"   // 零改动重验（须核对证据）
	HandoffDeferConfirm HandoffType = "defer-confirm" // 确认 defer（须依据）
	HandoffDocUpdate    HandoffType = "doc-update"    // 纯文档改动（filesTouched 即证据）
)

// handoffTypeSet 合法类型闭合集。
var handoffTypeSet = map[HandoffType]bool{
	HandoffCodeChange: true, HandoffVerifyOnly: true,
	HandoffDeferConfirm: true, HandoffDocUpdate: true,
}

// Handoff 解析后的类型化交接物。
type Handoff struct {
	Type     HandoffType
	Evidence []string // 核对证据/依据行（verify-only/defer-confirm 必填）
	Commits  []string // commit sha/地址（code-change 须回执自报——引擎 HasCommits 复核）
	Note     string
}

// HandoffContractText 交接物契约文本（briefing 注入——developer develop 会话首次即按契约返回）。
func HandoffContractText() string {
	return "交接物契约：回执末尾必须带 handoff 标记行，按实际产出自判类型——" +
		"handoff: code-change（真实写码：回执须含 commit sha/地址，分支须有真 commit）｜" +
		"handoff: verify-only（零改动重验：附核对证据——修复 commit 已在基线的证据/回归用例绿/build 基线，≥2 条）｜" +
		"handoff: defer-confirm（确认无需修复：附原因与依据锚）｜" +
		"handoff: doc-update（纯文档改动）。" +
		"不带标记=按 code-change 验收：零 diff 将被拒收并打回重做。"
}

// ReworkRuleText 返工规则文本（零 commit 拒收时随重派 briefing 注入——「打回时返回规则
// 让它重新给出相应 commit 地址」）。
func ReworkRuleText(repo, issue string) string {
	return fmt.Sprintf("返工规则：上轮会话报 done 但 %s#%s 分支零 diff/commit，已被 zero-commit-gap 闸拒收。本轮必须二选一："+
		"①真实写码修复并在回执给出相应 commit 地址（sha 或分支+sha——零 diff 的 done 不再被接受）；"+
		"②经核对确认无需写码（修复已在基线/无需修复），回执末尾显式声明 handoff: verify-only（附核对证据 ≥2 条）或 handoff: defer-confirm（附依据）。"+
		HandoffContractText(), repo, issue)
}

// ParseHandoff 从会话回执文本解析类型化交接物（标记行=「handoff: <type>」行首或 [handoff:<type>] 形态；
// 标记行后的「  - 」行/连续非空行并入证据；未找到标记=ok=false（按默认 code-change 验收））。
func ParseHandoff(reply string) (Handoff, bool) {
	h := Handoff{}
	if strings.TrimSpace(reply) == "" {
		return h, false
	}
	lines := strings.Split(reply, "\n")
	idx, inEvidence := -1, false
	for i, ln := range lines {
		t := strings.TrimSpace(ln)
		low := strings.ToLower(t)
		switch {
		case strings.HasPrefix(low, "handoff:"):
			raw := HandoffType(strings.TrimSpace(t[len("handoff:"):]))
			raw = HandoffType(strings.TrimPrefix(string(raw), "["))
			raw = HandoffType(strings.TrimSuffix(string(raw), "]"))
			if handoffTypeSet[raw] {
				h.Type = raw
				idx = i
			}
		case strings.HasPrefix(low, "[handoff:") && strings.HasSuffix(low, "]"):
			raw := HandoffType(strings.TrimSuffix(strings.TrimPrefix(low, "[handoff:"), "]"))
			if handoffTypeSet[raw] {
				h.Type = raw
				idx = i
			}
		}
		if idx >= 0 && i > idx {
			if t == "" {
				if inEvidence {
					break // 证据段结束（空行收口）
				}
				continue
			}
			inEvidence = true
			h.Evidence = append(h.Evidence, strings.TrimLeft(t, "-*• "))
		}
	}
	if idx < 0 {
		return h, false
	}
	return h, true
}

// ValidateHandoff 按类型验收。返回 (ok, 拒收原因)。hasCommits=引擎侧分支 diff/commit 在案。
func ValidateHandoff(h Handoff, hasCommits bool) (bool, string) {
	switch h.Type {
	case HandoffVerifyOnly:
		if hasCommits {
			return true, "" // 有 commit 更好——类型声明只是补充语境
		}
		if len(h.Evidence) < 2 {
			return false, "verify-only 须附核对证据 ≥2 条（修复已在基线的证据/回归用例绿/build 基线）"
		}
		return true, ""
	case HandoffDeferConfirm:
		if len(h.Evidence) == 0 {
			return false, "defer-confirm 须附 defer 依据（原因+依据锚）"
		}
		return true, ""
	case HandoffDocUpdate:
		return true, "" // 纯文档改动——filesTouched 即证据（引擎侧另有 docs 账）
	default: // code-change（含缺省无标记——按 code-change 验收）
		if hasCommits {
			return true, ""
		}
		return false, "code-change 零 diff/commit——回执须给出相应 commit 地址（sha/分支+sha）；确认无需写码请显式声明 handoff: verify-only"
	}
}
