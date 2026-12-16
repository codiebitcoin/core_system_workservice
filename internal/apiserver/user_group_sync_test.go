package apiserver

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/permission"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/repository"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/usersys"
)

func TestDirectoryGroupsReconcileMembershipWithoutTakingLocalBindings(t *testing.T) {
	const id = "710af6b9-4106-4854-b10f-3858a872c331"
	const source = "ldap:directory"
	var imported *repository.Object
	local := &repository.Object{Name: "operators", Content: []byte("spec: {roles: [admin]}")}
	save := func(obj *repository.Object) (string, error) {
		if imported == nil {
			imported = obj
			imported.ResourceVersion = 1
			return "create", nil
		}
		if obj.ResourceVersion != imported.ResourceVersion {
			t.Fatal("missing resource version on directory update")
		}
		imported = obj
		imported.ResourceVersion++
		return "update", nil
	}
	group := usersys.DirectoryGroupSnapshot{ID: id, Source: source, Name: local.Name,
		Members: []usersys.DirectoryGroupMember{{Name: "alice", ID: id}}}
	sync := func(rows []usersys.DirectoryGroupSnapshot) directorySyncResult {
		t.Helper()
		result, err := syncDirectoryGroups(rows, []*repository.Object{local, imported}, "ldap", source, save)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	if created := sync([]usersys.DirectoryGroupSnapshot{group}); created.Created != 1 || imported.Name != "ldap-"+id {
		t.Fatalf("expected a separate directory group: %+v", created)
	}
	var err error
	imported.Content, err = replaceRoleBindings(imported.Content, roleBindings{Roles: []string{permission.DefaultAdmin}}, false)
	if err != nil {
		t.Fatal(err)
	}
	group.Name = "renamed"
	if updated := sync([]usersys.DirectoryGroupSnapshot{group}); updated.Updated != 1 || imported.Name != "ldap-"+id {
		t.Fatalf("renaming did not preserve the directory binding: %+v", updated)
	}
	if repeat := sync([]usersys.DirectoryGroupSnapshot{group}); repeat.Unchanged != 1 {
		t.Fatalf("expected an idempotent repeat: %+v", repeat)
	}
	if removed := sync(nil); removed.Updated != 1 {
		t.Fatalf("expected missing upstream group membership to be cleared: %+v", removed)
	}
	perm := &permission.System{}
	if err := perm.LoadObjects([]permission.ObjectDoc{{Kind: "Group", Name: imported.Name, Content: imported.Content}}); err != nil {
		t.Fatal(err)
	}
	synced := perm.Snapshot().Groups[imported.Name]
	if !synced.Directory.Missing || len(synced.Directory.Members) != 0 || len(synced.Roles) != 1 ||
		synced.Roles[0] != permission.DefaultAdmin || !strings.Contains(string(local.Content), "roles: [admin]") {
		t.Fatalf("unexpected state after applying source removal: %+v", synced)
	}
}

func TestLDAPGroupSearchUsesDirectoryIdentities(t *testing.T) {
	read := func(_ context.Context, _, op, _ string) ([]byte, error) {
		if op == "group-search" {
			return []byte(`{"entries":[{"cn":["Alias for operators","ops"],"dn":["cn=ops,ou=groups,dc=test"],
				"entryuuid":["710af6b9-4106-4854-b10f-3858a872c331"],"member":["uid=a,ou=users,dc=test"],
				"uniquemember":["uid=c,ou=users,dc=test"],"memberuid":["d","not-in-directory"]}]}`), nil
		}
		return []byte(`{"entries":[
		  {"uid":["a"],"dn":["uid=a,ou=users,dc=test"],"entryuuid":["710af6b9-4106-4854-b10f-3858a872c332"]},
		  {"uid":["b"],"dn":["uid=b,ou=users,dc=test"],"memberof":["cn=ops,ou=groups,dc=test"]},
		  {"uid":["c"],"dn":["uid=c,ou=users,dc=test"]},
		  {"uid":["d"],"dn":["uid=d,ou=users,dc=test"]}]}`), nil
	}
	groups, err := readLDAPGroups(context.Background(), read, "connectops-ldap", "ldap:directory")
	if err != nil || len(groups) != 1 {
		t.Fatalf("group search failed: %v, %v", groups, err)
	}
	if groups[0].Name != "ops" {
		t.Fatalf("CN aliases displaced the RDN name: %q", groups[0].Name)
	}
	if members := groups[0].Members; len(members) != 4 || members[0].Name != "a" || members[0].ID == "" ||
		members[1].Name != "b" || members[2].Name != "c" || members[3].Name != "d" {
		t.Fatalf("unexpected memberships: %v", members)
	}
}

func TestGroupSyncRequiresAuthenticatedAdmin(t *testing.T) {
	handler := New(testScheme(t), nil, nil, nil, nil, nil, nil, nil, nil, WithAuthToken("test"))
	req := httptest.NewRequest(http.MethodPost, "/v1/user-system/directory/groups/sync", nil)
	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, req)
	if resp.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated group sync: %d, %s", resp.Code, resp.Body.String())
	}
}

func TestSyncedSSOGroupRequiresMatchingDirectoryIdentity(t *testing.T) {
	const uid = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	cfg := &usersys.AuthentikConfig{Issuer: "https://auth.example.test/application/o/fio/"}
	sch := testSchemeRaw(t, strings.Replace(fixture, "spec:\n", `spec:
  runtime:
    userSystem:
      portal: { action: attach, type: sso }
      ssoGroupTokenRef: "secret:authentik-groups"
`, 1))
	obj, err := directoryGroupObject(nil, "operators", usersys.DirectoryGroupSnapshot{
		Source: cfg.DirectorySource(), ID: "710af6b9-4106-4854-b10f-3858a872c331", Name: "Operators",
		Members: []usersys.DirectoryGroupMember{{Name: "alice", ID: uid}},
	})
	if err != nil {
		t.Fatal(err)
	}
	obj.Content, err = replaceRoleBindings(obj.Content, roleBindings{Roles: []string{permission.DefaultAdmin}}, false)
	if err != nil {
		t.Fatal(err)
	}
	perm := &permission.System{}
	if err := perm.LoadObjects([]permission.ObjectDoc{{Kind: "Group", Content: obj.Content}}); err != nil {
		t.Fatal(err)
	}
	d := &deps{sch: sch, o: &options{perm: perm, authnCfg: func() (*usersys.AuthentikConfig, error) { return cfg, nil }}}
	session := &usersys.LoginSession{User: "user/global/alice", AuthSource: cfg.DirectorySource() + "/" + uid,
		Groups: []string{"Operators"}}
	if roles := d.directoryGroupRoles(context.Background(), session); len(roles) != 1 || roles[0] != permission.DefaultAdmin {
		t.Fatalf("verified member did not obtain the group role: %v", roles)
	}
	session.AuthSource = cfg.DirectorySource() + "/different-identity"
	if roles := d.directoryGroupRoles(context.Background(), session); len(roles) != 0 {
		t.Fatalf("a same-named account obtained the directory group role: %v", roles)
	}
	if roles := perm.ResolvedRoles(permission.Subject{User: session.User, Groups: []string{"group/global/operators"}}); len(roles) != 0 {
		t.Fatalf("ordinary group references must not bypass directory membership: %v", roles)
	}
}
