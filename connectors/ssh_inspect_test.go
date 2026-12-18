package connectors

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestInspectWorker(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	c := SSHCLIChannel{User: "svc", Host: "example.invalid", Port: 22, PrivateKey: "fixture", KnownHosts: "fixture"}
	for name, script := range map[string]string{"ssh": "printf 'tmux 3.4\\n'", "python3": `test "$ANSIBLE_SSH_USETTY" = false && test "$ANSIBLE_PIPELINING" = true && echo '{"ping": "pong"}'`} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script+"\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for tool, want := range map[string]string{"ansible": "pong", "tmux": "tmux 3.4"} {
		got, err := c.InspectWorker(context.Background(), tool)
		if err != nil || got != want {
			t.Errorf("inspect %s = %q, %v", tool, got, err)
		}
	}
	if _, err := c.InspectWorker(context.Background(), "shell"); err == nil {
		t.Error("arbitrary command accepted")
	}
}
