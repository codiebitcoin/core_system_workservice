package setup

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestProjectGuideStartsWithoutSavedState(t *testing.T) {
	guide := &ProjectGuide{Path: filepath.Join(t.TempDir(), "project-guide.json"), Init: true, Setup: &Service{}}
	response := httptest.NewRecorder()
	guide.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/v1/chat/guide", nil))
	var state guideState
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &state) != nil || state.Mode != "guide" || state.Stage != "channel" {
		t.Fatalf("first visit should offer channel setup: %d %s", response.Code, response.Body)
	}
}
