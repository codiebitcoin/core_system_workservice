package apiserver

import (
	"testing"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/repository"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/usersys"
	"gopkg.in/yaml.v3"
)

func TestDirectorySyncPreservesLocalAuthorization(t *testing.T) {
	const id = "710af6b9-4106-4854-b10f-3858a872c331"
	const other = "710af6b9-4106-4854-b10f-3858a872c332"
	const connector = "connectops-ldap"
	var user *repository.Object
	save := func(obj *repository.Object) (string, error) {
		action := "create"
		if user != nil {
			if obj.ResourceVersion != user.ResourceVersion {
				t.Fatal("directory update ignored the current resource version")
			}
			action = "update"
		}
		user = obj
		user.ResourceVersion++
		return action, nil
	}
	entry := func(uid, uuid, display string) []map[string][]string {
		return []map[string][]string{{"uid": {uid}, "entryuuid": {uuid}, "displayname": {display}}}
	}
	first := syncDirectoryUsers(entry("alice", id, "Alice"), nil, connector, save)
	if first.Created != 1 || user.Name != "alice" {
		t.Fatalf("unexpected first sync: %+v", first)
	}
	if source, err := usersys.ReadDirectoryIdentity(user.Content); err != nil || source == nil ||
		source.EntryUUID != id || source.Connector != connector {
		t.Fatalf("the source identity was not recorded: %+v, %v", source, err)
	}
	user.Content, _ = replaceRoleBindings(user.Content, roleBindings{
		Roles: []string{"role/global/reviewer"}, Groups: []string{"group/global/operators"},
	}, true)
	second := syncDirectoryUsers(entry("alice", id, "Alice Updated"), []*repository.Object{user}, connector, save)
	if second.Updated != 1 {
		t.Fatalf("unexpected profile refresh: %+v", second)
	}
	var doc struct {
		Spec struct {
			Display string
			Roles   []string
			Groups  []string
			Auth    struct {
				TokenRefs []string `yaml:"tokenRefs"`
			}
		}
	}
	if err := yaml.Unmarshal(user.Content, &doc); err != nil || doc.Spec.Display != "Alice Updated" ||
		len(doc.Spec.Roles) != 1 || doc.Spec.Roles[0] != "role/global/reviewer" ||
		len(doc.Spec.Groups) != 1 || doc.Spec.Groups[0] != "group/global/operators" ||
		len(doc.Spec.Auth.TokenRefs) != 1 || doc.Spec.Auth.TokenRefs[0] != "connector:connectops-ldap:user-auth" {
		t.Fatalf("sync changed local authorization: %+v, %v", doc, err)
	}
	repeat := syncDirectoryUsers(entry("alice", id, "Alice Updated"), []*repository.Object{user}, connector, save)
	if repeat.Unchanged != 1 || repeat.Updated != 0 {
		t.Fatalf("repeat sync was not idempotent: %+v", repeat)
	}
	for _, contender := range [][]map[string][]string{
		entry("alice", other, "Different Alice"), entry("alice-renamed", id, "Alice"),
	} {
		rejected := syncDirectoryUsers(contender, []*repository.Object{user}, connector, save)
		if len(rejected.Skipped) != 1 || rejected.Created+rejected.Updated != 0 {
			t.Fatalf("sync moved a local identity: %+v", rejected)
		}
	}
}
