package main

import (
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/eventpub"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/workflow"
)

// The routing event and the gate must refer to the same live run. Incident
// payloads cannot request a decision by supplying an approval-shaped key.
func approvalSummary(rec workflow.TriggerRecord, lookup func(int64) (workflow.RunRecord, bool)) *workflow.ApprovalReview {
	id, ok := workflow.RunOfApprovalNeededDedup(rec.DedupKey)
	if !ok || rec.TargetRun != id || rec.Type != workflow.SignalSuspend || rec.Source != eventpub.SourceSystem {
		return nil
	}
	run, found := lookup(id)
	if !found || run.Run != id || rec.Involved != approvalWorkflowRef(run) {
		return nil
	}
	return workflow.ReviewForRun(run)
}
