package repository

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path"
	"strings"
)

// CommittedRevision pins the Git view for consumers that activate runtime
// behavior from a complete revision. A new, empty repository has no revision.
func (r *GitRepo) CommittedRevision(ctx context.Context) (string, error) {
	head, err := r.git(ctx, "rev-parse", "--verify", "-q", "HEAD")
	var exit *exec.ExitError
	if ctx.Err() == nil && errors.As(err, &exit) && exit.ExitCode() == 1 {
		return "", nil
	}
	return head, err
}

// ListRevision reads only committed blobs at revision using the same storage
// templates as List. The regular repository read faces retain their semantics.
func (r *GitRepo) ListRevision(ctx context.Context, revision, kind, scope string) ([]*Object, error) {
	if revision == "" {
		return nil, nil
	}
	k, err := r.sch.Lookup(kind)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNotRegistered, err)
	}
	patterns, err := storagePatterns(k, scope, "", false)
	if err != nil {
		return nil, err
	}
	tree, _, err := r.gitRaw(ctx, "ls-tree", "-r", "--name-only", "-z", revision)
	if err != nil {
		return nil, err
	}
	var result []*Object
	for name := range strings.SplitSeq(tree, "\x00") {
		for _, pattern := range patterns {
			if matched, _ := path.Match(pattern, name); !matched {
				continue
			}
			content, _, err := r.gitRaw(ctx, "show", revision+":"+name)
			if err != nil {
				return nil, err
			}
			obj, err := docObject(kind, []byte(content), scope, strings.TrimSuffix(path.Base(name), path.Ext(name)))
			if err == nil {
				result = append(result, obj)
			}
			break
		}
	}
	return result, nil
}
