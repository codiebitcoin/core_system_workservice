package apiserver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/apply"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/docrepo"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/eventbus"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/repository"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/scheme"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/sessionchat"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/setup"
)

type authoringTestSecret struct{}

func (authoringTestSecret) Secret(string) (string, error) { return "test-model-key", nil }

func TestWorkflowAuthoringCarriesDesignAndCorrectionsThroughRegistration(t *testing.T) {
	const design = "core/workflow-design/report-timer.md"
	docs, err := docrepo.NewSet("core=" + designDocRepo(t, map[string]string{
		"workflow-design/report-timer.md": "# 报表巡检\n\n验收口径为已归档的告警数量。",
		"chat-modes/report-edit.md":       "# 模式独立正文",
		"rules/report-edit.md":            "# 报表规则 R-42",
		"context/records.md":              "# 数据口径与来源",
	}))
	if err != nil {
		t.Fatal(err)
	}
	raw := strings.Replace(string(setup.DefaultScheme()), "    workflows:\n", "    workflows:\n      installed: []\n", 1)
	sch, err := scheme.Load([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	repo, err := repository.NewGit(t.TempDir(), sch, nil)
	if err != nil {
		t.Fatal(err)
	}
	mode := &repository.Object{Kind: "ChatMode", Scope: "global", Name: "chat-mode-doc-edit",
		Content: []byte(`apiVersion: core/v1
kind: ChatMode
metadata: {name: chat-mode-doc-edit, scope: global}
spec:
  mode: doc-edit
  enable: true
  designRef: DesignDoc/core/chat-modes/report-edit.md
  refRules: [DesignDoc/core/rules/report-edit.md]
  refDocs: [DesignDoc/core/context/records.md]
  tools: [workflow-authoring]
  workflows: []
  prompt: 审核报表流程后再写草稿
`)}
	if _, _, err := repo.Write(context.Background(), mode, "authoring-test", ""); err != nil {
		t.Fatal(err)
	}
	var turns atomic.Int32
	fakeModel := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct{ Messages []map[string]string }
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("read model request: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		turn := turns.Add(1)
		system, user := request.Messages[0]["content"], request.Messages[len(request.Messages)-1]["content"]
		for _, required := range []string{"Workflow 创建规则", "Scheme/Workflow", design, "验收口径为已归档的告警数量", "模式独立正文", "报表规则 R-42", "数据口径与来源", "审核报表流程后再写草稿"} {
			if !strings.Contains(system, required) {
				t.Errorf("turn %d missing source %q", turn, required)
			}
		}
		interval := "30m"
		if turn == 2 {
			if !strings.Contains(user, "改成每 10 分钟") || !strings.Contains(user, "30m") ||
				!strings.Contains(fmt.Sprint(request.Messages[1:len(request.Messages)-1]), "只定时") {
				t.Errorf("second turn did not receive the earlier request and draft: %+v", request.Messages[1:])
			}
			interval = "10m"
		}
		body := fmt.Sprintf(`apiVersion: core/v1
kind: Workflow
metadata: {name: report-timer, scope: global}
spec:
  designRef: DesignDoc/core/workflow-design/report-timer.md
  enabled: true
  triggers:
    timer: {enabled: true, interval: %s}
  phases:
    - {name: start, phase: Idle, unit: gate}
    - {name: report, phase: Reporting, unit: agent, connector: connectops-codex, provider: openai-cli, dispatch: cli, op: codex-exec, agentRef: Agent/global/reporter, prompt: 汇总已归档告警}
  transitions:
    - {from: Idle, "on": advance, to: Reporting}
`, interval)
		reply, _ := json.Marshal(map[string]string{"reply": "已更新定时草稿", "placement": "standalone", "yaml": body})
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": map[string]string{"content": string(reply)}}}})
	}))
	defer fakeModel.Close()
	provider := &repository.Object{Kind: "Provider", Scope: "global", Name: "openai-default",
		Content: []byte(fmt.Sprintf(`apiVersion: core/v1
kind: Provider
metadata: {name: openai-default, scope: global}
spec:
  auth: {secret: {source: "secret:model-key"}}
  config: {baseUrl: %q, defaultModel: test-model}
`, fakeModel.URL))}
	if _, _, err := repo.Write(context.Background(), provider, "authoring-test", ""); err != nil {
		t.Fatal(err)
	}
	engine := &apply.Engine{Sch: sch, Repo: repo, Bus: eventbus.NewBus(nil), Perm: fixturePerm(t), DesignDocs: WithBundledDesignDocs(docs)}
	handler := New(sch, repo, engine, nil, nil, nil, nil, nil, nil,
		WithSessionChat(sessionchat.New("", repo, authoringTestSecret{})), WithWorkflowAuthoring(), WithDesignDocs(docs),
		WithAuthToken("authoring-test"))
	call := func(method, path string, body any) map[string]any {
		t.Helper()
		raw, _ := json.Marshal(body)
		r := httptest.NewRequest(method, path, strings.NewReader(string(raw)))
		r.Header.Set("Authorization", "Bearer authoring-test")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		var reply map[string]any
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &reply) != nil {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
		}
		return reply
	}
	created := call("POST", "/v1/chat/sessions", map[string]bool{"workflowCreation": true})
	id := created["sessionId"].(string)
	turn := func(text string) string {
		reply := call("POST", "/v1/chat/sessions/"+id+"/messages", map[string]string{"text": text})
		return reply["reply"].(string)
	}
	if preview := turn("创建工作流 report-timer，只定时每 30 分钟运行并启用。设计文档 " + design); !strings.Contains(preview, "预检通过") {
		t.Fatalf("first preview: %s", preview)
	}
	if preview := turn("改成每 10 分钟运行"); !strings.Contains(preview, "10m") || !strings.Contains(preview, "预检通过") {
		t.Fatalf("corrected preview: %s", preview)
	}
	if _, err := repo.Get(context.Background(), "Workflow", "global", "report-timer"); err == nil {
		t.Fatal("model turn wrote an executable Workflow")
	}
	if reply := turn("确认创建"); !strings.Contains(reply, "登记到工作流列表") {
		t.Fatalf("creation receipt: %s", reply)
	}
	obj, err := repo.Get(context.Background(), "Workflow", "global", "report-timer")
	if err != nil || !strings.Contains(string(obj.Content), "interval: 10m") ||
		!strings.Contains(string(obj.Content), "designRef: "+design) ||
		strings.Contains(string(obj.Content), "GhIssueEvent") || !sch.WorkflowInstalled("report-timer", false) {
		t.Fatalf("stored definition or registration wrong: %+v %v", obj, err)
	}
	list, _ := json.Marshal(call("GET", "/v1/workflows", nil))
	if !strings.Contains(string(list), "report-timer") || turns.Load() != 2 {
		t.Fatalf("workflow is not visible or confirmation contacted the model: turns=%d", turns.Load())
	}
}
