package apiserver

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"html"
	"log"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/contextidx"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/docrepo"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/pageaudit"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
)

//go:embed design_pdf.css
var designPDFStyle string

// Inline only the local stylesheets for this build. Standalone servers
// without a console bundle can still print with browser defaults.
func designReaderCSS() string {
	dir := ConsoleDistDir()
	if dir == "" {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(dir, "version.json"))
	var manifest consoleManifest
	if err != nil || json.Unmarshal(data, &manifest) != nil {
		return ""
	}
	var css strings.Builder
	for _, name := range manifest.Assets.ReaderStyles {
		if !consoleAssetNameRe.MatchString(name) || !consoleHashAssetRe.MatchString(name) || !strings.HasSuffix(name, ".css") {
			return ""
		}
		sheet, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || bytes.Contains(bytes.ToLower(sheet), []byte("</style")) {
			return ""
		}
		css.Write(sheet)
		css.WriteByte('\n')
	}
	return css.String()
}

// Source is always the version read by the document handler. Do not accept
// HTML, URLs, filesystem paths or a second copy of the body from the client.
func designPDFHTML(doc *docrepo.Doc, title string) (string, error) {
	var rendered bytes.Buffer
	md := goldmark.New(goldmark.WithExtensions(extension.GFM))
	source := contextidx.DesignBody(catalogDocBytes(doc))
	root := md.Parser().Parse(text.NewReader(source))
	// Match hydrateDesignDoc: show the document title once in the toolbar
	// and use section headings for any other top-level headings.
	if leading, ok := root.FirstChild().(*ast.Heading); ok && leading.Level == 1 {
		heading := strings.TrimSpace(string(leading.Text(source)))
		if heading == title || title == "" {
			title = heading
			root.RemoveChild(root, leading)
		}
	}
	for node := root.FirstChild(); node != nil; node = node.NextSibling() {
		if h, ok := node.(*ast.Heading); ok && h.Level == 1 {
			h.Level = 2
		}
	}
	if err := md.Renderer().Render(&rendered, source, root); err != nil {
		return "", err
	}
	title = html.EscapeString(title)
	ref := html.EscapeString(doc.Repo + "/" + doc.Path)
	return `<!doctype html><html lang="zh-CN"><head><meta charset="utf-8">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'">
<title>` + title + `</title><style>` + designReaderCSS() + designPDFStyle + `</style></head>
<body><div class="cc-app"><main class="view-inner workspace-page design-doc-reader">
<div class="design-doc-toolbar"><div data-dd-heading><h1>` + title + `</h1></div></div>
<div class="design-doc-ref small faint"><code>` + ref + `</code></div>
<section class="workspace-surface workspace-document">
<article class="run-config-document design-doc-prose markdown-body">` + rendered.String() + `</article>
</section></main></div></body></html>`, nil
}

func serveDesignPDF(w http.ResponseWriter, r *http.Request, doc *docrepo.Doc, title string) {
	w.Header().Set("Cache-Control", "private, no-store")
	if sha := r.URL.Query().Get("sha"); sha != "" && sha != doc.Sha {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "文档已更新，请刷新后再导出 PDF。"})
		return
	}
	content, err := designPDFHTML(doc, title)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "文档排版失败。"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	data, err := pageaudit.PrintHTML(ctx, content)
	if err != nil {
		if r.Context().Err() != nil {
			return
		}
		log.Printf("[design-pdf] render failed: %v", err)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "PDF 生成服务暂不可用，请稍后重试。"})
		return
	}
	name := strings.TrimSuffix(path.Base(doc.Path), ".md") + ".pdf"
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	_, _ = w.Write(data)
}
