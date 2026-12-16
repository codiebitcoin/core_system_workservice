package apiserver

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/usersys"
)

type builtinRootTestSecret map[string]string

func (s builtinRootTestSecret) Resolve(ref string) (string, error) {
	value, ok := s[ref]
	if !ok {
		return "", fmt.Errorf("unknown secret")
	}
	return value, nil
}

func TestBuiltinRootSchemeAuthenticatesOnlyItsConfiguredPassword(t *testing.T) {
	sch := testSchemeRaw(t, `
apiVersion: core/v1
kind: Scheme
metadata: {name: example, scope: builtin}
spec:
  version: core/v1
  kinds:
    - {kind: Scheme, storage: scheme.yaml}
  runtime:
    userSystem:
      portal: {action: create, type: builtin}
      builtinRoot:
        account: root-operator
        agentRef: Agent/builtin/builtinRoot
        roleRef: role/global/admin
        passwordRef: secret:root-password
`)
	h := New(sch, nil, nil, nil, nil, nil, nil, nil, nil,
		WithBuiltinRootSecretResolver(builtinRootTestSecret{"secret:root-password": "example-password"}),
		WithUsers(usersys.New(), newFakeUsersStore(), func(string) usersys.Expectation {
			return usersys.Expectation{Values: [][]string{{"other-password"}}}
		}, nil))
	request := func(method, path, payload string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(payload))
		for _, cookie := range cookies {
			req.AddCookie(cookie)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	if got := request("GET", "/v1/users/me", "").Code; got != http.StatusUnauthorized {
		t.Fatalf("anonymous response = %d", got)
	}
	if got := request("POST", "/v1/users/login", `{"user":"root-operator","cred":"other-password"}`).Code; got != http.StatusUnauthorized {
		t.Fatalf("unrelated credential response = %d", got)
	}
	login := request("POST", "/v1/users/login", `{"user":"root-operator","cred":"example-password"}`)
	if login.Code != http.StatusOK {
		t.Fatalf("configured password response = %d", login.Code)
	}
	me := request("GET", "/v1/users/me", "", login.Result().Cookies()...)
	if me.Code != http.StatusOK || !strings.Contains(me.Body.String(), `"role/global/admin"`) ||
		strings.Contains(me.Body.String(), "example-password") {
		t.Fatalf("account result = %d %s", me.Code, me.Body.String())
	}
}
