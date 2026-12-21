package apiserver

import (
	"context"
	"encoding/json"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/apply"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/eventbus"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/eventpub"
	lc "github.com/friddle-self-recursive-agent/core_system_workservice/internal/lifecycle"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/permission"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/repository"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/scheme"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/sessionchat"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/workflow"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSystemLifecycleAPI(t *testing.T) {
	sch, e := scheme.Load([]byte(`apiVersion: core/v1
kind: Scheme
metadata: {name: test, scope: builtin}
spec:
  version: core/v1
  kinds:
    - {kind: Scheme, builtin: true, storage: core/scheme.yaml}
    - {kind: ServiceDesc, builtin: true, storage: systems/<name>/system.yaml}
    - {kind: Task, storage: "global/tasks/<name>.yaml | systems/<s>/tasks/<name>.yaml"}
    - {kind: Workflow, storage: global/workflows/<name>.yaml}
    - {kind: Provider, storage: global/providers/<name>.yaml}
`))
	if e != nil {
		t.Fatal(e)
	}
	sch.EnableDocuments()
	sch.EnableLifecycle()
	repo, e := repository.OpenSQLite(t.TempDir()+"/test.db", sch, nil, "")
	if e != nil {
		t.Fatal(e)
	}
	defer repo.Close()
	ctx := context.Background()
	perm := permission.NewLoadedSystem()
	a := &apply.Engine{Sch: sch, Repo: repo, Perm: perm}
	runner := &fakeManualRun{out: workflow.StartOutcome{Accepted: true, RunID: 89}}
	chat := &sessionchat.Service{}
	d := &deps{sch: sch, objects: repo, applier: a, publisher: &eventpub.Publisher{Sch: sch, Bus: eventbus.NewBus(nil)}, o: &options{perm: perm, chat: chat, manualRun: runner}}
	mux := http.NewServeMux()
	registerLifecycle(d, mux)
	post := func(path string, body any, auth bool, code int) []byte {
		t.Helper()
		b, _ := json.Marshal(body)
		req := httptest.NewRequest("POST", "/v1/system/lifecycle"+path, strings.NewReader(string(b)))
		req.Header.Set(SubjectHeader, `{"user":"operator","roles":["global/admin"]}`)
		if auth {
			req = withSubjectSource(req, SubjectSourceSession)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != code {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
		return w.Body.Bytes()
	}
	plan := func(q lc.Request) lc.Plan {
		t.Helper()
		var p lc.Plan
		if e := json.Unmarshal(post("", q, true, 200), &p); e != nil {
			t.Fatal(e)
		}
		if len(p.Blockers) > 0 || len(p.Warnings) > 0 {
			t.Fatal(p)
		}
		return p
	}
	q := lc.Request{Operation: "init", System: "sample", Task: true}
	post("", q, false, 403)
	p := plan(q)
	if _, err := repo.Get(ctx, "ServiceDesc", "sample", "sample"); err == nil {
		t.Fatal("preview stored object")
	}
	q.Confirm = p.Digest
	p = plan(q)
	if p.Receipt == "" || p.TaskRef == "" {
		t.Fatal(p)
	}
	post("", q, true, 409)
	q = lc.Request{Operation: "sync", System: "sample"}
	p = plan(q)
	q.Confirm = p.Digest
	p = plan(q)
	if p.Phase != "DocumentsSynced" {
		t.Fatal(p)
	}
	q.Confirm = ""
	p = plan(q)
	if p.Sync.Same < 10 || p.Sync.Create != 0 || p.Sync.Update != 0 {
		t.Fatal(p.Sync)
	}
	if owner, ok := sch.ScopeSystem("sample"); !ok || owner != "sample" {
		t.Fatal("new system documents must be addressable in their own scope")
	}
	for _, admin := range []bool{false, true} {
		req := httptest.NewRequest("GET", "/v1/concepts", nil)
		req.Header.Set(SubjectHeader, `{"user":"operator","roles":["global/admin"]}`)
		if admin {
			req = withSubjectSource(req, SubjectSourceSession)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		var graph lc.Graph
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &graph) != nil || len(graph.Kinds) == 0 {
			t.Fatalf("invalid concept graph, status %d", w.Code)
		}
		if !admin {
			if graph.Nodes != nil || graph.Systems != nil || len(graph.Plans) != 0 || len(graph.EventTypes) != 0 {
				t.Fatal("unauthenticated graph exposed instance data")
			}
			continue
		}
		overview := 0
		for _, n := range graph.Nodes {
			if n.Managed && n.Owner == "sample" && n.TopicKey == "Overview" && n.Topic == "系统概览" {
				overview++
			}
		}
		if overview != 1 || len(graph.EventTypes) != len(graph.Events) || len(graph.EventTypes) == 0 {
			t.Fatalf("missing topic or event metadata: %d overview, %d/%d events", overview, len(graph.EventTypes), len(graph.Events))
		}
	}
	for _, o := range []*repository.Object{lc.Body("Workflow", "global", "test", lc.Map{"enabled": true}, nil, 0), lc.Body("ChangeScheme", "sample", "docs", lc.Map{"triggers": []string{"SystemChanged"}, "stages": []string{"document", "deployment"}, "workflows": lc.Map{"deployment": "Workflow/global/test"}}, nil, 0)} {
		if _, _, err := repo.Write(ctx, o, "test", ""); err != nil {
			t.Fatal(err)
		}
	}
	receipt := chat.SystemFileChanged(ctx, "code", "systems/sample/system.yaml", "abc")
	if !strings.HasPrefix(receipt, "ChangePlan/sample/") {
		t.Fatal(receipt)
	}
	step := lc.Map{"ref": receipt, "revision": 1, "step": 1}
	post("/advance", step, true, 409)
	step["step"] = 0
	post("/advance", step, true, 200)
	step["step"] = 1
	post("/advance", step, true, 409)
	step["revision"] = 2
	post("/advance", step, true, 200)
	if runner.calls != 1 || runner.rec.Involved != receipt || runner.bind.Target != "test" {
		t.Fatal(runner)
	}
}
