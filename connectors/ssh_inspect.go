package connectors

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// InspectWorker permits two fixed diagnostics. No playbooks, shell input,
// tmux user sessions or task parameters are accepted from a workflow.
func (c SSHCLIChannel) InspectWorker(ctx context.Context, tool string) (string, error) {
	switch tool {
	case "tmux":
		raw, err := c.RunPOSIX(ctx, "set -eu\ntmux -V\n")
		if err == nil && regexp.MustCompile(`^tmux [0-9]+\.[0-9]+[a-z]?\n?$`).Match(raw) {
			return strings.TrimSpace(string(raw)), nil
		}
	case "ansible":
		args, done, err := c.sessionArgs()
		if err != nil {
			return "", err
		}
		defer done()
		// Reuse the channel's pinned identity files, with multiplexing disabled.
		var key, hosts string
		for i, arg := range args {
			if arg == "-i" && i+1 < len(args) {
				key = args[i+1]
			}
			if h, ok := strings.CutPrefix(arg, "UserKnownHostsFile="); ok {
				hosts = h
			}
		}
		if key == "" || hosts == "" {
			return "", errors.New("SSH identity unavailable")
		}
		dir := filepath.Dir(key)
		cmd := exec.CommandContext(ctx, "python3", "-m", "ansible.cli.adhoc", "all", "-i", c.Host+",", "-u", c.User, "-m", "ansible.builtin.ping", "--private-key", key, "-e", "ansible_port="+strconv.Itoa(c.Port), "-e", "ansible_python_interpreter=/usr/bin/python3", "--timeout", "12")
		cmd.Dir = dir
		cmd.Env = []string{"HOME=" + dir, "PATH=" + os.Getenv("PATH"), "PYTHONPATH=/opt/cored/ansible", "LC_ALL=C.UTF-8", "ANSIBLE_SSH_USETTY=false", "ANSIBLE_PIPELINING=true", "ANSIBLE_HOST_KEY_CHECKING=True", "ANSIBLE_SSH_ARGS=-F /dev/null -o ControlMaster=no -o IdentityAgent=none -o BatchMode=yes -o IdentitiesOnly=yes -o ClearAllForwardings=yes -o StrictHostKeyChecking=yes -o GlobalKnownHostsFile=/dev/null -o UserKnownHostsFile=" + hosts}
		raw, err := cmd.Output()
		if err == nil && bytes.Contains(raw, []byte(`"ping": "pong"`)) {
			return "pong", nil
		}
	}
	return "", errors.New("worker diagnostic failed")
}
