package approvaldiff

import (
	"context"
	"os/exec"
	"testing"
)

func TestOriginBaseFollowsDefaultAfterRename(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) {
		c := exec.Command("git", args...)
		c.Dir = dir
		if data, err := c.CombinedOutput(); err != nil {
			t.Fatalf("%v: %v %s", args, err, data)
		}
	}
	git("init", "-q")
	git("-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "-q", "--allow-empty", "-m", "init")
	git("update-ref", "refs/remotes/origin/master", "HEAD")
	check := func(want string) {
		t.Helper()
		if got := OriginBase(context.Background(), dir); got != want {
			t.Fatalf("base %s, want %s", got, want)
		}
	}
	check("origin/master")
	git("update-ref", "refs/remotes/origin/main", "HEAD")
	git("symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/master")
	check("origin/master")
	git("symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	check("origin/main")
	git("update-ref", "refs/remotes/origin/stable", "HEAD")
	git("symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/stable")
	check("origin/stable")
	if ContainsBase("  origin/master-old\n", "origin/master") || !ContainsBase("  origin/master\n", "origin/master") {
		t.Fatal("branch match must be exact")
	}
}
