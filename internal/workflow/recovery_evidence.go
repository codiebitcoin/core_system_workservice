package workflow

import "time"

// VerifiedRead requires a receipt for the specific repair attempt. Unrelated
// progress, an operator resume and a successful daemon health check are not
// evidence that the target operation recovered.
func VerifiedRead(r RunRecord, phase, failedAt string, checked time.Time) bool {
	if r.Status != RunConverged || len(r.Interventions) != 0 || phase == "" {
		return false
	}
	at, err := time.Parse(time.RFC3339Nano, failedAt)
	if err != nil || !at.Before(checked) {
		return false
	}
	retried, completed := false, false
	for _, h := range r.History {
		ts, err := time.Parse(time.RFC3339Nano, h.At)
		if err != nil || ts.After(checked) {
			return false
		}
		if !ts.After(at) {
			continue
		}
		if h.On == EdgeManualResume {
			return false
		}
		if h.To != phase {
			continue
		}
		switch h.On {
		case EdgeOpsRetry:
			if retried || h.Actor != "system:workflow-bug-autofix" {
				return false
			}
			retried = true
			at = ts
		case EdgeOpsRun, EdgeOpsTimeout, EdgeOpsError:
			return false
		case EdgeOpsResume:
			if !retried || completed {
				return false
			}
			completed = true
		}
	}
	return completed
}

// RecoveryCheck is the persisted evidence for one observation. Each probe
// must independently succeed for the same target and respect the cadence.
type RecoveryCheck struct {
	Target                         int64
	Status                         string
	Healthy, ServiceOK, IssueFiled bool
	At                             time.Time
	Issue                          int64
	Reused                         bool
	IssueError, TargetCheck        string
	Verified                       bool
}

func RecoveryVerified(target int64, interval time.Duration, first, second, third RecoveryCheck) bool {
	if target <= 0 || interval <= 0 {
		return false
	}
	var last time.Time
	for _, c := range []RecoveryCheck{first, second, third} {
		if c.Target != target || !c.ServiceOK || !c.Healthy || !c.Verified || c.At.IsZero() || (!last.IsZero() && c.At.Sub(last) < interval) {
			return false
		}
		last = c.At
	}
	return true
}
