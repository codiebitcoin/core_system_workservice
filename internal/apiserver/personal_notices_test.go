package apiserver

import (
	"crypto/sha256"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestPrivateNotices(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CORE_CONSOLE_NOTICE_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%x.json", sha256.Sum256([]byte("a")))), []byte(`[{"id":"1","user":"a","title":"visible"},{"id":"2","user":"b","title":"private"}]`), 0600); err != nil {
		t.Fatal(err)
	}
	items, err := privateNotices(dir, "a")
	if err != nil || len(items) != 1 || items[0].Title != "visible" {
		t.Fatalf("wrong recipient: %v %v", items, err)
	}
	req := httptest.NewRequest("GET", "/v1/inbox/notices?user=a", nil)
	req.Header.Set(SubjectHeader, `{"user":"a"}`)
	w := httptest.NewRecorder()
	personalNotices(w, req)
	if w.Code != 403 {
		t.Fatal("untrusted user header")
	}
	w = httptest.NewRecorder()
	personalNotices(w, withSubjectSource(req, SubjectSourceSession))
	if w.Code != 200 || w.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal(w.Code)
	}
}
