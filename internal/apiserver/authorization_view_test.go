package apiserver

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/permission"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/repository"
)

func TestAuthorizationViewProjectsScopesAndRespectsVisibility(t *testing.T) {
	store := NewGrantStore("")
	store.Grant("wf", "workflow.trigger:manual", 4, "alice")
	store.Grant("wf", "workflow.trigger:timer", 3, "bob")
	store.Grant("Workflow/core/wf", "Workflow/core/wf/approve-resume", 0, "alice")
	perm := permission.NewLoadedSystem()
	err := perm.LoadObjects([]permission.ObjectDoc{
		{Kind: "Role", Name: "reader", Content: []byte("spec: {permissions: [{scope: 'systems/core/*', actions: [read]}]}")},
		{Kind: "Group", Name: "users", Content: []byte("spec: {roles: [role/reader]}")},
	})
	if err != nil {
		t.Fatal(err)
	}
	d := &deps{o: &options{grants: store, perm: perm}, objects: &fakeObjects{objs: []*repository.Object{
		{Kind: "Workflow", Scope: "core", Name: "wf", ResourceVersion: 4},
	}}}
	query := func(subject string) (bool, []rolePermissionView, map[string]workflowGrantView) {
		t.Helper()
		req := withSubjectSource(httptest.NewRequest("GET", "/v1/authorizations", nil), SubjectSourceSession)
		req.Header.Set(SubjectHeader, subject)
		rec := httptest.NewRecorder()
		d.listAuthorizations(rec, req)
		var body struct {
			AllGrants   bool
			Permissions []rolePermissionView
			Grants      []workflowGrantView
		}
		if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-store" || json.Unmarshal(rec.Body.Bytes(), &body) != nil {
			t.Fatalf("unexpected response: %d %s", rec.Code, rec.Body.String())
		}
		grants := map[string]workflowGrantView{}
		for _, row := range body.Grants {
			grants[row.Action] = row
		}
		return body.AllGrants, body.Permissions, grants
	}
	all, rows, grants := query(`{"user":"alice","groups":["group/users"]}`)
	if all || len(rows) != 1 || rows[0].System != "core" || rows[0].Scope != "systems/core/*" {
		t.Fatalf("wrong effective permissions: %+v", rows)
	}
	if len(grants) != 2 || grants["approve-resume"].Status != "legacy" || grants["approve-resume"].Scope != "core" ||
		grants["workflow.trigger:manual"].Status != "recorded" || grants["workflow.trigger:manual"].System != "core" {
		t.Fatalf("wrong user grants: %+v", grants)
	}
	all, rows, grants = query(`{"user":"root","roles":["global/admin"]}`)
	if !all || len(rows) != 1 || rows[0].System != "*" || len(grants) != 3 || grants["workflow.trigger:timer"].Status != "stale" {
		t.Fatalf("wrong admin projection: all=%v roles=%+v grants=%+v", all, rows, grants)
	}
}
