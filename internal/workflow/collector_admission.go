package workflow

import (
	"encoding/json"
	"time"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/runtimestore"
)

// ReconcileCollector checks that a published connector event actually got a
// run. The caller must establish that the incident is still being observed.
// Never replay the bus event or its side channels. Admission, workflow state
// and cooldown checks still apply, including after a daemon restart.
func (h *TriggerHub) ReconcileCollector(event, ticket, involved, route string, now time.Time) StartOutcome {
	if h == nil || event == "" || ticket == "" || involved == "" || route == "" {
		return StartOutcome{Reason: "invalid-collector-event"}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	runs, ok := h.runs.(*RunLog)
	if !ok || runs == nil || runs.opts.Store == nil || h.opts.Store == nil || !h.wired[ExecWorkflow] {
		return StartOutcome{Reason: "admission-store-unavailable"}
	}
	var rec TriggerRecord
	for i := len(h.ring) - 1; i >= 0; i-- {
		row := h.ring[i]
		if row.EventID != event {
			continue
		}
		if rec.Seq > 0 {
			return StartOutcome{Reason: "ambiguous-trigger"}
		}
		rec = row
	}
	if rec.Seq == 0 {
		if archive, ok := h.opts.Store.(interface {
			CollectorTrigger(string) (runtimestore.TriggerRow, bool, error)
		}); ok {
			row, found, err := archive.CollectorTrigger(event)
			if err != nil || !found {
				return StartOutcome{Reason: "collector-trigger-unavailable"}
			}
			rec = triggerFromRow(row)
		}
	}
	var body struct{ Kind, Ticket string }
	if rec.Seq <= 0 || rec.Source != "connector" || rec.Involved != involved || rec.Route != route || rec.Exec.Executor != ExecWorkflow ||
		rec.DedupKey == "" || rec.ParentRun != 0 || rec.TargetRun != 0 || rec.ReplayOf != 0 || rec.ReceivedAt.IsZero() ||
		json.Unmarshal([]byte(rec.Note), &body) != nil || body.Kind != "Collector" || body.Ticket != ticket {
		return StartOutcome{Reason: "collector-trigger-mismatch"}
	}
	d := h.resolveDecisionLocked(rec.Type, rec.Involved)
	if !d.Matched || d.Route != rec.Route || d.Exec.Executor != ExecWorkflow || d.Exec.Target != rec.Exec.Target || !d.Exec.Wired {
		return StartOutcome{Reason: "collector-route-changed"}
	}
	// The original trigger and all reconciliation attempts serialize on h.mu.
	// Check both the hot ring and the archive, including terminal runs.
	runs.mu.Lock()
	for i := range runs.ring {
		v := &runs.ring[i]
		if v.ParentRun == 0 && (v.EventID == event || v.DedupKey == rec.DedupKey && v.Workflow == rec.Exec.Target) {
			id := v.Run
			runs.mu.Unlock()
			return StartOutcome{RunID: id, Reason: StartReasonDedup}
		}
	}
	runs.mu.Unlock()
	if now.Sub(rec.ReceivedAt) < runs.governance().RunRateWindow {
		return StartOutcome{Reason: StartReasonCooldown}
	}
	rows, err := runs.opts.Store.ListRunsQuery(runtimestore.RunQuery{Q: event, Slim: true, Limit: 1})
	if err != nil {
		return StartOutcome{Reason: "admission-store-unavailable"}
	}
	if len(rows) > 0 {
		if rows[0].EventID != event {
			return StartOutcome{Reason: "ambiguous-run"}
		}
		return StartOutcome{RunID: rows[0].Run, Reason: StartReasonDedup}
	}
	// A prior publication with a different ID can still own this dedup key.
	prior, err := runs.opts.Store.ListRunsQuery(runtimestore.RunQuery{Workflow: rec.Exec.Target, Q: rec.DedupKey, Slim: true, Limit: 1})
	if err != nil {
		return StartOutcome{Reason: "admission-store-unavailable"}
	}
	if len(prior) > 0 {
		if prior[0].DedupKey != rec.DedupKey {
			return StartOutcome{Reason: "ambiguous-run"}
		}
		return StartOutcome{RunID: prior[0].Run, Reason: StartReasonDedup}
	}
	rec.ReceivedAt = now.UTC()
	out := runs.StartRunOutcome(rec, d.Exec)
	if out.Accepted && h.advance != nil && beatSources[rec.Source] {
		h.advance.Advance()
	}
	return out
}
