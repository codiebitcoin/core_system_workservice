package apiserver

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/apply"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/docimport"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/docmedia"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/permission"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/repository"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/scheme"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/sessionchat"
	"github.com/friddle-self-recursive-agent/core_system_workservice/secretstore"
)

func TestChatRuntimeDocumentImport(t *testing.T) {
	root, err := scheme.Load([]byte(`apiVersion: core/v1
metadata: {name: test, scope: builtin}
spec:
  version: core/v1
  kinds:
    - {kind: Scheme, storage: core/scheme.yaml}
    - {kind: Provider, storage: global/providers/<name>.yaml}
  scopes:
    - {name: docs, system: company-system}
`))
	if err != nil {
		t.Fatal(err)
	}
	root.EnableDocuments()
	repo, err := repository.OpenSQLite(filepath.Join(t.TempDir(), "docs.db"), root, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	media, err := docmedia.Open(filepath.Join(t.TempDir(), "media"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = media.Close() })
	secrets, err := secretstore.OpenSQLite(filepath.Join(t.TempDir(), "secrets.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = secrets.Close() })
	sealed, err := secretstore.NewDocumentSecrets(secrets, base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if err != nil {
		t.Fatal(err)
	}
	chat := sessionchat.New(t.TempDir(), repo, secrets)
	chat.DocumentImport = &docimport.Service{Documents: repo, Media: media, Secrets: sealed}
	chat.DocumentStaging = t.TempDir()
	perm := permission.NewLoadedSystem()
	engine := &apply.Engine{Perm: perm, Repo: repo, Sch: root}
	api := New(root, repo, engine, nil, nil, nil, nil, nil, nil,
		WithPerm(perm), WithSecrets(secrets), WithAuthToken("test-login"), WithSessionChat(chat), WithDocumentMedia(media),
		WithRevContent(repo), WithDocHistory(repo), WithAssetRoots([]string{filepath.Dir(chat.DocumentStaging)}))
	call := func(method, target, contentType string, body io.Reader, authorized bool, code int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, target, body)
		req.Header.Set("Content-Type", contentType)
		if authorized {
			req.Header.Set("Authorization", "Bearer test-login")
		}
		response := httptest.NewRecorder()
		api.ServeHTTP(response, req)
		if response.Code != code {
			t.Fatalf("%s %s status=%d, want %d: %s", method, target, response.Code, code, response.Body)
		}
		return response
	}
	resp := call("POST", "/v1/chat/sessions", "application/json", strings.NewReader(`{"scope":"docs"}`), true, http.StatusOK)
	var chatResult struct {
		SessionID string `json:"sessionId"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &chatResult); err != nil || chatResult.SessionID == "" {
		t.Fatalf("could not create chat: %s", resp.Body)
	}
	var archive bytes.Buffer
	z := zip.NewWriter(&archive)
	for name, content := range map[string]string{
		"首页/index.html": `<html><head><title>操作手册</title></head><body><h1>操作手册</h1><table><tr><th>机器名</th><th>SSH地址</th></tr><tr><td>worker-a</td><td>192.0.2.27</td></tr></table><table><tr><th>集群</th><th>K8s版本</th><th>节点</th></tr><tr><td>lab-cluster</td><td>v1.33</td><td>worker-a</td></tr></table><img src="%E9%99%84%E4%BB%B6/picture.png"><a href="../配置.txt">配置</a></body></html>`,
		"配置.txt":        "password=fixture-secret",
	} {
		entry, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(entry, content)
	}
	part, err := z.Create("首页/附件/picture.png")
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(part, image.NewNRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	send := func(text, key string) {
		t.Helper()
		var form bytes.Buffer
		writer := multipart.NewWriter(&form)
		_ = writer.WriteField("text", text)
		_ = writer.WriteField("requestId", key)
		file, err := writer.CreateFormFile("files", "documents.zip")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = file.Write(archive.Bytes())
		_ = writer.Close()
		call("POST", "/v1/chat/sessions/"+chatResult.SessionID+"/messages", writer.FormDataContentType(), &form, true, http.StatusOK)
	}
	send("", "stage")
	call("POST", "/v1/chat/sessions/"+chatResult.SessionID+"/messages", "application/json",
		strings.NewReader(`{"text":"把附件导入文档库"}`), true, http.StatusOK)
	send("把附件导入文档库", "retry")

	list := call("GET", "/v1/objects/Doc?scope=docs", "", nil, true, http.StatusOK)
	var index struct {
		Objects []struct{ Name string }
	}
	if err := json.Unmarshal(list.Body.Bytes(), &index); err != nil || len(index.Objects) != 3 {
		transcript := call("GET", "/v1/chat/sessions/"+chatResult.SessionID, "", nil, true, http.StatusOK)
		t.Fatalf("want three stable documents, including the catalog: %s, transcript: %s", list.Body, transcript.Body)
	}
	if err := secrets.Set("integration/key", "fixture-value"); err != nil {
		t.Fatal(err)
	}
	credentials := call("GET", "/v1/secrets", "", nil, true, http.StatusOK)
	var visible struct {
		Count   int
		Secrets []struct{ Name string }
	}
	if err := json.Unmarshal(credentials.Body.Bytes(), &visible); err != nil || visible.Count != 1 ||
		len(visible.Secrets) != 1 || visible.Secrets[0].Name != "integration/key" {
		t.Errorf("expected only the managed credential, count=%d, err=%v", visible.Count, err)
	}
	var mediaURL, secretRef string
	for _, entry := range index.Objects {
		documentURL := "/v1/objects/Doc/" + entry.Name + "?scope=docs"
		body := call("GET", documentURL, "", nil, true, http.StatusOK).Body.String()
		if strings.Contains(body, "fixture-secret") {
			t.Fatal("raw credential leaked into the document")
		}
		if start := strings.Index(body, "secret:document/"); start >= 0 {
			secretRef = body[start : start+len("secret:document/")+64]
		}
		if start := strings.Index(body, "(media:"); start >= 0 {
			id := body[start+len("(media:") : start+len("(media:")+64]
			mediaURL = "/v1/objects/Doc/" + entry.Name + "/media/" + id
		}
		call("GET", documentURL, "", nil, false, http.StatusUnauthorized)
		history := call("GET", "/v1/doc-history/Doc/"+entry.Name+"?scope=docs", "", nil, true, http.StatusOK)
		if !strings.Contains(history.Body.String(), `"count":1`) {
			t.Fatalf("retry created a second version: %s", history.Body)
		}
	}
	if value, err := sealed.Resolve(secretRef, "docs", true); err != nil || value != "password=fixture-secret" {
		t.Fatal("the imported document must retain a working, scoped credential reference")
	}
	providers := call("GET", "/v1/objects/Provider?scope=docs", "", nil, true, http.StatusOK)
	var assets struct{ Objects []struct{ Name string } }
	if err := json.Unmarshal(providers.Body.Bytes(), &assets); err != nil || len(assets.Objects) != 2 {
		t.Fatalf("machine and Kubernetes inventory not materialized: %s", providers.Body)
	}
	var machine, cluster string
	for _, entry := range assets.Objects {
		got := call("GET", "/v1/objects/Provider/"+entry.Name+"?scope=docs", "", nil, true, http.StatusOK)
		if strings.Contains(got.Body.String(), "type: machine") {
			machine = "Provider/docs/" + entry.Name
		} else {
			cluster = got.Body.String()
		}
	}
	if machine == "" || !strings.Contains(cluster, machine) {
		t.Fatal("Kubernetes Provider did not reference the named machine")
	}
	if mediaURL == "" {
		t.Fatal("expected document to reference the imported image")
	}
	call("GET", mediaURL+"?scope=docs", "", nil, true, http.StatusNotFound)
	call("GET", mediaURL+"?scope=docs&review=1", "", nil, true, http.StatusOK)
	call("POST", mediaURL+"/review?scope=docs", "", nil, true, http.StatusNoContent)
	call("GET", mediaURL+"?scope=docs", "", nil, true, http.StatusOK)
	call("GET", mediaURL+"?scope=wrong", "", nil, true, http.StatusNotFound)
	call("GET", mediaURL+"?scope=docs", "", nil, false, http.StatusUnauthorized)
	transcript := call("GET", "/v1/chat/sessions/"+chatResult.SessionID, "", nil, true, http.StatusOK)
	if strings.Contains(transcript.Body.String(), "fixture-secret") || !strings.Contains(transcript.Body.String(), "已导入") {
		t.Fatalf("unexpected transcript: %s", transcript.Body)
	}
}
