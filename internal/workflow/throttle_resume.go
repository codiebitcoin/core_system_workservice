package workflow

import (
	"strings"
	"time"
)

const retryThrottledChild = "retry-throttled-child"

// Older versions paused a parent indefinitely if the rate limiter refused
// an inline child. Re-enter only the unaccepted dispatch, once per parent.
// Every other gate including manual escalation and approvals stays closed.
func (r *RunLog) retryThrottledChildLocked(v *RunRecord, now time.Time) *spawnReq {
	if v.Status != RunSuspended || v.SuspendWhy != SuspendEscalate || v.Phase != string(Paused) || len(v.SubRuns) != 0 || len(v.Interventions) != 0 || len(v.History) < 2 || v.Retry.PausedFrom == "" {
		return nil
	}
	last := v.History[len(v.History)-1]
	prev := v.History[len(v.History)-2]
	if last.On != "escalate-pause" || last.From != v.Retry.PausedFrom || prev.On != EdgeFanoutSpawn || prev.To != last.From || !strings.HasPrefix(last.Note, "fanout-deferred：嵌套子 run 受理未入库（reason="+productionLimitReason) {
		return nil
	}
	at, err := time.Parse(time.RFC3339Nano, last.At)
	if err != nil || now.Sub(at) < r.governance().RunRateWindow {
		return nil
	}
	for _, h := range v.History {
		if h.On == retryThrottledChild {
			return nil
		}
	}
	node, ok := nodeOfPhase(v.Nodes, last.From)
	if !ok || node.Fanout != nil || !r.subRunNode(node) {
		return nil
	}
	for i := range r.ring {
		if r.ring[i].ParentRun == v.Run {
			return nil
		}
	}
	old := *v
	v.Phase, v.SuspendWhy = last.From, SuspendFanout
	v.Retry.PausedFrom, v.Retry.EscalatePending = "", ""
	histAppend(v, old.Phase, v.Phase, retryThrottledChild)
	histAppend(v, v.Phase, v.Phase, EdgeFanoutSpawn)
	if r.opts.Store != nil && r.opts.Store.AppendRun(runToRow(*v)) != nil {
		*v = old
		return nil
	}
	return &spawnReq{run: *v, node: node, kind: spawnKindNested}
}
