package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/permission"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/scheme"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/usersys"
)

// AuthSource records the verified directory in the session. A later directory
// change cannot transfer an old login's authority to the new directory.
func (b *connectorAuthBridge) AuthSource(ctx context.Context, connector, op, user, password string) (string, error) {
	settings, _, active := b.ldapScheme(connector)
	if err := b.Auth(ctx, connector, op, user, password); err != nil {
		return "", err
	}
	if !active || op != "user-auth" {
		return "", nil
	}
	current, _, active := b.ldapScheme(connector)
	source := ldapSessionSource(settings)
	if !active || ldapSessionSource(current) != source {
		return "", fmt.Errorf("LDAP 目录已切换，请重新登录")
	}
	return source, nil
}

func ldapSessionSource(settings scheme.UserSystem) string {
	ldap := settings.LDAP
	ldap.AdminGroup = ""
	raw, _ := json.Marshal(struct {
		Connector string
		LDAP      scheme.UserSystemLDAP
	}{settings.Portal.Connector, ldap})
	return fmt.Sprintf("%s%x", usersys.LDAPSessionPrefix, sha256.Sum256(raw))
}

func (b *connectorAuthBridge) LDAPAdminGroupExists(ctx context.Context, settings scheme.UserSystemLDAP, group string) bool {
	ctx, cancel := context.WithTimeout(ctx, connectorAuthTimeout)
	defer cancel()
	raw, err := b.invokeLDAP(ctx, settings, "group-get", map[string]any{"group": group})
	_, ok := usersys.DirectoryGroup(raw, group)
	return err == nil && ok
}

func (b *connectorAuthBridge) LDAPRoles(ctx context.Context, sess *usersys.LoginSession) []string {
	if b.scheme == nil || sess == nil || !strings.HasPrefix(sess.AuthSource, usersys.LDAPSessionPrefix) {
		return nil
	}
	settings, _ := b.scheme.UserSystem()
	group, connector := settings.LDAP.AdminGroup, settings.Portal.Connector
	if settings.Portal.Type != "ldap" || group == "" || sess.AuthSource != ldapSessionSource(settings) {
		return nil
	}
	user := sess.User[strings.LastIndexByte(sess.User, '/')+1:]
	ctx, cancel := context.WithTimeout(ctx, connectorAuthTimeout)
	defer cancel()
	directoryGroup, err := b.ReadDirectory(ctx, connector, "group-get", group)
	if err != nil {
		return nil
	}
	person, err := b.ReadDirectory(ctx, connector, "user-get", user)
	if err != nil || !usersys.LDAPGroupMember(person, directoryGroup, user, group) {
		return nil
	}
	current, _ := b.scheme.UserSystem()
	if current.Portal.Type != "ldap" || current.LDAP.AdminGroup != group || ldapSessionSource(current) != sess.AuthSource {
		return nil
	}
	return []string{permission.DefaultAdmin}
}
