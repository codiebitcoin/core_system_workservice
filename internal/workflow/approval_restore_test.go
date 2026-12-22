package workflow

import (
	"testing"
	"time"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/runtimestore"
)

func TestApprovalNeededRestoreDelivery(t *testing.T) {
	for _, c := range []struct {
		name     string
		statuses []string
		at       time.Duration
		want     int
	}{
		{"sent", []string{DeliverSent}, time.Second, 0},
		{"prior gate", []string{DeliverSent}, -time.Minute, 1},
		{"not confirmed", []string{DeliverAccepted}, time.Second, 1},
		{"failed", []string{DeliverFailed}, time.Second, 1},
		{"partial", []string{DeliverSent, DeliverFailed}, time.Second, 1},
		{"no receipt", nil, 0, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			store := &runtimestore.MemoryStore{}
			at := time.Now().UTC().Add(-time.Minute)
			run := RunRecord{Run: 7, Workflow: "review", Status: RunSuspended, Phase: string(AwaitingApproval), StartedAt: at.Add(-time.Hour), History: []HistoryRow{
				{To: string(AwaitingApproval), At: at.Add(-time.Hour).Format(time.RFC3339Nano)},
				{To: string(AwaitingApproval), At: at.Format(time.RFC3339Nano)},
			}}
			if err := store.AppendRun(runToRow(run)); err != nil {
				t.Fatal(err)
			}
			for i, status := range c.statuses {
				if err := store.AppendDelivery(runtimestore.DeliveryRow{Delivery: int64(i + 1), TriggerSeq: 9, DedupKey: ApprovalNeededDedupKey(run.Run), Type: SignalSuspend, Status: status, At: at.Add(c.at).Format(time.RFC3339Nano)}); err != nil {
					t.Fatal(err)
				}
			}
			r := NewRunLog(&RunOptions{Store: store, OnApprovalNeeded: func(RunRecord) {}})
			var q []RunRecord
			r.collectApprovalNeededLocked(&q)
			r.collectApprovalNeededLocked(&q)
			if len(q) != c.want {
				t.Fatalf("notifications=%d want %d", len(q), c.want)
			}
		})
	}
}
