package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/eventbus"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/eventpub"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/scheme"
)

func TestSelfBugReportKeepsPanicPayloadPrivate(t *testing.T) {
	cfg, err := scheme.Load([]byte(strings.ReplaceAll(neededScheme, "ApprovalNeeded", fioRuntimeFault)))
	if err != nil {
		t.Fatal(err)
	}
	bus := eventbus.NewBus(nil)
	ch, cancel := bus.Subscribe(fioRuntimeFault)
	defer cancel()
	const panicPayload = "private request contents"
	handler := observeHTTPPanics(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic(panicPayload)
	}), &eventpub.Publisher{Sch: cfg, Bus: bus})
	func() {
		defer func() {
			if value := recover(); value != panicPayload {
				t.Fatalf("server did not retain its panic behavior: %v", value)
			}
		}()
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/private-path", nil))
	}()
	select {
	case ev := <-ch:
		if ev.Involved != fioFaultSubject || ev.Note != fioHTTPPanic || ev.Source != eventpub.SourceSystem {
			t.Fatalf("unexpected fault event: %+v", ev)
		}
	default:
		t.Fatal("fault event was not published")
	}
}

func TestSelfBugJudgeUsesOnlyFioEvidence(t *testing.T) {
	cases := []struct{ source, involved, decision string }{
		{"system", fioFaultSubject, "report"},
		{"human", fioFaultSubject, "ignore"},
		{"system", "WorkService/builtin/example", "ignore"},
	}
	for _, item := range cases {
		raw, _ := json.Marshal(map[string]any{"trigger": map[string]string{
			"type": fioRuntimeFault, "note": fioHTTPPanic, "source": item.source, "involved": item.involved,
		}})
		result, err := judgeSelfBug(context.Background(), "judge", raw)
		var verdict struct{ Decision string }
		if err != nil || json.Unmarshal(result, &verdict) != nil || verdict.Decision != item.decision {
			t.Fatalf("judge returned %s, %v for %s", result, err, item.source)
		}
	}
}
