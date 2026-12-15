package usersys

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/scheme"
)

const SSODirectoryPrefix = "authentik:"

type DirectoryGroupMember struct {
	Name string `yaml:"name"`
	ID   string `yaml:"id,omitempty"`
}

// DirectoryGroupSnapshot holds the direct memberships read from one identity source.
type DirectoryGroupSnapshot struct {
	Source  string                 `yaml:"source"`
	ID      string                 `yaml:"id"`
	Name    string                 `yaml:"name"`
	Missing bool                   `yaml:"missing,omitempty"`
	Members []DirectoryGroupMember `yaml:"members"`
}

func (g DirectoryGroupSnapshot) Contains(name, id string) bool {
	return !g.Missing && slices.ContainsFunc(g.Members, func(member DirectoryGroupMember) bool {
		return member.Name == name && member.ID == id
	})
}

func LDAPDirectorySource(settings scheme.UserSystem) string {
	ldap := settings.LDAP
	ldap.AdminGroup = ""
	raw, _ := json.Marshal(struct {
		Connector string
		LDAP      scheme.UserSystemLDAP
	}{settings.Portal.Connector, ldap})
	return directorySource(LDAPSessionPrefix, string(raw))
}

func (c AuthentikConfig) DirectorySource() string {
	return directorySource(SSODirectoryPrefix, authBase(strings.TrimSpace(c.Issuer)))
}

func directorySource(prefix, identity string) string {
	return fmt.Sprintf("%s%x", prefix, sha256.Sum256([]byte(identity)))
}
