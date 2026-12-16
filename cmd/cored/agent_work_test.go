package main

import (
	"context"
	"fmt"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/repository"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/workflow"
	"strings"
	"testing"
)

type workFixture map[string]string

func (f workFixture) Get(ctx context.Context, k, s, n string) (*repository.Object, error) {
	spec, ok := f[k+"/"+s+"/"+n]
	if !ok {
		return nil, repository.ErrNotFound
	}
	return &repository.Object{Kind: k, Scope: s, Name: n, ResourceVersion: 1, Content: []byte(fmt.Sprintf("kind: %s\nmetadata: {scope: %s, name: %s}\nspec: %s\n", k, s, n, spec))}, nil
}
func TestAgentWorkRuntimeSwap(t *testing.T) {
	ctx := context.Background()
	f := workFixture{"Interface/global/context": "{ops: [{op: lookup}]}", "ConnectorOps/global/tools": "{mode: cli, ops: [verify, deny]}", "RuleScheme/cored/safe": "{requiredInputs: [trigger], requiredOutputs: [result], deniedTools: [deny]}"}
	var work, partition string
	for _, runtime := range []string{"codex", "dsh"} {
		f["Agent/global/"+runtime] = "{runtime: " + runtime + ", defaultProvider: Provider/global/" + runtime + ", startup: {imports: [Interface/global/context, ConnectorOps/global/tools]}}"
		f["Provider/global/"+runtime] = "{connector: ConnectorOps/global/" + runtime + "}"
		f["ConnectorOps/global/"+runtime] = "{mode: cli, ops: [" + runtime + "-exec]}"
		raw := []byte("kind: Workflow\nmetadata: {scope: cored, name: qa}\nspec:\n  imports: [MemoryScheme/global/default]\n  phases:\n  - {phase: Review, name: judge, unit: agent, agentRef: Agent/global/" + runtime + ", agentWorkRef: WorkScheme/global/default, imports: [RuleScheme/cored/safe], contextPassing: {fields: [trigger]}}\n")
		if err := workflow.ValidateDecl(raw, nil); err != nil {
			t.Fatal(err)
		}
		v := bindWorkflow(ctx, f, workflow.DocsSpecs{Lookup: func(string) ([]byte, bool) { return raw, true }}.ResolveSpec("qa"))
		if v.BindingError != "" || len(v.Nodes) != 1 {
			t.Fatalf("%+v", v)
		}
		n := v.Nodes[0]
		e, err := resolveWorker(ctx, f, "cored", &n)
		if err != nil || len(n.Startup) != 2 || n.Op != runtime+"-exec" || len(n.RefRules) != 1 || len(n.Startup[1].Ops) != 1 || len(e.Rules.RequiredInputs) != 1 {
			t.Fatal(n, err)
		}
		if _, _, err := (&connectorAgentRuntime{}).workerContext(ctx, workflow.RunRecord{}, n, e, nil); err == nil {
			t.Fatal("missing input")
		}
		key := e.Partition("cored", n.AgentWorkRef, "Repository/cored/demo")
		if work != "" && (work != n.Prompt || key != partition) {
			t.Fatal("work changed")
		}
		partition, work = key, n.Prompt
		n.SchemeVersions[n.AgentRef] = 10
		if _, err := resolveWorker(ctx, f, "cored", &n); err == nil || !strings.Contains(err.Error(), "版本") {
			t.Fatal("stale binding accepted", err)
		}
	}
}
