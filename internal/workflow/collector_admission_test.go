package workflow

import (
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/runtimestore"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/scheme"
	"sync"
	"testing"
	"time"
)

func TestCollectorAdmission(t *testing.T) {
	st, err := runtimestore.Open("sqlite", "")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Now().UTC()
	rec := TriggerRecord{EventID: "evt-example", Seq: 1, Involved: "svc", Type: "Signal", Source: "connector", Route: "workflows/example", DedupKey: "core-example", Note: `{"kind":"Collector","ticket":"incident"}`, ReceivedAt: now.Add(-time.Hour)}
	rec.Exec = execFor(rec.Route)
	if err = st.AppendTrigger(triggerToRow(rec)); err != nil {
		t.Fatal(err)
	}
	load := func() *TriggerHub {
		h := NewTriggerHub(&TriggerOptions{Store: st})
		h.WireExecutor(ExecWorkflow)
		h.rules = []scheme.DispatchRule{{On: rec.Type, For: "any", Dispatch: rec.Route}}
		h.BindRuns(NewRunLog(&RunOptions{Store: st}))
		return h
	}
	h := load()
	retry := func() StartOutcome {
		return h.ReconcileCollector(rec.EventID, "incident", rec.Involved, rec.Route, now)
	}
	if h.ReconcileCollector(rec.EventID, "other", rec.Involved, rec.Route, now).Accepted || h.ReconcileCollector(rec.EventID, "incident", "other", rec.Route, now).Accepted || h.ReconcileCollector(rec.EventID, "incident", rec.Involved, rec.Route, rec.ReceivedAt).Accepted {
		t.Fatal("binding or cooldown bypass")
	}
	h.rules[0].Dispatch = "workflows/other"
	if retry().Accepted {
		t.Fatal("changed route")
	}
	h.rules[0].Dispatch = rec.Route
	h.ring = nil
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if o := retry(); o.RunID != 1 {
				t.Errorf("unexpected receipt: %+v", o)
			}
		}()
	}
	wg.Wait()
	h = load()
	if o := retry(); o.Accepted || o.RunID != 1 {
		t.Fatalf("replayed on restart: %+v", o)
	}
	runs := h.runs.(*RunLog)
	runs.mu.Lock()
	runs.ring = nil
	h.ring = nil
	runs.mu.Unlock()
	if o := retry(); o.Accepted || o.RunID != 1 {
		t.Fatalf("replayed evicted run: %+v", o)
	}
	rows, err := st.ListRuns(10, 0)
	if err != nil || len(rows) != 1 || rows[0].EventID != rec.EventID || rows[0].TriggerSeq != rec.Seq {
		t.Fatal("lost original trigger")
	}
}
