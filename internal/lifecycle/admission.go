package lifecycle

import (
	"context"
	"fmt"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/scheme"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/sysref"
	"strings"
)

func SystemOf(ref string) string {
	parts := strings.Split(strings.TrimSpace(ref), "/")
	for i, p := range parts {
		if p == "systems" && i+1 < len(parts) {
			return parts[i+1]
		}
	}
	if len(parts) >= 3 {
		if parts[0] == "ServiceDesc" {
			return parts[2]
		}
		return parts[1]
	}
	return parts[0]
}

func (g *Graph) ResolveSystem(name string, sch *scheme.Scheme) string {
	if s, ok := g.System(name); ok && s.Source == "ServiceDesc" {
		return name
	}
	for _, sys := range g.Systems {
		if sys.Source == "ServiceDesc" && text(g.specs[sys.Root]["workflowScope"]) == name && name != "" {
			return sys.Name
		}
	}
	if alias, ok := sch.ScopeSystem(name); ok {
		return alias
	}
	return name
}

// Manual, event, timer, replay and task starts share this gate.
// Only the lifecycle dispatcher can supply an approved receipt.
func Admission(ctx context.Context, r Reader, sch *scheme.Scheme, changeSystem, involved, event string, refs ...string) string {
	if event == "SystemChannel" {
		return "系统变动只允许通过 ChangePlan 审批后执行"
	}
	if sch == nil || !sch.ReadAdmitted("ChangePlan") {
		return ""
	}
	keys := map[string]bool{}
	for _, ref := range append(refs, changeSystem, involved) {
		name := SystemOf(ref)
		if name == "" || name == "global" || name == "builtin" {
			continue
		}
		keys[name] = true
		if alias, ok := sch.ScopeSystem(name); ok {
			keys[alias] = true
		}
	}
	if len(keys) == 0 {
		return ""
	}
	rows, err := r.List(ctx, "ServiceDesc", "")
	if err != nil {
		return "无法核对系统登记"
	}
	var states map[string]SystemStatus
	approved := false
	for _, o := range rows {
		if o == nil {
			continue
		}
		spec, err := sysref.Fields(o.Content)
		if !keys[o.Name] && !keys[text(spec["workflowScope"])] {
			continue
		}
		if err != nil {
			return "无法核对系统声明"
		}
		if states == nil {
			states, err = Statuses(ctx, r)
			if err != nil {
				return "无法核对系统状态"
			}
		}
		st, ok := states[o.Name]
		if !ok {
			st = InitialStatus(spec)
		}
		rule, _ := scheme.SystemRule(st.State)
		if rule.Execution == "change" && o.Name == changeSystem && involved != "" && involved == st.Receipt {
			approved = true
			continue
		}
		if rule.Execution != "normal" {
			return fmt.Sprintf("系统 %s 为 %s，禁止直接启动流程", o.Name, st.State)
		}
	}
	if changeSystem != "" && !approved {
		return "系统计划已失效"
	}
	return ""
}
