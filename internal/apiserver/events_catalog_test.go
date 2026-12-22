package apiserver

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/opslog"
)

func TestEventCatalogueHasFifteenFilteredArchiveRowsPerPage(t *testing.T) {
	db, err := opslog.OpenSQLite("")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	server := evArchiveServer(t, db)
	base := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)

	add := func(row opslog.EventLog) {
		t.Helper()
		if err := db.AppendEvent(row); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 92; i++ {
		// Search matches beyond one SQL batch, with a scope derived from a legacy involved ref.
		note := "skip"
		if i < 31 {
			note = "故障记录"
		}
		add(opslog.EventLog{Ts: base, EventID: fmt.Sprintf("page-%02d", i), Type: "SystemChannel", Source: "human",
			Involved: "Rule/global/catalog-fixture", Severity: "error", Note: note})
	}
	add(opslog.EventLog{Ts: base.Add(time.Nanosecond), EventID: "page-fraction", Type: "SystemChannel", Source: "human",
		Involved: "Rule/global/catalog-fixture", Severity: "error", Note: "故障记录"})
	add(opslog.EventLog{Ts: base.Add(time.Second), EventID: "other-source", Type: "SystemChannel", Source: "system",
		Involved: "Rule/global/catalog-fixture", Severity: "error", Note: "故障记录"})

	filters := url.Values{"view": {"catalog"}, "type": {"SystemChannel"}, "source": {"human"}, "scope": {"global"},
		"object": {"CATALOG-FIXTURE"}, "q": {"故障"}, "level": {"error"}}
	read := func() map[string]any {
		t.Helper()
		code, page := evGet(t, server.URL+"/v1/events?"+filters.Encode())
		if code != http.StatusOK {
			t.Fatalf("event catalogue read: HTTP %d", code)
		}
		return page
	}
	readIDs := func(page map[string]any, size int) []string {
		t.Helper()
		rows, ok := page["events"].([]any)
		if !ok || len(rows) != size || page["count"] != float64(size) {
			t.Fatalf("page count: rows %d envelope %v, want %d", len(rows), page["count"], size)
		}
		out := make([]string, 0, size)
		for _, row := range rows {
			out = append(out, row.(map[string]any)["eventId"].(string))
		}
		return out
	}

	first := read()
	got := readIDs(first, 15)
	if got[0] != "page-fraction" || got[1] != "page-30" || first["hasMore"] != true {
		t.Fatalf("unexpected first page or continuation")
	}
	filters.Set("cursor", first["nextCursor"].(string))
	second := read()
	got = append(got, readIDs(second, 15)...)
	filters.Set("cursor", second["nextCursor"].(string))
	third := read()
	got = append(got, readIDs(third, 2)...)
	if third["hasMore"] != false || third["nextCursor"] != "" || got[len(got)-1] != "page-00" {
		t.Fatalf("unexpected final page")
	}
	seen := make(map[string]bool, len(got))
	for _, id := range got {
		if seen[id] {
			t.Fatalf("duplicate archive row on continuation")
		}
		seen[id] = true
	}
	filters.Set("sort", "time-asc")
	if code, _ := evGet(t, server.URL+"/v1/events?"+filters.Encode()); code != http.StatusBadRequest {
		t.Fatalf("filter changed while cursor was retained: HTTP %d", code)
	}
	filters.Del("cursor")
	for _, size := range []int{15, 15, 2} {
		page := read()
		ids := readIDs(page, size)
		if !slices.Equal(ids, reverseTail(got, size)) {
			t.Fatalf("archive ascending order differs from reversed descending order")
		}
		got = got[:len(got)-size]
		filters.Set("cursor", page["nextCursor"].(string))
	}
}

func reverseTail(input []string, n int) []string {
	out := slices.Clone(input[len(input)-n:])
	slices.Reverse(out)
	return out
}
