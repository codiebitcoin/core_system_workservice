// issue350_kind_coverage_test.go —— issue #350 同族核漏回归：「读面认的 kind/docType 形态
// apply 面必认」——default_scheme.yaml 注册表全覆盖三闸：
//   ① 全部 kinds Lookup 可命中（野对象闸不误伤注册形态）；
//   ② 全部 docTypes ReadAdmitted 在册（#309 读面形态准入口径）；
//   ③ docApplyEntry 声明的 docTypes（Goal/Desc/Rule/WorkflowDesign/ImplDoc/VerifyDoc/BugDoc）
//      与 DesignDoc（design-docs 读面形态）逐一在册——防形态漂移批量复发。
package setup

import (
	"os"
	"testing"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/scheme"
)

func loadDefaultScheme350(t *testing.T) *scheme.Scheme {
	t.Helper()
	raw, err := os.ReadFile("default_scheme.yaml")
	if err != nil {
		t.Fatalf("读取 default_scheme.yaml: %v", err)
	}
	sch, err := scheme.Load(raw)
	if err != nil {
		t.Fatalf("载入 default_scheme.yaml: %v", err)
	}
	return sch
}

func TestIssue350KindRegistryCoverage(t *testing.T) {
	sch := loadDefaultScheme350(t)
	for _, k := range sch.ListKinds() {
		if _, err := sch.Lookup(k.Name); err != nil {
			t.Errorf("注册 kind %q apply 预检 Lookup 失败: %v", k.Name, err)
		}
	}
	for _, d := range sch.ListDocTypes() {
		if !sch.ReadAdmitted(d.Name) {
			t.Errorf("注册 docType %q 读面形态不在册（ReadAdmitted=false）", d.Name)
		}
	}
}

// docApplyEntryDocTypes default_scheme.yaml runtime.docApplyEntry 声明形态（§五 workflow 段）。
var docApplyEntryDocTypes = []string{"Goal", "Desc", "Rule", "WorkflowDesign", "ImplDoc", "VerifyDoc", "BugDoc"}

func TestIssue350DocApplyEntryDocTypesRegistered(t *testing.T) {
	sch := loadDefaultScheme350(t)
	for _, w := range docApplyEntryDocTypes {
		if _, ok := sch.LookupDocType(w); !ok {
			t.Errorf("docApplyEntry docType %q 未在册（读认写不认同型缺口）", w)
		}
	}
}

func TestIssue350DesignDocWordFormRegistered(t *testing.T) {
	sch := loadDefaultScheme350(t)
	if !sch.ReadAdmitted("DesignDoc") {
		t.Fatal("DesignDoc 形态不在任何注册表（kind/docType）——读面（design-docs/docrepo/contextidx）认它而注册面不认，#350 形态漂移复发")
	}
}
