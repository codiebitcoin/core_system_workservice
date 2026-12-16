package objectmanager

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/repository"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/scheme"
)

const fixture = `apiVersion: core/v1
kind: Scheme
metadata: {name: default, scope: builtin}
spec:
  version: core/v1
  kinds:
    - {kind: Example, storage: 'global/examples/<name>.yaml', spec: {value: string}}
    - {kind: Config, storage: 'global/configs/<name>.yaml', spec: {value: string}}
`

func loadScheme(t *testing.T, source string) *scheme.Scheme {
	t.Helper()
	sch, err := scheme.Load([]byte(source))
	if err != nil {
		t.Fatal(err)
	}
	return sch
}

func TestGitManagerUsesCommittedDeclarations(t *testing.T) {
	ctx := context.Background()
	sch := loadScheme(t, fixture)
	root := t.TempDir()
	manager := New(sch, map[string]Build{
		"Example": func(o *repository.Object, _ func(Key) *repository.Object) (any, error) {
			return string(o.Content), nil
		},
	})
	repo, err := repository.NewGit(root, sch, &repository.Options{OnCommit: manager.Invalidate})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	const body = "apiVersion: core/v1\nkind: Example\nmetadata: {name: example, scope: global}\nspec: {value: committed}\n"
	obj := &repository.Object{Kind: "Example", Scope: "global", Name: "example", Content: []byte(body)}
	if _, _, err := repo.Write(ctx, obj, "test", ""); err != nil {
		t.Fatal(err)
	}
	stop := manager.Start(ctx, repo, time.Hour, func(err error) { t.Error(err) })
	t.Cleanup(stop)
	dirty := strings.Replace(body, "value: committed", "value: working", 1)
	if err := os.WriteFile(filepath.Join(root, "global/examples/example.yaml"), []byte(dirty), 0600); err != nil {
		t.Fatal(err)
	}
	if err := manager.reconcile(ctx, true); err != nil {
		t.Fatal(err)
	}
	value, err := manager.Get(ctx, Key{"Example", "global", "example"})
	if err != nil || !strings.Contains(value.(string), "value: committed") {
		t.Fatalf("dirty file became active: %v, %v", value, err)
	}
}

func TestCommittedObjectsAndSchemeChanges(t *testing.T) {
	ctx := context.Background()
	sch := loadScheme(t, fixture)
	var builds atomic.Int64
	manager := New(sch, map[string]Build{
		"Config": nil,
		"Example": func(o *repository.Object, resolve func(Key) *repository.Object) (any, error) {
			builds.Add(1)
			resolve(Key{"Config", "global", "settings"})
			return string(o.Content), nil
		},
	})
	path := filepath.Join(t.TempDir(), "docs.db")
	repo, err := repository.OpenSQLite(path, sch, &repository.Options{OnCommit: manager.Invalidate}, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	other, err := repository.OpenSQLite(path, sch, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = other.Close() })

	key := Key{"Example", "global", "example"}
	write := func(r repository.Repository, rev int64, value string) int64 {
		t.Helper()
		o := &repository.Object{
			Kind: key.Kind, Scope: key.Scope, Name: key.Name, ResourceVersion: rev,
			Content: []byte("apiVersion: core/v1\nkind: Example\nmetadata: {name: example, scope: global}\nspec: {value: " + value + "}\n"),
		}
		rv, _, err := r.Write(ctx, o, "test", "")
		if err != nil {
			t.Fatal(err)
		}
		return rv
	}
	check := func(value string, expectedBuilds int64) {
		t.Helper()
		got, err := manager.Get(ctx, key)
		if err != nil || !strings.Contains(got.(string), value) {
			t.Fatalf("Get() = %v, %v, want %s", got, err, value)
		}
		if n := builds.Load(); n != expectedBuilds {
			t.Fatalf("built %d instances, want %d", n, expectedBuilds)
		}
	}
	rv := write(repo, 0, "first")
	stop := manager.Start(ctx, repo, time.Hour, func(err error) { t.Error(err) })
	t.Cleanup(stop)
	check("first", 1)

	rv = write(repo, rv, "second")
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Go(func() {
			if value, err := manager.Get(ctx, key); err != nil || !strings.Contains(value.(string), "second") {
				t.Errorf("concurrent Get() = %v, %v", value, err)
			}
		})
	}
	wg.Wait()
	check("second", 2)

	sch.Replace(loadScheme(t, strings.Replace(fixture, "version: core/v1", "version: core/v2", 1)))
	check("second", 2)
	sch.Replace(loadScheme(t, strings.Replace(fixture, "value: string", "value: '?string'", 1)))
	check("second", 3)

	rv = write(other, rv, "external")
	if err := manager.reconcile(ctx, true); err != nil {
		t.Fatal(err)
	}
	check("external", 4)
	if _, err := repo.Delete(key.Kind, key.Scope, key.Name, rv, "test", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.Get(ctx, key); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("Get() after delete = %v", err)
	}
	write(repo, 0, "recreated")
	check("recreated", 5)
	if _, _, err := repo.Write(ctx, &repository.Object{
		Kind: "Config", Scope: "global", Name: "settings",
		Content: []byte("apiVersion: core/v1\nkind: Config\nmetadata: {name: settings, scope: global}\nspec: {value: changed}\n"),
	}, "test", ""); err != nil {
		t.Fatal(err)
	}
	check("recreated", 6)
}
