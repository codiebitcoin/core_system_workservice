// The self-update judge and the operations probe share the same version check.
package main

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/approvaldiff"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/scheme"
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
	target := gitHeadOf372(repo, approvaldiff.OriginBase(nil, repo))
	if target == "" {
		out.Gap = "远端基线不可读（远端默认分支 HEAD 解析缺席）——缺席不升级"
		return out
	}
	out.Target = target
	behind, checked := selfUpgradeBehind372(bin, target)
	out.Behind, out.Checked = behind, checked
	return out
}

// judgeSelfUpdateBody 判定主体（params=节点声明面合并后的载荷；只读零副作用，
// 留痕面=run history note 由引擎侧承担）。
func judgeSelfUpdateBody(params map[string]any) json.RawMessage {
	// The comparison channel is configured by the deployment only. Workflow
	// input cannot choose a network destination, credentials or an executable.
	if remote := os.Getenv("CORE_SYSTEM_UPDATE_CHECK_REMOTE"); remote != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		return compareChannel(ctx, remote, os.Getenv("CORE_SYSTEM_UPDATE_CHECK_REF"), os.Getenv("CORE_SYSTEM_UPDATE_CHECK_BASE"), readChannel)
	}
	state := opsSelfUpgradeState(params, nil)
	decision, basis := "", ""
	result := map[string]any{"repo": state.Repo, "bin": state.Bin, "target": state.Target}
	switch {
	case state.Target != "" && !state.Checked:
		decision, basis = "unsupported", "不支持自动升级，本机版本无法核实"
	case state.Target != "" && state.Behind:
		decision, basis = "upgrade", "线上二进制落后远端基线（target="+shortSha(state.Target)+"）"
	case state.Target != "":
		decision, basis = "current", "版本已对齐（target="+shortSha(state.Target)+"）"
	default:
		decision, basis = "unsupported", "不支持自动升级，无法核对仓库基线。"+state.Gap
	}
	result["checked"] = state.Checked && state.Target != ""
	result["reason"] = basis
	out, err := json.Marshal(map[string]any{"decision": decision, "reason": basis, "result": result})
	if err != nil {
		return json.RawMessage(`{"decision":"unsupported","reason":"self-update 判定输出编码失败","result":{}}`)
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

// A downstream build may not share the upstream commit id. Compare the
// operator-reviewed baseline with the advertised ref without assuming ancestry.
func compareChannel(ctx context.Context, remote, ref, base string, read func(context.Context, string, string) string) json.RawMessage {
	decision, why, target := "unsupported", "未能核实上游或已审核的基线", ""
	valid := regexp.MustCompile("^[0-9a-f]{40}$")
	u, err := url.Parse(remote)
	if err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.RawQuery == "" && u.Fragment == "" && strings.HasPrefix(ref, "refs/heads/") && valid.MatchString(base) {
		target = read(ctx, remote, ref)
		if valid.MatchString(target) {
			decision, why = "current", "上游与已审核基线一致"
			if target != base {
				decision, why = "upgrade", "上游已变化，需要核对差异并审批"
			}
		} else {
			target = ""
		}
	}
	out, _ := json.Marshal(map[string]any{"decision": decision, "reason": why, "result": map[string]any{"checked": target != "", "target": target, "reason": why}})
	return out
}

func readChannel(ctx context.Context, remote, ref string) string {
	cmd := exec.CommandContext(ctx, "git", "-c", "http.followRedirects=false", "ls-remote", "--refs", "--exit-code", remote, ref)
	env, ok := updateCheckEnvironment(os.Getenv("CORE_SYSTEM_UPDATE_CHECK_PROXY"))
	if !ok {
		return ""
	}
	cmd.Env = env
	out, err := cmd.Output()
	fields := strings.Fields(string(out))
	if err != nil || len(fields) != 2 || fields[1] != ref {
		return ""
	}
	return fields[0]
}

// Only the read-only HTTPS upstream check receives this deployment setting.
// Never inherit the service's environment or fall back to a direct connection
// on a malformed proxy configuration.
func updateCheckEnvironment(proxy string) ([]string, bool) {
	env := []string{"PATH=" + os.Getenv("PATH"), "GIT_TERMINAL_PROMPT=0", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull}
	if proxy != "" {
		if scheme.ValidateProxyEndpoint(proxy) != nil {
			return nil, false
		}
		env = append(env, "https_proxy="+proxy)
	}
	return env, true
}
