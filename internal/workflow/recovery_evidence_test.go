package workflow

import (
	"testing"
	"time"
)

func TestRecoveryEvidence(t *testing.T) {
	now := time.Now()
	at := func(offset int) string { return now.Add(time.Duration(offset) * time.Minute).Format(time.RFC3339Nano) }
	r := RunRecord{Status: RunConverged}
	if VerifiedRead(r, "Read", at(-3), now) {
		t.Fatal("convergence alone")
	}
	r.History = []HistoryRow{{On: EdgeOpsRetry, To: "Read", Actor: "system:workflow-bug-autofix", At: at(-2)}, {On: EdgeOpsResume, To: "Read", At: at(-1)}}
	if !VerifiedRead(r, "Read", at(-3), now) {
		t.Fatal("missing real read")
	}
	for _, bad := range []string{EdgeOpsError, EdgeOpsTimeout, EdgeManualResume, EdgeOpsRetry} {
		r.History[1].On = bad
		if VerifiedRead(r, "Read", at(-3), now) {
			t.Fatal(bad)
		}
	}
	i := 10 * time.Minute
	a := RecoveryCheck{Target: 42, At: now, Verified: true, Healthy: true, ServiceOK: true}
	b, c := a, a
	b.At = now.Add(i)
	c.At = b.At.Add(i)
	if !RecoveryVerified(42, i, a, b, c) || RecoveryVerified(42, i, a, a, c) || RecoveryVerified(43, i, a, b, c) {
		t.Fatal("cadence or identity")
	}
	b.Verified = false
	if RecoveryVerified(42, i, a, b, c) {
		t.Fatal("missing proof")
	}
}
