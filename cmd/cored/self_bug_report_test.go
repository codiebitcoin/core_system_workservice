package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/friddle-self-recursive-agent/core_system_workservice/connectors"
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

type selfBugTestConnector struct {
	created int
	payload map[string]any
}

func (*selfBugTestConnector) Type() string                { return "connectops-gh" }
func (*selfBugTestConnector) Version() string             { return "test" }
func (*selfBugTestConnector) Ops() []string               { return []string{"issue-create", "issue-list"} }
func (*selfBugTestConnector) Probe(context.Context) error { return nil }
func (c *selfBugTestConnector) Invoke(_ context.Context, op string, input []byte) ([]byte, error) {
	if op == "issue-list" {
		if c.created > 0 {
			return json.Marshal([]map[string]any{{"number": 42, "title": c.payload["title"]}})
		}
		return []byte("[]"), nil
	}
	c.created++
	if err := json.Unmarshal(input, &c.payload); err != nil {
		return nil, err
	}
	return []byte(`{"number":42}`), nil
}

func TestSelfBugReportUsesSafeContentAndReusesOpenIssue(t *testing.T) {
	original, found := connectors.LookupOpsConnector("connectops-gh")
	if !found {
		t.Fatal("default GitHub connector was not registered")
	}
	defer connectors.RegisterOpsConnector(original)
	fake := &selfBugTestConnector{}
	connectors.RegisterOpsConnector(fake)
	report := reportSelfBug()
	for i := 0; i < 2; i++ {
		out, err := report(context.Background(), "issue", json.RawMessage(`{
		  "owner":"example","repo":"fio","result":{"class":"http-handler-panic","log":"PRIVATE CONTENT"}
		}`))
		if err != nil || !strings.Contains(string(out), `"issue":42`) {
			t.Fatalf("issue execution returned %s: %v", out, err)
		}
	}
	if fake.created != 1 || strings.Contains(fake.payload["body"].(string), "PRIVATE CONTENT") {
		t.Fatalf("published %d issues or copied private evidence", fake.created)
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
