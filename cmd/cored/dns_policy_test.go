package main

import (
	"context"
	"strings"
	"testing"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/scheme"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/workflow"
)

func TestDNSBridgeDeniesUnscopedMutation(t *testing.T) {
	policy, err := scheme.Load([]byte(`apiVersion: core/v1
kind: Scheme
metadata: {name: default, scope: builtin}
spec: {version: "1", kinds: [{kind: Scheme, storage: git}], runtime: {maintenanceRules: {dns: {mode: user-only}}}}
`))
	if err != nil {
		t.Fatal(err)
	}
	b := &opsRunBridge{scheme: policy}
	for _, op := range []string{scheme.DNSRecordUpsert, "delete-dns-record"} {
		_, err := b.invokeOp(context.Background(), "cli", workflow.NodeView{Connector: "dns-cli", Op: op}, nil)
		if err == nil || !strings.Contains(err.Error(), "DNS") {
			t.Fatalf("%s: %v", op, err)
		}
	}
}
