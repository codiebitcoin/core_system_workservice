package main

import (
	"context"
	"strings"
	"testing"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/eventbus"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/eventpub"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/scheme"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/sessionchat"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/workflow"
)

func TestChatTaskBridgeDispatchAndReceipt(t *testing.T) {
	sch := &scheme.Scheme{}
	bus := eventbus.NewBus(nil)
	ch, cancel := bus.Subscribe("")
	defer cancel()
	b := newChatTaskBridge(&eventpub.Publisher{Sch: sch, Bus: bus}, sch, t.Logf)
	b.runs = workflow.NewRunLog(&workflow.RunOptions{RingSize: 32})
	text := "提交任务 one\n保留全部验收条件 token=abcdef123456"
	if _, err := b.SubmitChatTask(context.Background(), "s", text); err == nil {
		t.Fatal("missing event registration accepted")
	}
	sch.Spec.EventTypes = []scheme.EventType{{Type: workflow.ChatTaskEvent, Source: sessionchat.ChatTaskSource, DefaultLevel: "info", Route: "workflows/default-task"}}
	if _, err := b.SubmitChatTask(context.Background(), "s", text); err == nil {
		t.Fatal("unbound event accepted")
	}
	sch.Spec.Dispatch = []scheme.DispatchRule{{On: workflow.ChatTaskEvent, For: "any", Dispatch: "workflows/default-task"}}
	go func() {
		e, ok := <-ch
		if !ok {
			return
		}
		if e.Source != eventpub.SourceSystem || !strings.Contains(e.Note, "保留全部验收条件") || strings.Contains(e.Note, "abcdef123456") {
			t.Error("body omitted or sensitive value exposed")
		}
		b.runs.StartRunOutcome(workflow.TriggerRecord{EventID: e.ID, Type: e.Type, Source: e.Source, Involved: e.Involved, DedupKey: e.DedupKey, Route: "workflows/default-task", Note: e.Note}, workflow.ExecutorBinding{Executor: workflow.ExecWorkflow, Target: "default-task"})
	}()
	r, err := b.SubmitChatTask(context.Background(), "s", text)
	if err != nil || r.Run <= 0 || r.Workflow != "default-task" || r.EventID == "" {
		t.Fatalf("%+v %v", r, err)
	}
	second, err := b.SubmitChatTask(context.Background(), "s", text)
	if err != nil || r != second || b.runs.State().Started != 1 {
		t.Fatal("repeat task receipt changed")
	}
}
