// autovalidate_test.go —— 入库后自动 validate 面（2026-12-17 用户令）回归：
//   - 开关三态：请求级 Options.AutoValidate=false 关；scheme 配置 runtime.apply.autoValidate=false 关；
//     缺省（双缺省 true）=开；
//   - 引擎自写抑制：kind=Proposal 不再触发报告（防自激环）；
//   - validate 定义判定：builtin（spec 规则非空）/design（validate/<kind>.md）双侧任一在册即有定义；
//   - 报告落 Proposal：verdict/findings 进 status=submitted 提案（chat/agent session 同路径）。
package apply

import (
	"context"
	"strings"
	"testing"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/repository"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/scheme"
	"gopkg.in/yaml.v3"
)

func autoValidateScheme() []byte {
	return []byte(`apiVersion: core/v1
kind: Scheme
metadata: {name: test, scope: builtin}
spec:
  version: core/v1
  kinds:
    - {kind: Agent, builtin: true, storage: global/agents/<name>/agent.yaml, spec: {autoLevel: "all|draft|never", name: "?string"}}
    - {kind: Bare, builtin: true, storage: global/bare/<name>.yaml}
  runtime:
    apply:
      autoValidate: true
      autoValidateProposal: true
`)
}

func cfgOf(t *testing.T, yamlBytes []byte) (bool, bool) {
	t.Helper()
	s, err := scheme.Load(yamlBytes)
	if err != nil {
		t.Fatalf("scheme load: %v", err)
	}
	return autoValidateCfgOf(s)
}

func TestAutoValidateCfgDefaults(t *testing.T) {
	en, prop := cfgOf(t, autoValidateScheme())
	if !en || !prop {
		t.Fatalf("显式 true 应读到 true，得 %v/%v", en, prop)
	}
	s2, err2 := scheme.Load([]byte("apiVersion: core/v1\nkind: Scheme\nmetadata: {name: t, scope: builtin}\nspec:\n  version: core/v1\n  kinds:\n    - {kind: Agent, builtin: true, storage: global/agents/<name>/agent.yaml}\n"))
	if err2 != nil {
		t.Fatalf("minimal scheme load: %v", err2)
	}
	en2, prop2 := autoValidateCfgOf(s2)
	if !en2 || !prop2 {
		t.Fatalf("缺席=缺省 true，得 %v/%v", en2, prop2)
	}
	off := "apiVersion: core/v1\nkind: Scheme\nmetadata: {name: t, scope: builtin}\nspec:\n  version: core/v1\n  kinds:\n    - {kind: Agent, builtin: true, storage: global/agents/<name>/agent.yaml}\n  runtime:\n    apply:\n      autoValidate: false\n"
	if en3, _ := cfgOf(t, []byte(off)); en3 {
		t.Fatalf("runtime.apply.autoValidate=false 应读到 false")
	}
}

func TestValidateDefOfBuiltinAndDesign(t *testing.T) {
	s, _ := scheme.Load([]byte(autoValidateScheme()))
	k, _ := s.Lookup("Agent")
	builtin, design, has := validateDefOf(&k, nil, "Agent")
	if !builtin || design || !has {
		t.Fatalf("Agent: spec 非空=有 builtin 定义，得 builtin=%v design=%v has=%v", builtin, design, has)
	}
	bare, _ := s.Lookup("Bare")
	b2, d2, has2 := validateDefOf(&bare, nil, "Bare")
	if b2 || d2 || has2 {
		t.Fatalf("Bare: spec 空=无定义，得 %v/%v/%v", b2, d2, has2)
	}
}

func TestValidateDefInventory(t *testing.T) {
	s, _ := scheme.Load([]byte(autoValidateScheme()))
	inv := ValidateDefInventory(s, nil)
	if len(inv) != 2 {
		t.Fatalf("应盘点 2 kind，得 %d", len(inv))
	}
	if inv[0].Kind != "Agent" || !inv[0].BuiltinDef || !inv[0].HasDef {
		t.Fatalf("Agent 行不符: %+v", inv[0])
	}
	if inv[1].Kind != "Bare" || inv[1].BuiltinDef || inv[1].HasDef {
		t.Fatalf("Bare 行=无 validate 定义（inventory 诚实面）: %+v", inv[1])
	}
}

