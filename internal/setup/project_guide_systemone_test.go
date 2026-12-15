package setup

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestProjectGuideOpensWithoutSystemOneConfiguration(t *testing.T) {
	guide := &ProjectGuide{Path: filepath.Join(t.TempDir(), "project-guide.json"), Init: true, Setup: &Service{}}
	response := httptest.NewRecorder()
	guide.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/v1/chat/guide", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("new guide returned %d: %s", response.Code, response.Body.String())
	}
	var state guideState
	if err := json.Unmarshal(response.Body.Bytes(), &state); err != nil || state.Stage != "channel" || state.SystemOneConfigured {
		t.Fatalf("unexpected new guide state: %s", response.Body.String())
	}
	if strings.Contains(response.Body.String(), "apiKey") {
		t.Fatal("guide response includes a credential field")
	}
}
