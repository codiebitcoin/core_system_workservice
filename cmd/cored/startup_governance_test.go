package main

import (
	"testing"
	"time"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/scheme"
)

func TestStartupWorkflowUsesLiveGovernance(t *testing.T) {
	config := &scheme.Scheme{}
	boot := &coredStartup{
		scheme: config,
		stores: &coredStores{},
		flags:  &coredFlags{ApprovalTimeout: new(time.Duration)},
	}
	boot.configureRunOptions()
	opts := boot.workflow.runOpts
	if opts.Scheme != config || opts.AgentCLISuspendTimeout != 0 {
		t.Fatal("run log must read the active scheme without a fixed timeout override")
	}
	next := &scheme.Scheme{}
	next.Spec.Runtime = map[string]any{"runGovernance": map[string]any{
		"agentCli": map[string]any{"suspendTimeout": "3h20m"},
	}}
	config.Replace(next)
	if got := opts.Scheme.RunGovernance().AgentCLISuspendTimeout; got != 200*time.Minute {
		t.Fatalf("workflow options use stale timeout %v after scheme replacement", got)
	}
}