func TestAutoValidateAfterApplyGates(t *testing.T) {
	s, _ := scheme.Load([]byte(autoValidateScheme()))
	e := &Engine{Sch: s}
	off := false
	obj := []byte("apiVersion: core/v1\nkind: Agent\nmetadata: {name: a, scope: global}\nspec: {autoLevel: all}\n")
	var doc map[string]any
	_ = yaml.Unmarshal(obj, &doc)

	// ① 请求级关闭=零动作。
	if e.AutoValidateAfterApply(context.Background(), mustObj(t, obj), 1, "create", Options{AutoValidate: &off}) {
		t.Fatalf("AutoValidate=false 应零动作")
	}
	// ② 引擎自写抑制：Proposal kind 不触发（防自激环）。
	if e.AutoValidateAfterApply(context.Background(), mustObj(t, []byte("apiVersion: core/v1\nkind: Proposal\nmetadata: {name: p, scope: global}\nspec: {title: t, summary: s, status: submitted}\n")), 1, "create", Options{}) {
		t.Fatalf("Proposal kind 应被抑制")
	}
	// ③ noop 不触发。
	if e.AutoValidateAfterApply(context.Background(), mustObj(t, obj), 1, "noop", Options{}) {
		t.Fatalf("noop 应零动作")
	}
	_ = strings.TrimSpace
}

// TestAutoValidatePassEmitsNoProposal —— 2026-12-17 用户令「scheme validate 不是权限审批」：
// pass/零发现=纯日志零提案（此前 pass 也落「仅作报告归档」提案卡=审批队列纯噪音）。
// 钩子若仍把 pass 送 emitValidateProposal，会在 Apply 缺席处炸出——本测即回归锚。
func TestAutoValidatePassEmitsNoProposal(t *testing.T) {
	s, _ := scheme.Load([]byte(autoValidateScheme()))
	e := &Engine{Sch: s} // Repo/Apply 缺席——pass 路径必须在其之前返回
	obj := []byte("apiVersion: core/v1\nkind: Agent\nmetadata: {name: a, scope: global}\nspec: {autoLevel: all}\n")
	if e.AutoValidateAfterApply(context.Background(), mustObj(t, obj), 1, "create", Options{}) {
		t.Fatalf("pass/零发现应零提案零动作")
	}
}

func TestBuiltinValidateRunPassAndFail(t *testing.T) {
	s, _ := scheme.Load([]byte(autoValidateScheme()))
	e := &Engine{Sch: s}
	good := []byte("apiVersion: core/v1\nkind: Agent\nmetadata: {name: a, scope: global}\nspec: {autoLevel: all}\n")
	verdict, findings := e.builtinValidateRun(mustObj(t, good), good)
	if verdict != "pass" || len(findings) != 0 {
		t.Fatalf("合规对象应 pass 零发现，得 %s %v", verdict, findings)
	}
	bad := []byte("apiVersion: core/v1\nkind: Agent\nmetadata: {name: b, scope: global}\nspec: {autoLevel: bogus}\n")
	verdict2, findings2 := e.builtinValidateRun(mustObj(t, bad), bad)
	if verdict2 != "fail" || len(findings2) == 0 {
		t.Fatalf("违规对象应 fail 有发现，得 %s %v", verdict2, findings2)
	}
}

func mustObj(t *testing.T, content []byte) *repository.Object {
	t.Helper()
	var doc struct {
		Kind   string `yaml:"kind"`
		Meta   struct {
			Name  string `yaml:"name"`
			Scope string `yaml:"scope"`
		} `yaml:"metadata"`
	}
	if err := yaml.Unmarshal(content, &doc); err != nil {
		t.Fatalf("obj parse: %v", err)
	}
	return &repository.Object{Kind: doc.Kind, Scope: doc.Meta.Scope, Name: doc.Meta.Name, Content: content}
}
