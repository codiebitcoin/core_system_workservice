package workflow

import (
	"encoding/json"
	"strings"
	"testing"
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
