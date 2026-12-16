package repository

import (
	"context"
	"testing"
)

func TestPrivateMemoryRows(t *testing.T) {
	repo, _ := newSQLiteRepo(t)
	ctx := context.Background()
	for _, key := range []string{"memory/a", "memory/b", "memory/b"} {
		if err := repo.AppendSessionWriteback(ctx, SessionWriteback{Mode: "work-memory", Resource: key, Lessons: []string{"test, version"}}); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := repo.MemoryRows(ctx, "memory/a", 1)
	if err != nil || len(rows) != 1 || rows[0].Resource != "memory/a" || len(rows[0].Lessons) != 1 {
		t.Fatal(rows, err)
	}
	rows, err = repo.LastSessionWritebacks(ctx, 10)
	if err != nil || len(rows) > 0 {
		t.Fatal(rows, err)
	}
}
