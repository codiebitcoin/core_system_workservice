package sessionchat

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestAttachmentMessagePersistsAndServesSafePreviews(t *testing.T) {
	var conversions atomic.Int32
	worker := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conversions.Add(1)
		if r.Method != "POST" || r.URL.Path != "/forms/libreoffice/convert" {
			t.Errorf("unexpected op %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		part, _, err := r.FormFile("files")
		if err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		defer part.Close()
		buf, _ := io.ReadAll(part)
		if string(buf) != "office fixture" {
			t.Errorf("unexpected office input %q", buf)
		}
		_, _ = io.WriteString(w, "%PDF-1.7\n")
	}))
	defer worker.Close()
	ops, err := NewLibreOfficePreviewOps(worker.URL)
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	start := func() http.Handler {
		s := New(dir, nil, nil)
		s.AttachmentOps = append(s.AttachmentOps, ops)
		mux := http.NewServeMux()
		s.Register(mux)
		return mux
	}
	request := func(handler http.Handler, method, path, contentType string, data io.Reader) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, data)
		req.Header.Set("Content-Type", contentType)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		return w
	}
	create := func(handler http.Handler) string {
		t.Helper()
		w := request(handler, "POST", "/v1/chat/sessions", "application/json", strings.NewReader("{}"))
		var reply struct{ SessionID string }
		if err := json.Unmarshal(w.Body.Bytes(), &reply); err != nil || reply.SessionID == "" {
			t.Fatalf("session create failed: %d %s", w.Code, w.Body.String())
		}
		return reply.SessionID
	}
	handler := start()
	sessionID := create(handler)
	path := "/v1/chat/sessions/" + sessionID
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	_ = form.WriteField("requestId", "attachment-test-request")
	for _, file := range []struct{ name, payload string }{
		{"测试.html", "<script>window.notASafePreview=1</script>"},
		{"report.docx", "office fixture"},
	} {
		part, err := form.CreateFormFile("files", file.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(part, file.payload); err != nil {
			t.Fatal(err)
		}
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		w := request(handler, "POST", path+"/messages", form.FormDataContentType(), bytes.NewReader(body.Bytes()))
		if w.Code != 200 {
			t.Fatalf("send failed %d %s", w.Code, w.Body.String())
		}
	}
	handler = start()
	w := request(handler, "GET", path, "", nil)
	var transcript struct {
		Events []struct {
			Data struct{ Attachments []Attachment }
		}
	}
	if err := json.Unmarshal(w.Body.Bytes(), &transcript); err != nil || len(transcript.Events) != 1 {
		t.Fatalf("transcript after retry and restart: %d %s", w.Code, w.Body.String())
	}
	files := transcript.Events[0].Data.Attachments
	if len(files) != 2 || files[0].Preview != "html" || files[1].Preview != "office" {
		t.Fatalf("unexpected attachment metadata: %+v", files)
	}
	w = request(handler, "GET", files[0].PreviewURL, "", nil)
	if w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") ||
		!strings.HasPrefix(w.Header().Get("Content-Security-Policy"), "sandbox;") ||
		w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("HTML preview was not sandboxed: %d %v", w.Code, w.Header())
	}
	w = request(handler, "GET", files[0].URL, "", nil)
	if w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("original file cannot be downloaded: %d %v", w.Code, w.Header())
	}
	req := httptest.NewRequest("GET", files[0].PreviewURL, nil)
	req.Header.Set("Range", "bytes=0-3")
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != 206 || w.Body.String() != "<scr" {
		t.Fatalf("unexpected range response: %d %s", w.Code, w.Body.String())
	}
	for range 2 {
		w := request(handler, "GET", files[1].PreviewURL, "", nil)
		if w.Code != 200 || w.Header().Get("Content-Type") != "application/pdf" {
			t.Fatalf("Office preview returned %d %s", w.Code, w.Body.String())
		}
	}
	if conversions.Load() != 1 {
		t.Fatalf("preview was converted %d times", conversions.Load())
	}
	other := create(handler)
	foreign := strings.Replace(files[1].URL, sessionID, other, 1)
	if w := request(handler, "GET", foreign, "", nil); w.Code != 404 {
		t.Fatalf("attachment was served under a different session: %d", w.Code)
	}
}
