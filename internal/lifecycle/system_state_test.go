package lifecycle

import (
	"slices"
	"testing"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/scheme"
)

func TestSystemLifecycleMatrix(t *testing.T) {
	want := map[string][]string{
		"design":    {"syncing", "disable", "predelete"},
		"insync":    {"syncing", "disable"},
		"syncing":   {"disable"},
		"outofsync": {"syncing", "design", "disable"},
		"disable":   {"design", "syncing", "predelete"},
		"predelete": {"disable", "delete"},
		"delete":    {},
	}
	rules := scheme.LifecycleRuleset()
	if len(rules.States) != len(want) || rules.Initial != "design" || rules.Approval.Mode != "auto" || rules.Approval.AuthLevel != 1 {
		t.Fatal(rules)
	}
	for from, list := range want {
		for to := range want {
			if scheme.SystemTransition(from, to) != slices.Contains(list, to) {
				t.Fatalf("%s → %s", from, to)
			}
		}
	}
	if scheme.SystemTransition("x", "syncing") || scheme.SystemTransition("insync", "running") {
		t.Fatal("unknown state accepted")
	}
	q, ok, err := Command("/state system app --state=syncing --plan")
	if !ok || err != nil || q.State != "syncing" || q.System != "app" {
		t.Fatal(q, err)
	}
}
func TestSystemInputPolicy(t *testing.T) {
	ctx, r, read := fixture(t)
	put(t, ctx, r, Body("ServiceDesc", "app", "app", Map{"initialState": "design", "schemeRef": "default", "workflowScope": "app-wf"}, nil, 0), Body("SystemScheme", "app", "default", Map{"approval": Map{"mode": "human", "authLevel": 3}}, nil, 0), Body("ChangeScheme", "app", "docs", Map{"triggers": []string{"SystemChannel"}, "inputKinds": []string{"DesignDoc"}, "mode": "document"}, nil, 0))
	g := read()
	sys, _ := g.System("app")
	p := g.RevisionPlan(sys, "DesignDoc/x/systems/app/docs/a.md", "1", "")
	if sys.State != "design" || p.Loop.Mode != "human" || p.Loop.Level != 3 || len(p.Stages) != 1 || p.Stages[0].Kind != "document" || len(p.Blockers) != 0 {
		t.Fatal(p)
	}
	if other := g.RevisionPlan(sys, "Workflow/app/b", "1", ""); len(other.Stages) != 4 || len(other.Blockers) == 0 {
		t.Fatal(other)
	}
	sch, _ := scheme.Load([]byte(root))
	sch.EnableLifecycle()
	for _, r0 := range []string{"Workflow/app-wf/business", "ServiceDesc/app/app", "DesignDoc/shared/systems/app/docs/plan.md", "app"} {
		if Admission(ctx, r, sch, "", r0, "ManualRun") == "" {
			t.Fatal(r0)
		}
	}
	if Admission(ctx, r, sch, "", "Workflow/global/independent", "TimerTick") != "" {
		t.Fatal("unrelated work blocked")
	}
	if Admission(ctx, r, sch, "", "DesignDoc/other/readme.md", "SystemChannel") == "" {
		t.Fatal("direct channel bypass")
	}
	p.MarkFailed("binding")
	receipt := p.Record("app", 0)
	stored, err := ReadPlan(receipt)
	if err != nil || stored.Loop.State != "outofsync" || stored.Loop.Level != 3 {
		t.Fatal(stored, err)
	}
}
