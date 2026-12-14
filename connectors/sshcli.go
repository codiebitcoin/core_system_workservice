package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// SSHCLIChannel invokes the standard ConnectorOps CLI on a trusted machine.
// The machine starts its own isolated executor and receives credentials only on stdin.
type SSHCLIChannel struct {
	Host       string
	Port       int
	User       string
	Binary     string
	PrivateKey string
	KnownHosts string
}

var (
	sshCLIHost = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]*$`)
	sshCLIUser = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`)
	sshCLIBin  = regexp.MustCompile(`^/[A-Za-z0-9_./-]+$`)
	sshCLIOp   = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)
)

func (c SSHCLIChannel) InvokeWithRuntime(ctx context.Context, op string, payload, runtime json.RawMessage) ([]byte, error) {
	if !sshCLIBin.MatchString(c.Binary) || path.Clean(c.Binary) != c.Binary || !sshCLIOp.MatchString(op) {
		return nil, errors.New("invalid SSH ConnectorOps invocation")
	}
	args, closeIdentity, err := c.sessionArgs()
	if err != nil {
		return nil, err
	}
	defer closeIdentity()
	args = append(args, c.Binary, op, "--payload-file", "-")
	return InvokeCommandRuntime(ctx, "ssh", args, op, payload, runtime)
}

// RunPOSIX sends an authorized bootstrap declaration directly to the remote shell.
func (c SSHCLIChannel) RunPOSIX(ctx context.Context, script string) ([]byte, error) {
	args, closeIdentity, err := c.sessionArgs()
	if err != nil {
		return nil, err
	}
	defer closeIdentity()
	return runRuntimeCommand(ctx, "ssh", append(args, "/bin/sh", "-s"), []byte(script))
}

func (c SSHCLIChannel) sessionArgs() ([]string, func(), error) {
	if (!sshCLIHost.MatchString(c.Host) && net.ParseIP(c.Host) == nil) ||
		!sshCLIUser.MatchString(c.User) || c.Port < 1 || c.Port > 65535 {
		return nil, nil, errors.New("invalid SSH ConnectorOps endpoint")
	}
	if strings.TrimSpace(c.PrivateKey) == "" || strings.TrimSpace(c.KnownHosts) == "" {
		return nil, nil, errors.New("SSH ConnectorOps needs a key and pinned host identities")
	}
	dir, err := os.MkdirTemp("", "connectops-ssh-")
	if err != nil {
		return nil, nil, err
	}
	closeIdentity := func() { _ = os.RemoveAll(dir) }
	keyPath := filepath.Join(dir, "identity")
	hostsPath := filepath.Join(dir, "known_hosts")
	if err := os.WriteFile(keyPath, []byte(c.PrivateKey), 0o600); err != nil {
		closeIdentity()
		return nil, nil, err
	}
	if err := os.WriteFile(hostsPath, []byte(c.KnownHosts), 0o600); err != nil {
		closeIdentity()
		return nil, nil, err
	}
	args := []string{"-F", "/dev/null", "-T",
		"-o", "BatchMode=yes", "-o", "PreferredAuthentications=publickey",
		"-o", "IdentitiesOnly=yes", "-o", "IdentityAgent=none",
		"-o", "StrictHostKeyChecking=yes", "-o", "UpdateHostKeys=no",
		"-o", "GlobalKnownHostsFile=/dev/null", "-o", "UserKnownHostsFile=" + hostsPath,
		"-o", "ConnectTimeout=10", "-o", "ClearAllForwardings=yes",
		"-i", keyPath, "-l", c.User, "-p", strconv.Itoa(c.Port),
		"--", c.Host}
	return args, closeIdentity, nil
}
