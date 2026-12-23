package opslog

import (
	"testing"
	"time"
)

func TestDraftBaseSurvivesReopen(t *testing.T) {
	path := t.TempDir() + "/ops.db"
	s, err := OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	row := DraftRow{Kind: "DesignDoc", Scope: "docs", Name: "one.md", FieldManager: "console:editor", Content: []byte("# working"), BaseSHA: "v1", CreatedAt: time.Now(), UpdatedAt: time.Now()}
	if e := s.UpsertDraft(row); e != nil {
		t.Fatal(e)
	}
	s.Close()
	s, err = OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	docs, err := s.ListDrafts()
	if err != nil || len(docs) != 1 || docs[0].BaseSHA != "v1" || string(docs[0].Content) != "# working" {
		t.Fatal(docs, err)
	}
}
