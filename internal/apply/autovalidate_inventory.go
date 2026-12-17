// autovalidate_inventory.go —— validate 定义盘点面（2026-12-17 用户令「看看哪些 scheme
// 没有有 validate 定义」）：逐注册 kind 判 builtin（spec 规则非空）/design（validate/<kind>.md）
// 两侧定义有无——缺双侧=无 validate 定义（autovalidate 不触发，inventory 诚实可见）。
package apply

import (
	"sort"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/scheme"
)

// KindValidateDef 单 kind 的 validate 定义盘点行。
type KindValidateDef struct {
	Kind       string `json:"kind"`
	BuiltinDef bool   `json:"builtinDef"` // 注册 spec 规则非空（R-TYPE checker 源）
	DesignDoc  bool   `json:"designDoc"`  // 设计仓 validate/<kind>.md 在册
	HasDef     bool   `json:"hasDef"`     // 双侧任一在册
}

// ValidateDefInventory 全量盘点（kinds 按 name 排序——输出稳定可 diff）。
func ValidateDefInventory(s *scheme.Scheme, list DesignLister) []KindValidateDef {
	if s == nil {
		return nil
	}
	var files map[string]bool
	if list != nil {
		if fs, err := list.List(); err == nil {
			files = make(map[string]bool, len(fs))
			for _, f := range fs {
				files[f.Path] = true
			}
		}
	}
	kinds := s.ListKinds()
	out := make([]KindValidateDef, 0, len(kinds))
	for _, k := range kinds {
		design := false
		if files != nil && files["validate/"+k.Name+".md"] {
			design = true
		}
		builtin := len(k.Spec) > 0
		out = append(out, KindValidateDef{Kind: k.Name, BuiltinDef: builtin, DesignDoc: design, HasDef: builtin || design})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Kind < out[j].Kind })
	return out
}
