package workflow

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/delivery"
)

// ConnectorVerification is a machine receipt from a configured verification CLI.
// It never comes from the model's summary or the text of an approval.
type ConnectorVerification struct {
	InputDigest string           `json:"inputDigest,omitempty"`
	Proofs      []delivery.Proof `json:"proofs,omitempty"`
	Run         int64            `json:"run"`
	Plan        string           `json:"plan"`
	Revision    string           `json:"revision"`
	Checks      []struct {
		ID             string `json:"id"`
		Passed         bool   `json:"passed"`
		EvidenceSHA256 string `json:"evidenceSha256"`
	} `json:"checks"`
}

var (
	evidenceHash = regexp.MustCompile("^[a-f0-9]{64}$")
	checkName    = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9._-]{0,79}$")
)

// Require every configured check, a pinned artifact, and the current system plan.
// No generic command evaluation or substitution for an existing Verifying gate.
func (r *RunLog) RecordConnectorVerification(start RunRecord, node NodeView, proof *ConnectorVerification, required string) error {
	planPrefix := "ChangePlan/" + start.WorkflowScope + "/"
	if start.HasReviewedInputs() {
		// A reviewed plan can explicitly bind a global workflow.
		planPrefix = "ChangePlan/"
	}
	if r == nil || proof == nil || start.Run <= 0 || start.Run != proof.Run || start.Involved != proof.Plan || start.WorkflowScope == "" || !strings.HasPrefix(proof.Plan, planPrefix) || !evidenceHash.MatchString(proof.Revision) || len(proof.Checks) == 0 || len(proof.Checks) > 128 {
		return fmt.Errorf("missing or mismatched verification receipt")
	}
	seen := map[string]bool{}
	v := VerifyVerdict{OK: true, AuditID: proof.Revision, Note: "checked release artifact"}
	for _, c := range proof.Checks {
		if !checkName.MatchString(c.ID) || seen[c.ID] || !c.Passed || !evidenceHash.MatchString(c.EvidenceSHA256) {
			return fmt.Errorf("invalid or failed verification evidence")
		}
		seen[c.ID] = true
		v.Findings = append(v.Findings, VerifyFinding{Rule: c.ID, Severity: "pass", Message: "evidence sha256=" + c.EvidenceSHA256})
		v.PassChecks++
	}
	if a := start.Delivery; a != nil {
		if a.Stage != "verification" || proof.InputDigest != a.Digest {
			return fmt.Errorf("验收回执与派发输入不符")
		}
		if err := a.Verify(proof.Proofs, seen); err != nil {
			return err
		}
		v.InputDigest = a.Digest
		v.Proofs = proof.Proofs
	}
	for _, id := range strings.Split(required, ",") {
		if start.Delivery != nil && required == "" {
			break
		}
		if !seen[strings.TrimSpace(id)] {
			return fmt.Errorf("required check absent")
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	i := r.indexOfRunLocked(start.Run)
	if i < 0 {
		return fmt.Errorf("verification run not found")
	}
	run := &r.ring[i]
	sameAttempt := LastSuspendedAt(*run).Equal(LastSuspendedAt(start))
	if start.HasReviewedInputs() {
		sameAttempt = AttemptID(start) != "" && AttemptID(start) == AttemptID(*run)
	}
	if run.Involved != start.Involved || run.WorkflowScope != start.WorkflowScope || run.Status != RunSuspended || run.SuspendWhy != SuspendAgentCLI || run.Phase != node.Phase || !sameAttempt || run.Verify != nil {
		return fmt.Errorf("verification no longer current")
	}
	actual, ok := agentCLINodeOf(run.Nodes, run.Phase)
	if !ok || actual.Name != node.Name || actual.Op != node.Op || actual.Connector != node.Connector || actual.AgentWorkRef != node.AgentWorkRef || actual.AgentWorkRef == "" || actual.SchemeVersions["ConnectorOps/global/"+node.Connector] <= 0 {
		return fmt.Errorf("verification node mismatch")
	}
	for _, p := range run.Phases {
		if p == string(Verifying) {
			return fmt.Errorf("use the configured verification gate")
		}
	}
	run.Verify = &v
	if r.opts.Store != nil {
		persistAppend("connector verification", r.opts.Store.AppendRun(runToRow(*run)))
	}
	return nil
}
