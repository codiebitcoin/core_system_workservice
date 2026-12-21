package providerhealth

import "testing"

func TestObservedHealth(t *testing.T) {
	d := t.TempDir()
	var a, b Registry
	if a.Open(d) != nil || b.Open(d) != nil {
		t.Fatal("open")
	}
	const ref = "Provider/test/db"
	if a.Read(ref, 1).Status != "broken" {
		t.Fatal("unverified")
	}
	if a.Record(ref, 1, "ready") != nil || b.Read(ref, 1).Status != "ok" || b.Read(ref, 2).Status != "broken" {
		t.Fatal("revision")
	}
	if b.Record(ref, 1, "raw token") != nil || a.Read(ref, 1).Reason != "probe-failed" {
		t.Fatal("leak")
	}
}

func TestTransitionObserver(t *testing.T) {
	var r Registry
	var states []string
	r.OnTransition(func(ref string, obs Observation) { states = append(states, obs.Status); _ = r.Read(ref, obs.Revision) })
	for _, reason := range []string{"call-succeeded", "call-failed", "call-failed", "ready"} {
		if err := r.Record("Provider/global/logs", 1, reason); err != nil {
			t.Fatal(err)
		}
	}
	if len(states) != 2 || states[0] != "broken" || states[1] != "ok" {
		t.Fatal(states)
	}
}
