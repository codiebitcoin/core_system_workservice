package sessionpolicy

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/repository"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/scheme"
	"gopkg.in/yaml.v3"
)

type historySource struct{ rows []repository.SessionWriteback }

func (s historySource) Get(context.Context, string, string, string) (*repository.Object, error) {
	return nil, repository.ErrNotFound
}
func (s historySource) MemoryRows(context.Context, string, int) ([]repository.SessionWriteback, error) {
	return s.rows, nil
}
func TestDefaultSchemes(t *testing.T) {
	ctx := context.Background()
	sch := &scheme.Scheme{}
	Register(sch)
	for _, kind := range []string{"ChatScheme", "RuleScheme", "WorkScheme", "MemoryScheme"} {
		raw, _ := yaml.Marshal(map[string]any{"kind": kind, "metadata": map[string]string{"scope": "global", "name": "default"}, "spec": DefaultSpec(kind)})
		if err := Validator(nil, kind)(raw); err != nil {
			t.Fatal(kind, err)
		}
		k, err := sch.Lookup(kind)
		if err != nil {
			t.Fatal(err)
		}
		var d struct{ Spec yaml.Node }
		if err = yaml.Unmarshal(raw, &d); err != nil {
			t.Fatal(err)
		}
		if err = scheme.ValidateSpec(k, &d.Spec); err != nil {
			t.Fatal(kind, err)
		}
	}
	for _, ref := range []string{DefaultChat, "WorkScheme/global/default"} {
		e, err := Resolve(ctx, nil, "cored", ref, []string{DefaultMemory, "RuleScheme/global/default"})
		if err != nil || !e.Memory.Enabled || e.MemoryRef != DefaultMemory || len(e.Rules.RefRules) != 1 || len(e.Plan.Stages) != 3 {
			t.Fatalf("%s %+v %v", ref, e, err)
		}
		for _, bad := range []string{"MemoryScheme/global/second", "RuleScheme/other/private", "Agent/global/other", ref} {
			if _, err := Resolve(ctx, nil, "cored", ref, []string{bad}); err == nil {
				t.Fatal("accepted", bad)
			}
		}
	}
}
func TestMemoryPartitionBudgetAndExpiry(t *testing.T) {
	ctx := context.Background()
	e, _ := Resolve(ctx, nil, "cored", "WorkScheme/global/default", nil)
	key := e.Partition("cored", e.Ref, "Repository/cored/review")
	if key == "" || key == e.Partition("other", e.Ref, "Repository/cored/review") || key == e.Partition("cored", e.Ref, "Repository/cored/other") || e.Partition("cored", e.Ref, "") != "" {
		t.Fatal("unsafe partition")
	}
	now := time.Now().UTC()
	src := historySource{[]repository.SessionWriteback{
		{Resource: "other", At: now.Format(time.RFC3339Nano), Lessons: []string{"other"}},
		{Resource: key, At: now.Add(-8 * 24 * time.Hour).Format(time.RFC3339Nano), Lessons: []string{"expired"}},
		{Resource: key, At: now.Format(time.RFC3339Nano), Lessons: []string{"核对版本", "核对版本"}}}}
	text, u := e.Recall(ctx, src, nil, key, "", "", nil, now)
	if strings.TrimSpace(text) != "核对版本" || u.Lessons != 1 {
		t.Fatal(text, u)
	}
	e.Memory.MaxChars = 2
	text, u = e.Recall(ctx, src, nil, key, "", "", nil, now)
	if text != "核对" || u.Chars != 2 {
		t.Fatal(text, u)
	}
	e.Memory.Enabled = false
	if text, u = e.Recall(ctx, src, nil, key, "", "must not leak", nil, now); text != "" || u.Chars != 0 {
		t.Fatal(text, u)
	}
}
