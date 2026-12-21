package runtimestore

import "testing"

func TestCollectorRunExact(t *testing.T) {
	for _, name := range []string{"sqlite", "memory"} {
		s, err := Open(name, "")
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		a := s.(interface {
			CollectorRun(string, string, string) (int64, error)
		})
		for _, v := range []RunRow{{Run: 4, EventID: "evt-1234", Workflow: "owner", DedupKey: "x!", Title: "a!%_b"}, {Run: 5, EventID: "evt-1234", Workflow: "child", DedupKey: "sub", Title: "abbb"}} {
			if err := s.AppendRun(v); err != nil {
				t.Fatal(err)
			}
		}
		for _, q := range []struct {
			event, w, key string
			want          int64
		}{{"evt-123", "owner", "x", 0}, {"evt-1234", "different", "x", 4}, {"other", "owner", "x!", 4}, {"other", "other", "x!", 0}} {
			if id, err := a.CollectorRun(q.event, q.w, q.key); err != nil || id != q.want {
				t.Fatal(name, id, err)
			}
		}
		if rows, err := s.ListRunsQuery(RunQuery{Q: "!%_"}); err != nil || len(rows) != 1 || rows[0].Run != 4 {
			t.Fatal(name, "literal wildcard", err)
		}
	}
}
