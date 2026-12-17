// developer_loop_selfupdate.go —— #516 cored-self-update 判定分支（judgeDeveloperLoop
// 的 params.kind=self-update 入口）。
//
// 背景（run 924 实证）：cored-self-update 工作流对象声明了判定词形 upgrade|current
// 与 params.kind: self-update，但共享判定器没有该分支——timer 触发的 run 永远落
// 「事件没有已登记的代码修复计划或可执行的运维动作」缺省 close，而对象 Analyzing
// 迁移表又只声明了 upgrade|current → close 查 stepByTable 不中 → 挂死
// （NodeExecute 未声明回执对应的迁移: close）。本文件落两半：
//
//  1. judgeSelfUpdate 判定分支：按节点声明 params（repo/bin 测试可注入覆写）读共享
//     状态面，输出 upgrade|current|close（词形与 #372 自升级判定/文档声明对齐）；
//  2. opsSelfUpgradeState 共享读面：判定器与 #446 运维域 selfupgrade/probe 工具
//     同一真值（配置=env/装配缺省，节点声明覆写优先）——两处消费零分叉。
//
// 判据口径（docs/self-upgrade.md §判定 同源）：
//   - upgrade：线上二进制落后远端基线（selfUpgradeBehind372 的 unknown=诚实落后口径
//     一致——线上二进制不可读/无版本戳也判落后）；
//   - current：已对齐；或远端基线不可读（target 缺席=缺席不升级，零副作用）；
//   - close：判定分支内部错误兜底（诚实关闭留因——对象 Analyzing 须声明 close 边，
//     #516 模板/对象同修）。
package main

import (
	"encoding/json"
	"strings"
)

// selfUpdateKind 节点 params.kind 词形（工作流对象声明值——声明驱动，不另立词表）。
const selfUpdateKind = "self-update"

// selfUpgradeProbeState 自升级判定读面投影（selfupgrade/probe builtin 动作输出的
// 最小面——behind/checked/target/repo/bin/gap；两处消费同一形状零分叉）。
type selfUpgradeProbeState struct {
	Enabled bool
	Repo    string
	Bin     string
	Target  string
	Behind  bool
	Checked bool
	Gap     string
}

// selfUpgradeProbeDefault 缺省探针（#372 同款判定面——gitHeadOf372 +
// selfUpgradeBehind372）；测试注入替换（零触网零旁路）。
var selfUpgradeProbeDefault = selfUpgradeProbe372

// opsSelfUpgradeState 共享状态读面：配置（env/装配缺省）+ 节点声明覆写 → behind 判定。
// probes=注入面（nil=selfUpgradeProbeDefault）；repo/bin 空值以节点声明覆写（声明值
// 优先，零隐式改写）。只读零副作用。
func opsSelfUpgradeState(params map[string]any, probes func(string, string) selfUpgradeProbeState) selfUpgradeProbeState {
	cfg := selfUpgradeConfig372Of()
	repo, bin := cfg.Repo, cfg.Bin
	if v, _ := params["repo"].(string); strings.TrimSpace(v) != "" {
		repo = strings.TrimSpace(v)
	}
	if v, _ := params["bin"].(string); strings.TrimSpace(v) != "" {
		bin = strings.TrimSpace(v)
	}
	if probes == nil {
		probes = selfUpgradeProbeDefault
	}
	return probes(repo, bin)
}

// selfUpgradeProbe372 缺省探针：#372 同款判定面（gitHeadOf372 + selfUpgradeBehind372）。
func selfUpgradeProbe372(repo, bin string) selfUpgradeProbeState {
	out := selfUpgradeProbeState{Repo: repo, Bin: bin}
	if repo == "" {
		out.Gap = "repo 缺席（CORE_SYSTEM_SELF_UPGRADE_REPO 未声明且检出映射未命中）——behind 判定缺席"
		return out
	}
	target := gitHeadOf372(repo, "origin/main")
	if target == "" {
		out.Gap = "远端基线不可读（origin/main HEAD 解析缺席）——缺席不升级"
		return out
	}
	out.Target = target
	behind, checked := selfUpgradeBehind372(bin, target)
	out.Behind, out.Checked = behind, checked
	return out
}

// judgeSelfUpdate self-update 判定分支入口（词形=upgrade|current|close——对象 Analyzing
// 声明表三词对齐；判据读面=opsSelfUpgradeState 共享面）。
func judgeSelfUpdate(raw json.RawMessage) (json.RawMessage, error) {
	var req struct {
		Params map[string]any
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, err
	}
	return judgeSelfUpdateBody(req.Params), nil
}

// judgeSelfUpdateBody 判定主体（params=节点声明面合并后的载荷；只读零副作用，
// 留痕面=run history note 由引擎侧承担）。
func judgeSelfUpdateBody(params map[string]any) json.RawMessage {
	state := opsSelfUpgradeState(params, nil)
	decision, basis := "", ""
	result := map[string]any{"repo": state.Repo, "bin": state.Bin, "target": state.Target}
	switch {
	case state.Target != "" && state.Behind:
		decision, basis = "upgrade", "线上二进制落后远端基线（target="+shortSha(state.Target)+"）"
	case state.Target != "":
		decision, basis = "current", "版本已对齐（target="+shortSha(state.Target)+"）"
	default:
		// 基线不可读/检出缺席=诚实关闭（缺席不升级——零副作用收尾，因随留痕可见）。
		decision, basis = "close", "self-update 判定缺席："+state.Gap
	}
	result["reason"] = basis
	out, err := json.Marshal(map[string]any{"decision": decision, "reason": basis, "result": result})
	if err != nil {
		return json.RawMessage(`{"decision":"close","reason":"self-update 判定输出编码失败","result":{}}`)
	}
	return out
}

// shortSha 判定因由里的 sha 短词形（7 位——与 #372 日志词形一致）。
func shortSha(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}
