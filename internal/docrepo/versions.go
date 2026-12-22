package docrepo

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// DocumentVersion keeps the blob ID used by ReadVersion separate from the
// commit ID. Reverting a change can produce the same blob in several commits.
type DocumentVersion struct {
	Commit  string    `json:"commit"`
	Sha     string    `json:"sha"`
	At      time.Time `json:"at"`
	Subject string    `json:"subject"`
}

// Versions returns metadata only, newest first, for this exact path. A single
// Git invocation gets the new blob ID as well as the commit for each revision.
func (s *Set) Versions(ctx context.Context, repo, path string, offset, limit int) ([]DocumentVersion, error) {
	r, ok := s.repo(repo)
	if !ok {
		return nil, ErrNoRepo
	}
	if err := validatePath(repo, path); err != nil {
		return nil, err
	}
	if offset < 0 || limit < 1 || limit > 101 {
		return nil, ErrInvalid
	}
	log, err := r0gitCtx(ctx, r.Root, "--literal-pathspecs", "log", "--no-color", "--no-renames",
		"--raw", "--no-abbrev", "--diff-filter=AMT", "--format=%H%x00%cI%x00%s",
		"--skip="+strconv.Itoa(offset), "--max-count="+strconv.Itoa(limit), "HEAD", "--", path)
	if err != nil {
		return nil, fmt.Errorf("%w: 读取设计文档历史失败 %s/%s", ErrGit, repo, path)
	}
	rows := make([]DocumentVersion, 0, limit)
	var row DocumentVersion
	for _, line := range strings.Split(log, "\n") {
		if line == "" {
			continue
		}
		if fields := strings.SplitN(line, "\x00", 3); len(fields) == 3 {
			at, err := time.Parse(time.RFC3339, fields[1])
			if err != nil {
				return nil, ErrGit
			}
			row = DocumentVersion{Commit: fields[0], At: at, Subject: fields[2]}
			continue
		}
		// --raw: :old-mode new-mode old-blob new-blob status TAB path
		fields := strings.Fields(line)
		if len(fields) < 5 || !strings.HasPrefix(line, ":") || row.Commit == "" {
			return nil, ErrGit
		}
		row.Sha = fields[3]
		rows = append(rows, row)
		row = DocumentVersion{}
	}
	return rows, nil
}
