package contextidx

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/repository"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/scheme"
)

func TestCommittedTagLifecycle(t *testing.T) {
	ctx := context.Background()
	sch, err := scheme.Load([]byte("apiVersion: core/v1\nkind: Scheme\nmetadata: {name: default, scope: builtin}\nspec:\n  version: core/v1\n  kinds:\n    - {kind: Scheme, builtin: true, storage: core/scheme.yaml}\n    - {kind: Workflow, builtin: true, storage: 'global/workflows/<name>.yaml'}\n"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "docs.db")
	var ix *Index
	opts := &repository.Options{OnObjectCommit: func(obj repository.Object) { ix.UpdateObject(&obj) }}
	repo, err := repository.OpenSQLite(path, sch, opts, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	kinds := func() []string { return []string{"Workflow"} }
	ix = New(repo, kinds)
	doc := &repository.Object{Kind: "Workflow", Scope: "global", Name: "tag-proof"}
	content := func(tag string) []byte {
		s := "apiVersion: core/v1\nkind: Workflow\nmetadata:\n  name: tag-proof\n  scope: global\n"
		if tag != "" {
			s += "  tags: [" + tag + "]\n"
		}
		return []byte(s)
	}
	write := func(tag string) {
		t.Helper()
		doc.Content = content(tag)
		rv, _, err := repo.Write(ctx, doc, "test:tag-lifecycle", "")
		if err != nil {
			t.Fatal(err)
		}
		doc.ResourceVersion = rv
	}
	check := func(index *Index, tag string) {
		t.Helper()
		rows := index.Project("", "")
		if len(rows) != 1 || rows[0].RV != doc.ResourceVersion || !slices.Equal(rows[0].Tags, []string{tag}) {
			t.Fatalf("tag index = %+v, expected rev %d with %s", rows, doc.ResourceVersion, tag)
		}
	}
	write("")
	check(ix, "kind:Workflow")
	write("domain:billing")
	check(ix, "domain:billing")
	ix.Shards().Get("domain", "billing")
	ix.Shards().Get("domain", "delivery")
	write("domain:delivery")
	check(ix, "domain:delivery")
	for _, tag := range []string{"billing", "delivery"} {
		if shard, ok := ix.Shards().Peek("domain", tag); !ok || !shard.Stale {
			t.Fatalf("tag shard %q was not invalidated", tag)
		}
	}
	if err := repo.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := repository.OpenSQLite(path, sch, opts, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reopened.Close() })
	ix = New(reopened, kinds)
	if err := ix.Build(ctx); err != nil {
		t.Fatal(err)
	}
	check(ix, "domain:delivery")
	if _, err := reopened.Delete(doc.Kind, doc.Scope, doc.Name, doc.ResourceVersion, "test:tag-lifecycle", ""); err != nil {
		t.Fatal(err)
	}
	if rows := ix.Project("", ""); len(rows) != 0 {
		t.Fatalf("deleted object remains in tag index: %+v", rows)
	}
}

func TestIndexReadsMarkdownAndLegacyTags(t *testing.T) {
	content := []byte("---\nmetadata:\n  tags:\n    domain: [billing, finance]\nspec:\n  metadata:\n    tags: [surface:console]\n---\n# Finance\n")
	want := []string{"domain:billing", "domain:finance", "surface:console"}
	if got := ObjectTagKeys("Doc", content); !slices.Equal(got, want) {
		t.Fatalf("catalog tags = %v, want %v", got, want)
	}
	d := ParseDoc(&repository.Object{Kind: "Doc", Scope: "global", Name: "finance", Content: content})
	if d == nil || !slices.Equal(tagKeys(d.Tags), want) {
		t.Fatalf("index document = %+v", d)
	}
}

type designTagFixture struct {
	*designFakeSource
	tags []Tag
}

func (s *designTagFixture) ReadTags(_, _ string) []Tag { return s.tags }

func TestDesignTagSidecarLifecycle(t *testing.T) {
	const repo, name = "core_design", "concepts/context.md"
	src := &designTagFixture{designFakeSource: designFixtureSource(), tags: []Tag{{Tag: "search", TagType: "domain"}}}
	idx := New(nil, nil)
	if err := idx.BuildDesignDocs(src); err != nil {
		t.Fatal(err)
	}
	check := func(required, absent string) {
		t.Helper()
		doc, found := idx.Get("Doc", DesignDocScope(repo), name)
		if !found {
			t.Fatal("design doc missing from index")
		}
		tags := tagKeys(doc.Tags)
		if !slices.Contains(tags, required) || slices.Contains(tags, absent) {
			t.Fatalf("design tags = %v, want %s and no %s", tags, required, absent)
		}
	}
	check("domain:search", "domain:context")
	src.tags = []Tag{{Tag: "context", TagType: "domain"}}
	idx.refreshDesignDoc(src, repo, name)
	check("domain:context", "domain:search")
}
