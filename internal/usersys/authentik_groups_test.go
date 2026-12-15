package usersys

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestAuthentikDirectoryReadsAllGroupsAndActiveMembers(t *testing.T) {
	const uid = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer api-token" || r.URL.Query().Get("include_users") != "true" {
			t.Error("API request omitted authorization or memberships")
		}
		switch r.URL.Query().Get("page") {
		case "1":
			_, _ = io.WriteString(w, `{"pagination":{"current":1,"count":2,"next":2},"results":[
				{"pk":"710af6b9-4106-4854-b10f-3858a872c331","name":"operators","users_obj":[
					{"username":"alice","uid":"`+uid+`","is_active":true},
					{"username":"retired","is_active":false}
				]}]}`)
		case "2":
			_, _ = io.WriteString(w, `{"pagination":{"current":2,"count":2,"next":0},"results":[
				{"pk":"710af6b9-4106-4854-b10f-3858a872c332","name":"other","users_obj":[]}]}`)
		default:
			http.Error(w, "unexpected page", http.StatusBadRequest)
		}
	}))
	defer server.Close()
	endpoint, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	groups, err := readAuthentikDirectory(context.Background(), server.Client(), *endpoint, "api-token", "authentik:directory")
	if err != nil || len(groups) != 2 {
		t.Fatalf("unexpected Authentik group pages: %+v, %v", groups, err)
	}
	if len(groups[0].Members) != 1 || !groups[0].Contains("alice", uid) || len(groups[1].Members) != 0 {
		t.Fatalf("unexpected Authentik membership: %+v", groups)
	}
}
