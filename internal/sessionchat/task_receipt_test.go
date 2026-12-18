package sessionchat

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type receiptPublisher struct{ suggestionTaskRecorder }

func (p *receiptPublisher) SubmitChatTask(ctx context.Context, session, text string) (TaskReceipt, error) {
	p.published = true
	return TaskReceipt{Run: 42, Workflow: "development", EventID: "evt-1"}, nil
}

func TestExplicitTaskBeatsDraft(t *testing.T) {
	svc, _ := objTestSvc(t, &fakeApplier{})
	svc.WorkflowAuthoring = &WorkflowAuthoring{}
	pub := &receiptPublisher{}
	svc.AttachChatTaskPublisher(pub)
	mux := http.NewServeMux()
	svc.Register(mux)
	id := createSession(t, svc, "{}")["sessionId"].(string)
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/sessions/"+id+"/messages", strings.NewReader(`{"text":"提交任务 项目修复，参考现有工作流，不要创建新工作流"}`))
	req.SetPathValue("id", id)
	s := svc.sessionForRequest(req)
	s.Workflow = &workflowAuthoringState{}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != 200 || !pub.published || !strings.Contains(rec.Body.String(), `"run":42`) || !strings.Contains(rec.Body.String(), "evt-1") {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if explicitTaskSubmission("只是聊天，提交任务") || explicitTaskSubmission("提交任务，纯聊天") {
		t.Fatal("explicit chat correction ignored")
	}
}
