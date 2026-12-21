package apiserver

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/metricsinfo"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/repository"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/runtimestore"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/scheme"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/workflow"
)

func TestConsoleMagpieReadError(t *testing.T) {
	for _, tc := range []struct{ status, code string }{
		{"401", "upstream_auth"}, {"403", "upstream_auth"}, {"500", "upstream_unavailable"},
	} {
		w := httptest.NewRecorder()
		magpieReadError(w, errors.New("HTTP "+tc.status+" private-endpoint private-key"))
		if w.Code != http.StatusBadGateway || !strings.Contains(w.Body.String(), tc.code) || strings.Contains(w.Body.String(), "private") {
			t.Errorf("status %s: %d %s", tc.status, w.Code, w.Body)
		}
	}
}

func TestConsoleOverviewEmpty(t *testing.T) {
	sch, _, src, _ := relatedFixture(t)
	handler := New(sch, src, nil, nil, nil, nil, nil, nil, nil, WithMetrics(metricsinfo.NewStore()))
	for _, tc := range []struct {
		query  string
		status int
	}{
		{"build-gate.last&agg=last&empty=ok", 200},
		{"push-receipt.last&agg=last&empty=ok", 200},
		{"delivery-verdict.last&agg=last&empty=ok", 200},
		{"build-gate.fail&agg=count&empty=ok", 200},
		{"build-gate.last&agg=last", 404},
		{"build-gate.last&agg=bad&empty=ok", 404},
		{"build-gate.last&agg=last&window=unknown&empty=ok", 404},
		{"unknown&agg=last&empty=ok", 404},
	} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", "/v1/metrics/query?metric="+tc.query, nil))
		if w.Code != tc.status || tc.status == 200 && (!strings.Contains(w.Body.String(), `"state":"empty"`) || !strings.Contains(w.Body.String(), `"value":null`)) {
			t.Errorf("%s: %d %s", tc.query, w.Code, w.Body)
		}
	}
}

type consoleQueryStore struct {
	RunRecordStore
	q runtimestore.RunQuery
}

func (s *consoleQueryStore) ListRunsQuery(q runtimestore.RunQuery) ([]runtimestore.RunRow, error) {
	s.q = q
	return []runtimestore.RunRow{
		{Run: 1, Workflow: "persisted", Involved: q.Involved},
		{Run: 2, Workflow: "partial", Involved: q.Involved + "2"},
		{Run: 3, Workflow: "stale", Involved: q.Involved},
	}, nil
}
func TestConsoleRelatedRunsExact(t *testing.T) {
	const key = "Task/global/task-1"
	store := &consoleQueryStore{}
	hot := &relRuns{st: workflow.RunState{Runs: []workflow.RunRecord{
		{Run: 3, Workflow: "other", Involved: "Task/global/other"},
		{Run: 4, Workflow: "hot", Involved: key},
	}}}
	got := relatedRunsFor(&deps{runs: hot, o: &options{runStore: store}}, key)
	if store.q.Q != "" || store.q.Involved != key || !store.q.Slim || got.Total != 2 || len(got.Items) != 2 || got.Items[0].Run != 4 || got.Items[1].Run != 1 {
		t.Fatalf("query %+v, rows %+v", store.q, got)
	}
}

func consoleMetricRows(n int) []runtimestore.RunRow {
	rows := make([]runtimestore.RunRow, n)
	for i := range rows {
		rows[i] = runtimestore.RunRow{Run: int64(i + 1), Workflow: "console", Status: "done",
			SpecJSON:    `{"workflowScope":"test","llmSnapshots":"[{},{}]"}`,
			HistoryJSON: `[{"at":"2026-12-21T00:00:00Z"},{"at":"2026-12-21T00:01:00Z"}]`}
	}
	return rows
}

func TestConsoleMetricDecodeOrderAndHistory(t *testing.T) {
	for _, n := range []int{0, 1, 64, 129, 209, 501} {
		rows := consoleMetricRows(n)
		got := decodeMetricRows(rows)
		if len(got) != n {
			t.Fatalf("size=%d", len(got))
		}
		for i, row := range rows {
			full := workflow.RunRecordFromRow(row)
			now := time.Unix(1800000000, 0)
			if got[i].Run != full.Run || metricRunScope(got[i]) != metricRunScope(full) ||
				!reflect.DeepEqual(got[i].History, full.History) ||
				!reflect.DeepEqual(workflow.BuildRunMetrics(got[i], now), workflow.BuildRunMetrics(full, now)) {
				t.Fatalf("different record at %d/%d", i, n)
			}
		}
	}
}

func BenchmarkConsoleMetricDecode(b *testing.B) {
	rows := consoleMetricRows(1000)
	for i := range rows {
		rows[i].SpecJSON = fmt.Sprintf("{\"workflowScope\":\"test\",\"llmSnapshots\":\"[{},{}]\",\"traceNodes\":%q}", "[{\"name\":\""+strings.Repeat("x", 4096)+"\"}]")
	}
	b.Run("serial", func(b *testing.B) {
		for b.Loop() {
			for _, r := range rows {
				workflow.RunRecordFromRow(r)
			}
		}
	})
	b.Run("projection", func(b *testing.B) {
		for b.Loop() {
			for _, r := range rows {
				workflow.MetricRunFromRow(r)
			}
		}
	})
	b.Run("bounded", func(b *testing.B) {
		for b.Loop() {
			decodeMetricRows(rows)
		}
	})
}

// A reference-only catalogue must never fetch a body per row or per kind.
type consoleTraceSource struct{ ObjectSource }

func (consoleTraceSource) ListMeta(_ context.Context, kind, scope string) ([]*repository.Object, error) {
	return []*repository.Object{{Kind: kind, Name: "trace-example", Scope: "global", ResourceVersion: 9}}, nil
}

func TestConsoleTraceReferenceList(t *testing.T) {
	sch, err := scheme.Load([]byte(`apiVersion: core/v1
kind: Scheme
metadata: {name: test, scope: builtin}
spec:
  version: core/v1
  kinds:
    - {kind: DesignDoc, storage: global/docs/<name>.yaml}
`))
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	serveObjectCatalog(w, httptest.NewRequest("GET", "/v1/object-refs?view=traces&category=design,runtime&fields=refs", nil), consoleTraceSource{}, sch)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"name":"trace-example"`) || !strings.Contains(w.Body.String(), `"resourceVersion":9`) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}
