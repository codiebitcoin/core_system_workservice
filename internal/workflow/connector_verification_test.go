package workflow

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/delivery"
)

func TestConnectorVerification(t *testing.T) {
	node := NodeView{Unit: "agent", Phase: "Checking", Name: "test", Provider: ProviderOpenAICLI, Op: "verify", Connector: "worker", AgentWorkRef: "WorkScheme/sample/check", SchemeVersions: map[string]int64{"ConnectorOps/global/worker": 1}}
	record := RunRecord{Run: 22, Involved: "ChangePlan/sample/first", WorkflowScope: "sample", Nodes: []NodeView{node}, Status: RunSuspended, Phase: "Checking", SuspendWhy: SuspendAgentCLI}
	r := &RunLog{ring: []RunRecord{record}}
	var p ConnectorVerification
	if err := json.Unmarshal([]byte(`{"run":22,"plan":"ChangePlan/sample/first","revision":"`+strings.Repeat("a", 64)+`","checks":[{"id":"tests","passed":true,"evidenceSha256":"`+strings.Repeat("b", 64)+`"}]}`), &p); err != nil {
		t.Fatal(err)
	}
	reject := func() {
		t.Helper()
		if r.RecordConnectorVerification(record, node, &p, "tests") == nil || r.ring[0].Verify != nil {
			t.Fatal("unexpected acceptance")
		}
	}
	p.Run++
	reject()
	p.Run--
	p.Plan += "x"
	reject()
	p.Plan = record.Involved
	p.Checks[0].Passed = false
	reject()
	p.Checks[0].Passed = true
	p.Checks = append(p.Checks, p.Checks[0])
	reject()
	p.Checks = p.Checks[:1]
	r.ring[0].Phases = []string{"Verifying"}
	reject()
	r.ring[0].Phases = nil
	r.ring[0].Status = RunFailed
	reject()
	r.ring[0].Status = RunSuspended
	if r.RecordConnectorVerification(record, node, &p, "tests,missing") == nil {
		t.Fatal("missing check")
	}
	if err := r.RecordConnectorVerification(record, node, &p, "tests"); err != nil || r.ring[0].Verify.PassChecks != 1 {
		t.Fatal(err)
	}
	if r.RecordConnectorVerification(record, node, &p, "tests") == nil {
		t.Fatal("replayed receipt")
	}
}

func TestDeliveryVerificationRequiresMatchingPlanSlice(t *testing.T) {
	node := NodeView{Unit: "agent", Phase: "Verify", Name: "check", Provider: ProviderOpenAICLI, Op: "verify", Connector: "worker", AgentWorkRef: "WorkScheme/test/verify", SchemeVersions: map[string]int64{"ConnectorOps/global/worker": 1}}
	a := &delivery.Assignment{Stage: "verification", Digest: "snapshot", Unit: delivery.Unit{Name: "buyer"}, Acceptance: map[string]delivery.Criterion{"buy": {Owner: "buyer", Level: "contract", Evidence: []string{"balance"}}}}
	run := RunRecord{Run: 7, Phase: node.Phase, WorkflowScope: "global", SuspendWhy: SuspendAgentCLI, Status: RunSuspended, Involved: "ChangePlan/store/approved", Nodes: []NodeView{node}, Delivery: a}
	run.History = []HistoryRow{{To: node.Phase, On: EdgeAgentCLISpawn, At: "2026-01-10T00:00:00Z"}}
	var proof ConnectorVerification
	err := json.Unmarshal([]byte(`{"run":7,"plan":"ChangePlan/store/approved","revision":"`+strings.Repeat("a", 64)+`","checks":[{"id":"balance","passed":true,"evidenceSha256":"`+strings.Repeat("b", 64)+`"}]}`), &proof)
	if err != nil {
		t.Fatal(err)
	}
	proof.InputDigest = a.Digest
	proof.Proofs = []delivery.Proof{{Criterion: "buy", Owner: "seller", Level: "contract", Checks: []string{"balance"}}}
	log := &RunLog{ring: []RunRecord{run}}
	if err := log.RecordConnectorVerification(run, node, &proof, ""); err == nil {
		t.Fatal("foreign owner passed")
	}
	proof.Proofs[0].Owner = "buyer"
	stale := run
	stale.History = []HistoryRow{{To: node.Phase, On: EdgeAgentCLISpawn, At: "2026-01-09T00:00:00Z"}}
	if log.RecordConnectorVerification(stale, node, &proof, "") == nil {
		t.Fatal("receipt from the preceding attempt passed")
	}
	log.ring[0].History = append(log.ring[0].History, HistoryRow{To: node.Phase, On: "agentcli-transcript", At: "2026-01-10T00:00:01Z"})
	if err := log.RecordConnectorVerification(run, node, &proof, ""); err != nil {
		t.Fatal(err)
	}
	v := runFromRow(runToRow(log.ring[0])).Verify
	if v.InputDigest != a.Digest || len(v.Proofs) != 1 || v.Proofs[0].Owner != "buyer" {
		t.Fatal(v)
	}
}
