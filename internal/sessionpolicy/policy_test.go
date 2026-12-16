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
		if ref == "WorkScheme/global/default" && e.Plan.Type != "agentwork" {
			t.Fatalf("WorkScheme default type=%q want agentwork", e.Plan.Type)
		}
		if e.Memory.Type != "memory" {
			t.Fatalf("MemoryScheme default type=%q want memory", e.Memory.Type)
		}
		for _, bad := range []string{"MemoryScheme/global/second", "RuleScheme/other/private", "Agent/global/other", ref} {
			if _, err := Resolve(ctx, nil, "cored", ref, []string{bad}); err == nil {
				t.Fatal("accepted", bad)
			}
		}
	}
	// Legacy WorkScheme type=agent and omitted type on RuleScheme/MemoryScheme stay accepted.
	legacyWork := DefaultSpec("WorkScheme")
	legacyWork["type"] = "agent"
	rawWork, _ := yaml.Marshal(map[string]any{"kind": "WorkScheme", "metadata": map[string]string{"scope": "global", "name": "legacy"}, "spec": legacyWork})
	if err := Validator(nil, "WorkScheme")(rawWork); err != nil {
		t.Fatal("legacy WorkScheme type=agent rejected:", err)
	}
	legacyRule := DefaultSpec("RuleScheme")
	delete(legacyRule, "type")
	rawRule, _ := yaml.Marshal(map[string]any{"kind": "RuleScheme", "metadata": map[string]string{"scope": "global", "name": "legacy"}, "spec": legacyRule})
	if err := Validator(nil, "RuleScheme")(rawRule); err != nil {
		t.Fatal("legacy RuleScheme without type rejected:", err)
	}
	badRule := DefaultSpec("RuleScheme")
	badRule["type"] = "wrong"
	rawBadRule, _ := yaml.Marshal(map[string]any{"kind": "RuleScheme", "metadata": map[string]string{"scope": "global", "name": "bad"}, "spec": badRule})
	if err := Validator(nil, "RuleScheme")(rawBadRule); err == nil {
		t.Fatal("invalid RuleScheme type accepted")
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

func TestNamedMemoryImportAfterRestart(t *testing.T) {
	ctx := context.Background()
	sch := &scheme.Scheme{}
	Register(sch)
	path := t.TempDir() + "/docs.db"
	open := func() *repository.SQLiteRepo {
		db, err := repository.OpenSQLite(path, sch, nil, "")
		if err != nil {
			t.Fatal(err)
		}
		return db
	}
	db := open()
	write := func(kind, name string, spec map[string]any, version int64) error {
		raw, err := yaml.Marshal(map[string]any{"apiVersion": "core/v1", "kind": kind, "metadata": map[string]any{"scope": "global", "name": name}, "spec": spec})
		if err != nil {
			t.Fatal(err)
		}
		if err = Validator(db, kind)(raw); err != nil {
			return err
		}
		_, _, err = db.Write(ctx, &repository.Object{Kind: kind, Scope: "global", Name: name, ResourceVersion: version, Content: raw}, "scheme-test", "")
		return err
	}
	m := DefaultSpec("MemoryScheme")
	m["historyTurns"] = 3
	if err := write("MemoryScheme", "short", m, 0); err != nil {
		t.Fatal(err)
	}
	const mem = "MemoryScheme/global/short"
	for _, k := range []string{"ChatScheme", "WorkScheme"} {
		spec := DefaultSpec(k)
		spec["imports"] = []string{mem, "RuleScheme/global/default"}
		if err := write(k, "review", spec, 0); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db = open()
	defer db.Close()
	for _, ref := range []string{"ChatScheme/global/review", "WorkScheme/global/review"} {
		e, err := Resolve(ctx, db, "global", ref, []string{mem})
		if err != nil || e.MemoryRef != mem || e.Memory.HistoryTurns != 3 || e.Versions[mem] != 1 || len(e.Rules.RefRules) != 1 {
			t.Fatal(e, err)
		}
	}
	m["enabled"] = false
	if err := write("MemoryScheme", "short", m, 1); err != nil {
		t.Fatal(err)
	}
	m["historyTurns"] = 2
	if err := write("MemoryScheme", "short", m, 1); err == nil {
		t.Fatal("stale memory update accepted")
	}
	e, err := Imports(ctx, db, "global", []string{mem})
	if err != nil || e.Memory.Enabled || e.Memory.HistoryTurns != 3 || e.Versions[mem] != 2 {
		t.Fatal(e, err)
	}
}
