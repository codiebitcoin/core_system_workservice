package apiserver

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/usersys"
)

type workbenchDirectory struct{ calls int }

func (d *workbenchDirectory) Auth(_ context.Context, connector, op, user, password string) error {
	d.calls++
	if connector == "connectops-ldap" && op == "user-auth" && user == "demo" && password == "directory-test" {
		return nil
	}
	return usersys.ErrUnauthorized
}

func TestLDAPPortalOnlyAcceptsConfiguredDirectory(t *testing.T) {
	directory := &workbenchDirectory{}
	ledger := usersys.New(usersys.WithConnectorAuth(directory))
	var changeCalls int
	handler := New(testScheme(t), nil, nil, nil, nil, nil, nil, nil, nil,
		WithAuthToken("service-test"),
		WithUsers(ledger, newFakeUsersStore(), func(string) usersys.Expectation {
			return usersys.Expectation{
				Values: [][]string{{"local-test"}},
				ConnectorRefs: []string{
					"connector:other-directory:user-auth", "connector:connectops-ldap:user-auth",
				},
			}
		}, nil),
		WithUserPortal(func(context.Context) (usersys.Portal, error) {
			return usersys.Portal{Action: "attach", Type: "ldap", Connector: "connectops-ldap"}, nil
		}, func(_ context.Context, connector, user, current, next string) error {
			changeCalls++
			if connector != "connectops-ldap" || user != "demo" || current != "directory-test" || next != "next-test" {
				t.Fatal("wrong LDAP password-change binding")
			}
			return nil
		}),
	)
	request := func(method, path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if cookie != nil {
			req.AddCookie(cookie)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	if rec := request("GET", "/v1/auth/login-url", "", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("SSO must be disabled, got %d", rec.Code)
	}
	for _, denied := range []string{"service-test", "local-test"} {
		rec := request("POST", "/v1/users/login", `{"user":"demo","cred":"`+denied+`"}`, nil)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("non-LDAP credentials got %d", rec.Code)
		}
	}
	rec := request("POST", "/v1/users/login", `{"user":"demo","cred":"directory-test"}`, nil)
	if rec.Code != http.StatusOK || directory.calls != 3 {
		t.Fatalf("LDAP status=%d, connector calls=%d", rec.Code, directory.calls)
	}
	cookie := rec.Result().Cookies()[0]
	rec = request("GET", "/v1/user-system/credentials", "", cookie)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"canChangePassword":true`) ||
		!strings.Contains(rec.Body.String(), `"canRotateToken":false`) {
		t.Fatalf("unexpected capabilities status=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = request("GET", "/v1/user-system/credentials?user=other", "", cookie)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("another user's credential inspection got %d", rec.Code)
	}
	rec = request("POST", "/v1/users/password", `{"current":"directory-test","new":"next-test"}`, cookie)
	if rec.Code != http.StatusOK || changeCalls != 1 || !strings.Contains(rec.Body.String(), `"sessionsRevoked":true`) {
		t.Fatalf("self-service change status=%d calls=%d body=%s", rec.Code, changeCalls, rec.Body.String())
	}
	if _, active := ledger.Touch(cookie.Value, time.Now()); active {
		t.Fatal("session survived LDAP password change")
	}
}
