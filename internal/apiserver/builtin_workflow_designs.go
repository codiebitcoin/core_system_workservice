package apiserver

import (
	"context"
	"crypto/sha256"
	"embed"
	"fmt"
	"sort"
	"strings"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/docrepo"
)

const builtinDesignRepo = "cored-builtin"

//go:embed builtin_workflows/workflows/*.md
var builtinWorkflowDesignFiles embed.FS

// bundledWorkflowDesigns adds release documentation to the design document read
// API, including installations without a configured design repository.
type bundledWorkflowDesigns struct {
	DesignDocs
}

func builtinWorkflowDesignPath(name string) string {
	return "workflows/" + name + "-design.md"
}

func (b bundledWorkflowDesigns) List() ([]docrepo.File, error) {
	var out []docrepo.File
	if b.DesignDocs != nil {
		files, err := b.DesignDocs.List()
		if err != nil {
			return nil, err
		}
		for _, file := range files {
			if file.Repo != builtinDesignRepo {
				out = append(out, file)
			}
		}
	}
	files, err := builtinWorkflowDesignFiles.ReadDir("builtin_workflows/workflows")
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		path := "workflows/" + file.Name()
		doc, err := b.Read(builtinDesignRepo, path)
		if err != nil {
			return nil, err
		}
		out = append(out, docrepo.File{Repo: doc.Repo, Path: doc.Path, Sha: doc.Sha, Bytes: doc.Bytes})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Repo != out[j].Repo {
			return out[i].Repo < out[j].Repo
		}
		return out[i].Path < out[j].Path
	})
	return out, nil
}

func (b bundledWorkflowDesigns) Read(repo, path string) (*docrepo.Doc, error) {
	if repo != builtinDesignRepo {
		if b.DesignDocs == nil {
			return nil, docrepo.ErrNoRepo
		}
		return b.DesignDocs.Read(repo, path)
	}
	if err := docrepo.ValidateDocPath(path); err != nil {
		return nil, err
	}
	content, err := builtinWorkflowDesignFiles.ReadFile("builtin_workflows/" + path)
	if err != nil {
		return nil, docrepo.ErrNotFound
	}
	return &docrepo.Doc{Repo: repo, Path: path, Sha: fmt.Sprintf("%x", sha256.Sum256(content)),
		Bytes: len(content), Content: content, ContentStr: string(content)}, nil
}

func (b bundledWorkflowDesigns) ReadSidecar(repo, path string) (*docrepo.Doc, error) {
	if repo == builtinDesignRepo {
		return nil, docrepo.ErrNotFound
	}
	if b.DesignDocs == nil {
		return nil, docrepo.ErrNoRepo
	}
	return b.DesignDocs.ReadSidecar(repo, path)
}

func (b bundledWorkflowDesigns) Apply(ctx context.Context, req docrepo.ApplyRequest) (*docrepo.Result, error) {
	if strings.TrimSpace(req.Repo) == builtinDesignRepo {
		return nil, docrepo.ErrForbidden
	}
	if b.DesignDocs == nil {
		return nil, docrepo.ErrNoRepo
	}
	return b.DesignDocs.Apply(ctx, req)
}

func (b bundledWorkflowDesigns) WriteEnabled() bool {
	return b.DesignDocs != nil && b.DesignDocs.WriteEnabled()
}

func (b bundledWorkflowDesigns) ApplySidecar(ctx context.Context, req docrepo.ApplyRequest) (*docrepo.Result, error) {
	if strings.TrimSpace(req.Repo) == builtinDesignRepo {
		return nil, docrepo.ErrForbidden
	}
	if writer, ok := b.DesignDocs.(sidecarApplier); ok {
		return writer.ApplySidecar(ctx, req)
	}
	return nil, docrepo.ErrNoRepo
}
