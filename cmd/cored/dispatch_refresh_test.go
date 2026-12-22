package main

import (
	"context"
	"testing"
	"time"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/eventbus"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/scheme"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/workflow"
)

func TestDispatchRefreshUsesCommittedSchemeRoutes(t *testing.T) {
	original, err := scheme.Load([]byte(neededScheme))
	if err != nil {
		t.Fatal(err)
	}
	next, err := scheme.Load([]byte(neededScheme))
	if err != nil {
		t.Fatal(err)
	}
	original.Spec.Dispatch = []scheme.DispatchRule{{On: "Incident", For: "any", Dispatch: "workflows/old"}}
	next.Spec.Dispatch = []scheme.DispatchRule{{On: "Incident", For: "any", Dispatch: "workflows/intake"}}

	bus := eventbus.NewBus(nil)
	hub := workflow.NewTriggerHub(nil)
	detach := hub.AttachDispatch(bus, original.DispatchRules())
	defer detach()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	refreshed := make(chan struct{}, 1)
	startDispatchHotRefresh(ctx, bus, hub, original, func() ([]workflow.WorkflowDoc, error) {
		return nil, nil
	}, func(string, ...any) { refreshed <- struct{}{} })
	original.Replace(next)
	if err := bus.Publish(&eventbus.Event{Type: "SystemChannel", Involved: "Scheme/builtin/default"}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-refreshed:
	case <-time.After(time.Second):
		t.Fatal("Scheme apply did not refresh trigger routes")
	}
	hits := hub.ResolveAll("Incident", "Deployment/global/example")
	if len(hits) != 1 || hits[0].Route != "workflows/intake" {
		t.Fatalf("stale route retained: %+v", hits)
	}
}
