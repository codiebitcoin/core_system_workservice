package usersys

import (
	"encoding/json"
	"slices"
	"strings"
)

// LDAPSessionPrefix identifies sessions authenticated by a specific LDAP directory.
const LDAPSessionPrefix = "ldap:"

func DirectoryGroup(data []byte, group string) (map[string][]string, bool) {
	entry, ok := singleLDAPEntry(data, "cn", group)
	return entry, ok && len(entry["dn"]) == 1 && entry["dn"][0] != ""
}

// LDAPGroupMember checks the directory's group record and the resolved user's
// distinguished name. Comparing full names keeps unrelated groups apart.
func LDAPGroupMember(userData, groupData []byte, user, group string) bool {
	person, ok := singleLDAPEntry(userData, "uid", user)
	if !ok || len(person["dn"]) != 1 || person["dn"][0] == "" {
		return false
	}
	entry, ok := DirectoryGroup(groupData, group)
	if !ok {
		return false
	}
	has := func(values []string, value string) bool {
		return slices.ContainsFunc(values, func(candidate string) bool { return strings.EqualFold(candidate, value) })
	}
	return has(person["memberof"], entry["dn"][0]) ||
		has(entry["member"], person["dn"][0]) ||
		has(entry["uniquemember"], person["dn"][0]) ||
		has(entry["memberuid"], user)
}

func singleLDAPEntry(data []byte, field, expected string) (map[string][]string, bool) {
	var result struct {
		Entries []map[string][]string `json:"entries"`
	}
	if json.Unmarshal(data, &result) != nil || len(result.Entries) != 1 {
		return nil, false
	}
	entry := result.Entries[0]
	values := entry[field]
	return entry, len(values) == 1 && strings.EqualFold(values[0], expected)
}
