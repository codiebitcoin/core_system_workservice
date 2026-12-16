package feishu

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDirectoryMemberAdd(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /open-apis/auth/v3/tenant_access_token/internal", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"code":0,"tenant_access_token":"test-token","expire":3600}`))
	})
	mux.HandleFunc("POST /open-apis/contact/v3/group/test-group/member/add", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" {
			t.Error("missing tenant token")
		}
		input := map[string]string{}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			t.Error(err)
		}
		if input["member_id"] != "test-user" || input["member_type"] != "user" || input["member_id_type"] != "user_id" {
			t.Errorf("unexpected request: %v", input)
		}
		_, _ = w.Write([]byte(`{"code":0}`))
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	c := NewClient("test-app", "test-secret")
	c.BaseURL, c.HTTP = server.URL, server.Client()
	res, err := c.directory(context.Background(), "directory-member-add", []byte(`{"groupId":"test-group","userId":"test-user"}`))
	if err != nil || string(res) != `{"ok":true}` {
		t.Fatalf("directory reply=%s error=%v", res, err)
	}
}
