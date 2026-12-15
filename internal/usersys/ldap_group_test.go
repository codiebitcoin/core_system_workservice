package usersys

import "testing"

func TestLDAPAdminMembershipMatchesFullDirectoryIdentity(t *testing.T) {
	const group = `{"entries":[{"cn":["operators"],"dn":["cn=operators,ou=groups,dc=example"],"member":["uid=alice,ou=users,dc=example"]}]}`
	const members = `{"entries":[{"uid":["alice"],"dn":["uid=alice,ou=users,dc=example"]}]}`
	const otherOU = `{"entries":[{"uid":["alice"],"dn":["uid=alice,ou=temporary,dc=example"],"memberof":["cn=operators,ou=unrelated,dc=example"]}]}`
	const duplicated = `{"entries":[{"cn":["operators"],"dn":["cn=operators,ou=a,dc=example"]},{"cn":["operators"],"dn":["cn=operators,ou=b,dc=example"]}]}`
	if !LDAPGroupMember([]byte(members), []byte(group), "alice", "operators") {
		t.Fatal("LDAP group member did not match")
	}
	if LDAPGroupMember([]byte(otherOU), []byte(group), "alice", "operators") {
		t.Fatal("a matching name in another OU granted access")
	}
	if _, ok := DirectoryGroup([]byte(duplicated), "operators"); ok {
		t.Fatal("ambiguous LDAP group passed admission")
	}
}
