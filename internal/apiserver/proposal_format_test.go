package apiserver

import (
	"context"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/apply"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/draft"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/proposal"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/repository"
	"strings"
	"testing"
)

func TestConsoleProposalDecisionFormats(t *testing.T) {
	for _, fromDraft := range []bool{false, true} {
		for action, want := range map[string]string{"approve": "approved", "reject": "rejected"} {
			ts, e := proposalServer(t)
			ctx := context.Background()
			raw := []byte(`{"apiVersion":"core/v1","kind":"Proposal","metadata":{"name":"example","scope":"global"},"spec":{"title":"账号审批","priority":"high","status": "submitted","summary":"申请","acceptance":["检查"],"proposer":"test","landing":{"target":"doc"}}}`)
			o := &repository.Object{Kind: "Proposal", Name: "example", Scope: "global", Content: raw}
			r, err := e.Apply(ctx, o, apply.Options{FieldManager: "console:obj-session"})
			if err != nil {
				t.Fatal(err)
			}
			fm := "console:" + action
			req := map[string]any{"kind": "Proposal", "scope": "global", "name": "example", "fieldManager": fm, "reasonRef": fm + ":example", "fromDraft": true}
			if fromDraft {
				if err := e.Drafts.Put(&draft.Draft{Kind: "Proposal", Name: "example", Scope: "global", Content: raw, FieldManager: "test", BaseRV: r.RV}); err != nil {
					t.Fatal(err)
				}
			} else {
				if code, _ := postProp(t, ts, "/v1/apply", req); code != 404 {
					t.Fatalf("expected missing draft, got %d", code)
				}
				flipped, ok := proposal.FlipStatus(raw, "submitted", want)
				if !ok || string(flipped) != strings.Replace(string(raw), "submitted", want, 1) {
					t.Fatal("status patch")
				}
				req["fromDraft"] = false
				req["decisionFallback"] = true
				req["resourceVersion"] = r.RV
				req["content"] = string(flipped)
			}
			if code, b := postProp(t, ts, "/v1/apply", req); code != 200 {
				t.Fatalf("draft %t: %d %s", fromDraft, code, b)
			}
			live, err := e.Repo.Get(ctx, "Proposal", "global", "example")
			if err != nil {
				t.Fatal(err)
			}
			spec, ok := proposal.Parse(live.Content)
			if !ok || spec.Status != want || live.ResourceVersion <= r.RV {
				t.Fatalf("draft %t got %+v", fromDraft, spec)
			}
		}
	}
}
