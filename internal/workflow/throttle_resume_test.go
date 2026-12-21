package workflow

import (
	"testing"
	"time"
)

func TestRetryOnlyUnacceptedChild(t *testing.T) {
	r := &RunLog{}
	now := time.Now()
	v := RunRecord{Run: 4, Phase: string(Paused), Status: RunSuspended, SuspendWhy: SuspendEscalate, Nodes: []NodeView{{Phase: "Deliver", Unit: "workflow", Workflow: "child"}}}
	v.Retry.PausedFrom = "Deliver"
	pause := HistoryRow{From: "Deliver", To: v.Phase, On: "escalate-pause", At: now.Add(-time.Hour).Format(time.RFC3339Nano)}
	v.History = []HistoryRow{{On: EdgeFanoutSpawn, To: "Deliver"}, pause}
	if r.retryThrottledChildLocked(&v, now) != nil {
		t.Fatal("human pause replayed")
	}
	pause.Note = "fanout-deferred：嵌套子 run 受理未入库（reason=" + productionLimitReason + "1m"
	v.History[1] = pause
	r.ring = []RunRecord{{ParentRun: v.Run}}
	if r.retryThrottledChildLocked(&v, now) != nil {
		t.Fatal("detached child replayed")
	}
	r.ring = nil
	if sp := r.retryThrottledChildLocked(&v, now); sp == nil || sp.kind != spawnKindNested || v.SuspendWhy != SuspendFanout {
		t.Fatal("refused dispatch lost")
	}
	v.Phase, v.SuspendWhy, v.Retry.PausedFrom = string(Paused), SuspendEscalate, "Deliver"
	v.History = append(v.History, pause)
	if r.retryThrottledChildLocked(&v, now) != nil {
		t.Fatal("infinite retries")
	}
}
