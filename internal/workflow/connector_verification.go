package workflow

import (
	"fmt"
	"regexp"
	"strings"
)

// ConnectorVerification is a machine receipt from a configured verification CLI.
// It never comes from the model's summary or the text of an approval.
type ConnectorVerification struct {
	Run      int64  `json:"run"`
	Plan     string `json:"plan"`
	Revision string `json:"revision"`
	Checks   []struct {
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
	if r == nil || proof == nil || start.Run <= 0 || start.Run != proof.Run || start.Involved != proof.Plan || start.WorkflowScope == "" || !strings.HasPrefix(proof.Plan, "ChangePlan/"+start.WorkflowScope+"/") || !evidenceHash.MatchString(proof.Revision) || len(proof.Checks) == 0 || len(proof.Checks) > 128 {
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
	for _, id := range strings.Split(required, ",") {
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
	if run.Involved != start.Involved || run.WorkflowScope != start.WorkflowScope || run.Status != RunSuspended || run.SuspendWhy != SuspendAgentCLI || run.Phase != node.Phase || !LastSuspendedAt(*run).Equal(LastSuspendedAt(start)) || run.Verify != nil {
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
