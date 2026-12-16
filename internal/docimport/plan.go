package docimport

import (
	"bytes"
	"image"
	"io"
	"unicode/utf8"

	"golang.org/x/net/html"
)

// Plan reports the archive's structure without exposing contents, producing files, or opening any store.
type Plan struct {
	Files       int            `json:"files"`
	Documents   int            `json:"documents"`
	Images      int            `json:"images"`
	Skipped     int            `json:"skipped"`
	Categories  map[string]int `json:"categories"`
	RecordKinds map[string]int `json:"recordKinds"`
	Secrets     int            `json:"secretBearingFiles"`
}

func Inspect(filename string, src io.ReaderAt, size int64) (Plan, error) {
	entries, skipped, err := readAttachment(filename, src, size)
	if err != nil {
		return Plan{}, err
	}
	plan := Plan{
		Files: len(entries), Skipped: skipped,
		Categories: make(map[string]int), RecordKinds: make(map[string]int),
	}
	for _, entry := range entries {
		if entry.doc == "" {
			config, format, err := image.DecodeConfig(bytes.NewReader(entry.data))
			if err != nil || format != "png" && format != "jpeg" || config.Width <= 0 || config.Height <= 0 ||
				int64(config.Width)*int64(config.Height) > 16_000_000 {
				return Plan{}, safeError("附件包含无法导入的 PNG 或 JPEG")
			}
			plan.Images++
			continue
		}
		if !utf8.Valid(entry.data) && entry.ext != ".ovpn" {
			return Plan{}, safeError("文本文件不是有效 UTF-8")
		}
		plan.Documents++
		category := guideCategory("", entry.ext)
		if entry.ext == ".html" || entry.ext == ".htm" {
			parsed, err := html.Parse(bytes.NewReader(entry.data))
			if err != nil {
				return Plan{}, safeError("无法转换 HTML 文档")
			}
			title := findTitle(parsed)
			facts := analyzePage(parsed, title)
			category = facts.Category
			for _, record := range facts.Records {
				plan.RecordKinds[record.Kind]++
			}
			if credentialTitle.MatchString(title) || credentialText.MatchString(textOf(parsed)) {
				plan.Secrets++
			}
		} else if entry.ext == ".ovpn" || entry.ext == ".txt" || credentialText.Match(entry.data) {
			plan.Secrets++
		}
		plan.Categories[category]++
	}
	return plan, nil
}
