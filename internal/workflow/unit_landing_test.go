package workflow

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/scheme"
)

func TestNodeUnitsFromScheme(t *testing.T) {
	sch, err := scheme.LoadFile("../setup/default_scheme.yaml")
	if err != nil {
		t.Fatal(err)
	}
	k, err := sch.Lookup("ConnectorOps")
	if err != nil {
		t.Fatal(err)
	}
	if got := k.FieldEnum("flow", "nodes", "unit"); len(got) != 6 || !slices.Equal(got, NodeUnits(nil)) {
		t.Fatalf("default Scheme unit choices and legacy fallback differ: %v", got)
	}
	for _, node := range []string{
		"unit: connectops, connector: source, op: read",
		"unit: nodeExecute, nodeExecute: NodeExecuteOps/global/check, op: run",
		"unit: agent", "unit: service, service: deploy", "unit: gate",
		"unit: workflow, workflow: child, requireChildSuccess: true",
		"unit: workflow, fanout: {from: plan, key: items}",
	} {
		if err := ValidateDecl([]byte("spec: {phases: [{name: one, "+node+"}]}"), sch); err != nil {
			t.Errorf("%s: %v", node, err)
		}
	}
	for _, node := range []string{"unit: nodeExecute", "unit: workflow", "unit: service", "unit: connectops", "unit: session", "unit: other"} {
		if err := ValidateDecl([]byte("spec: {phases: [{name: one, "+node+"}]}"), sch); err == nil {
			t.Errorf("accepted invalid %s", node)
		}
	}
}

func TestNodeUnitsRestrictedScheme(t *testing.T) {
	sch := &scheme.Scheme{}
	sch.Spec.Kinds = []scheme.Kind{{Name: "ConnectorOps", Spec: map[string]any{
		"flow": "?{nodes: []{unit: gate|future|agent|gate}}",
	}}}
	if got := NodeUnits(sch); !slices.Equal(got, []string{"gate", "agent"}) {
		t.Fatalf("unexpected choices: %v", got)
	}
	for _, unit := range []string{"service", "future"} {
		err := ValidateDecl([]byte("spec: {phases: [{name: one, service: test, unit: "+unit+"}]}"), sch)
		if err == nil || !strings.Contains(err.Error(), "[gate|agent]") {
			t.Fatalf("unexpected validation result: %v", err)
		}
	}
	sch.Spec.Kinds[0].Spec["flow"] = "?{nodes: []{unit: unsupported|future}}"
	if choices := NodeUnits(sch); choices == nil || len(choices) != 0 {
		t.Fatalf("empty intersection must remain empty: %#v", choices)
	}
}

func TestUnitLandingOrder(t *testing.T) {
	log := &RunLog{opts: RunOptions{ServiceSpawns: &fakeSpawner{}, ConnectOpsRunner: &fakeOpsRunner{}}}
	nodes := []NodeView{
		{Name: "worker", Phase: "P", Unit: "service"},
		{Name: "first", Phase: "P", Unit: "connectops", Op: "read"},
		{Name: "second", Phase: "P", Unit: "connectops", Op: "read"},
	}
	at := time.Unix(123, 45)
	for _, tc := range []struct {
		entry               bool
		name, from, why, on string
	}{{true, "first", "P", SuspendOps, EdgeOpsRun}, {false, "worker", "Idle", SuspendService, EdgeServiceSpawn}} {
		run := RunRecord{Phase: tc.from, Nodes: nodes, Status: RunRunning}
		sp, handled := log.landUnitLocked(&run, "P", at, tc.entry)
		if !handled || sp == nil || sp.node.Name != tc.name || sp.run.SuspendWhy != tc.why || run.Status != RunSuspended || run.Phase != "P" || len(run.History) != 1 {
			t.Fatalf("entry=%v: incorrect dispatch %+v", tc.entry, sp)
		}
		h := run.History[0]
		if h.On != tc.on || h.From != tc.from || h.To != "P" || h.At != stampNano(at) || (tc.entry && h.Evidence == "") {
			t.Fatalf("incorrect history: %+v", h)
		}
	}
}

func TestUnitLandingMissingExecutor(t *testing.T) {
	log := &RunLog{}
	for _, tc := range []struct {
		node         NodeView
		entry, fails bool
	}{
		{NodeView{Unit: "service"}, true, false},
		{NodeView{Unit: "service"}, false, true},
		{NodeView{Unit: "connectops", Op: "read"}, false, false},
		{NodeView{Unit: "connectops", Op: "repo-push"}, true, true},
		{NodeView{Unit: "nodeExecute", NodeExecute: "NodeExecuteOps/global/script"}, false, true},
		{NodeView{Unit: "agent", Provider: ProviderOpenAICLI, Connector: "cli"}, true, true},
		{NodeView{Unit: "gate"}, false, false},
	} {
		run := RunRecord{Nodes: []NodeView{tc.node}, Status: RunRunning}
		sp, handled := log.landUnitLocked(&run, "", time.Now(), tc.entry)
		if sp != nil || handled != tc.fails || (run.Status == RunFailed) != tc.fails ||
			(tc.fails && (len(run.History) != 1 || run.History[0].Note == "")) ||
			(!tc.fails && len(run.History) != 0) {
			t.Errorf("incorrect fallback for %+v: %v, %v", tc, run.Status, run.History)
		}
	}
}
