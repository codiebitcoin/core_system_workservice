package providerhealth

import (
	"path/filepath"
	"testing"
)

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

func TestObservationWriteFailureDoesNotPublish(t *testing.T) {
	var r Registry
	if err := r.Open(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	r.dir = filepath.Join(r.dir, "unavailable")
	r.OnTransition(func(string, Observation) { t.Fatal("published uncommitted state") })
	if r.RecordAs("p", 1, "manual-ok", "operator", "") == nil || r.Read("p", 1).Reason != "unchecked" {
		t.Fatal("failed write appeared healthy")
	}
}

func TestObservationLateProbeCannotOverwriteRealCall(t *testing.T) {
	var r Registry
	before := r.Read("p", 1)
	if r.Record("p", 1, "call-failed") != nil {
		t.Fatal("record")
	}
	if r.RecordIfCurrent("p", 1, "model-confirmed", "operator", "agent", "id", &before.CheckedAt) != ErrObservationChanged || r.Read("p", 1).Reason != "call-failed" {
		t.Fatal("overwrote newer observation")
	}
}
