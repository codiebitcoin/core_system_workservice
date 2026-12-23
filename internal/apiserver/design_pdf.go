package apiserver

import (
	"bytes"
	"context"
	_ "embed"
	"html"
	"log"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/contextidx"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/docrepo"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/pageaudit"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
)

//go:embed design_pdf.css
var designPDFStyle string

// Source is always the version read by the document handler. Do not accept
// HTML, URLs, filesystem paths or a second copy of the body from the client.
func designPDFHTML(doc *docrepo.Doc, title string) (string, error) {
	var rendered bytes.Buffer
	md := goldmark.New(goldmark.WithExtensions(extension.GFM))
	if err := md.Convert(contextidx.DesignBody(catalogDocBytes(doc)), &rendered); err != nil {
		return "", err
	}
	body := rendered.String()
	heading := ""
	if !strings.HasPrefix(strings.TrimSpace(body), "<h1>") {
		heading = "<h1>" + html.EscapeString(title) + "</h1>"
	}
	return `<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'"><title>` + html.EscapeString(title) + `</title><style>` + designPDFStyle + `</style></head><body><header>` + html.EscapeString(doc.Repo+" / "+doc.Path) + `</header><main>` + heading + body + `</main></body></html>`, nil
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
