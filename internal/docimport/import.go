// Package docimport converts chat attachments to ordinary runtime documents.
package docimport

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/docmedia"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/repository"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/scheme"
	"gopkg.in/yaml.v3"
)

const (
	maxEntries = 1024
	maxArchive = 64 << 20
)

type Documents interface {
	Get(context.Context, string, string, string) (*repository.Object, error)
	ImportDocuments(context.Context, []*repository.Object, string) error
}

type Secrets interface {
	Seal(scope string, raw []byte) (string, error)
}

type Service struct {
	Documents Documents
	Media     *docmedia.Store
	Secrets   Secrets
}

type Result struct {
	Documents int
	Providers int
	Images    int
	Secrets   int
	Skipped   int
	FirstDoc  string
}

type entry struct {
	data []byte
	doc  string
	ext  string
}

type document struct {
	Kind  string `yaml:"docType"`
	Name  string `yaml:"name"`
	Scope string `yaml:"scope"`
	Title string `yaml:"title"`
	Spec  struct {
		Media     []docmedia.Media `yaml:"media,omitempty"`
		Inventory sourceFacts      `yaml:"inventory"`
	} `yaml:"spec"`
}

// MediaRef looks up a media ID in this exact revision's stored references.
func MediaRef(content, id string) (docmedia.Media, bool) {
	head, ok := strings.CutPrefix(content, "---\n")
	if !ok {
		return docmedia.Media{}, false
	}
	head, _, ok = strings.Cut(head, "\n---\n")
	var d document
	if !ok || yaml.Unmarshal([]byte(head), &d) != nil {
		return docmedia.Media{}, false
	}
	for _, ref := range d.Spec.Media {
		if ref.ID == id {
			return ref, true
		}
	}
	return docmedia.Media{}, false
}

func (s *Service) Import(ctx context.Context, scope, actor, filename string, src io.ReaderAt, size int64) (Result, error) {
	if !repository.DocumentAllowed(ctx, scope, "write") || !repository.DocumentAllowed(ctx, scope, "read") {
		return Result{}, safeError("目标 system 和 scope 需要文档读写权限")
	}
	entries, skipped, err := readAttachment(filename, src, size)
	if err != nil {
		return Result{}, err
	}

	result := Result{Skipped: skipped}
	images := make(map[string]docmedia.Media)
	names := make([]string, 0, len(entries))
	for name, item := range entries {
		names = append(names, name)
		if item.doc != "" {
			continue
		}
		if s.Media == nil {
			return Result{}, safeError("cored 尚未配置 media 目录")
		}
		ref, err := s.Media.Put(scope, item.data)
		if err != nil {
			return Result{}, safeError("附件包含无法导入的 PNG 或 JPEG")
		}
		images[name] = ref
	}
	slices.Sort(names)
	result.Images = len(images)
	referenced := make(map[string]bool)
	var objects []*repository.Object
	var inventory []inventorySource
	var catalogItems []catalogEntry
	for _, name := range names {
		item := entries[name]
		if item.doc == "" {
			continue
		}
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		c := converter{scope: scope, name: name, entries: entries, images: images, secrets: s.Secrets, seen: referenced}
		body, err := c.convert(item)
		if err != nil {
			return Result{}, err
		}
		title := c.title
		if title == "" || credentialText.MatchString(title) || item.ext == ".ovpn" {
			title = "导入文档 " + item.doc
		}
		object, err := s.object(ctx, scope, title, item.doc, body, c.refs, c.facts)
		if err != nil {
			return Result{}, err
		}
		result.Secrets += c.sealed
		inventory = append(inventory, inventorySource{document: item.doc, records: c.facts.Records})
		catalogItems = append(catalogItems, catalogEntry{name: item.doc, title: title, facts: c.facts})
		objects = append(objects, object)
	}
	// Keep standalone images addressable from the same normal document library.
	for _, name := range names {
		image, ok := images[name]
		if !ok || referenced[name] {
			continue
		}
		id := docID(filename, name)
		object, err := s.object(ctx, scope, "导入图片 "+id, id, "![](media:"+image.ID+")\n", []docmedia.Media{image}, sourceFacts{Category: "image"})
		if err != nil {
			return Result{}, err
		}
		objects = append(objects, object)
	}
	if len(objects) == 0 {
		return Result{}, safeError("附件没有可入库的资料")
	}
	providers, providerRefs, err := s.inventoryObjects(ctx, scope, inventory)
	if err != nil {
		return Result{}, err
	}
	serviceDocs, serviceCatalog, err := s.serviceDocuments(ctx, scope, inventory)
	if err != nil {
		return Result{}, err
	}
	objects = append(objects, serviceDocs...)
	catalogItems = append(catalogItems, serviceCatalog...)
	first := objects[0].Name
	if len(objects) > 1 {
		catalog, err := s.catalog(ctx, scope, filename, catalogItems, providerRefs)
		if err != nil {
			return Result{}, err
		}
		objects = append(objects, catalog)
		first = catalog.Name
	}
	result.Providers = len(providerRefs)
	result.Documents = len(objects)
	if err := s.Documents.ImportDocuments(ctx, append(objects, providers...), actor); err != nil {
		return Result{}, fmt.Errorf("文档批次未提交: %w", err)
	}
	result.FirstDoc = first
	return result, nil
}

func (s *Service) object(ctx context.Context, scope, title, name, body string, refs []docmedia.Media, inventory sourceFacts) (*repository.Object, error) {
	d := document{Kind: scheme.DocumentKind}
	d.Name, d.Scope, d.Title = name, scope, title
	d.Spec.Media = refs
	d.Spec.Inventory = inventory
	header, err := yaml.Marshal(d)
	if err != nil {
		return nil, err
	}
	o := &repository.Object{Kind: scheme.DocumentKind, Scope: scope, Name: name, Content: []byte("---\n" + string(header) + "---\n" + body)}
	previous, err := s.Documents.Get(ctx, o.Kind, scope, name)
	if err == nil {
		o.ResourceVersion = previous.ResourceVersion
	} else if !errors.Is(err, repository.ErrNotFound) {
		return nil, err
	}
	return o, nil
}

func docID(archive, name string) string {
	digest := sha256.Sum256([]byte(archive + "\x00" + name))
	return "import-" + hex.EncodeToString(digest[:12])
}

func Supported(filename string) bool {
	switch strings.ToLower(path.Ext(filename)) {
	case ".zip", ".html", ".htm", ".md", ".txt", ".json", ".ovpn", ".png", ".jpg", ".jpeg":
		return true
	default:
		return false
	}
}

func readAttachment(filename string, src io.ReaderAt, size int64) (map[string]entry, int, error) {
	out := make(map[string]entry)
	if size <= 0 || size > maxArchive || !Supported(filename) {
		return nil, 0, safeError("附件格式不支持或超过大小限制")
	}
	if !strings.EqualFold(path.Ext(filename), ".zip") {
		raw, err := io.ReadAll(io.NewSectionReader(src, 0, size))
		if err == nil {
			out[filename] = makeEntry(filename, filename, raw)
		}
		return out, 0, err
	}
	archive, err := zip.NewReader(src, size)
	if err != nil || len(archive.File) > maxEntries {
		return nil, 0, safeError("ZIP 无法读取或文件数量超限")
	}
	skipped, remaining := 0, int64(maxArchive)
	for _, file := range archive.File {
		name := file.Name
		if !utf8.ValidString(name) || strings.ContainsAny(name, "\\\x00") ||
			strings.HasPrefix(name, "/") || slices.Contains(strings.Split(name, "/"), "..") {
			return nil, 0, safeError("ZIP 中存在无效路径")
		}
		if file.FileInfo().IsDir() {
			continue
		}
		if !file.Mode().IsRegular() || file.Flags&1 != 0 {
			return nil, 0, safeError("ZIP 中包含链接、特殊文件或加密条目")
		}
		name = path.Clean(name)
		base := path.Base(name)
		if slices.Contains(strings.Split(name, "/"), "__MACOSX") || base == ".DS_Store" || strings.HasPrefix(base, "._") {
			skipped++
			continue
		}
		if _, exists := out[name]; exists {
			return nil, 0, safeError("ZIP 中存在重复路径")
		}
		if !Supported(name) || strings.EqualFold(path.Ext(name), ".zip") {
			return nil, 0, safeError("ZIP 中包含不支持的文件类型")
		}
		if file.UncompressedSize64 > uint64(remaining) || file.UncompressedSize64 > docmedia.MaxBytes {
			return nil, 0, safeError("ZIP 展开大小超限")
		}
		rd, err := file.Open()
		if err != nil {
			return nil, 0, safeError("ZIP 文件无法读取")
		}
		data, readErr := io.ReadAll(io.LimitReader(rd, int64(file.UncompressedSize64)+1))
		closeErr := rd.Close()
		if readErr != nil || closeErr != nil || uint64(len(data)) != file.UncompressedSize64 {
			return nil, 0, safeError("ZIP 文件内容校验失败")
		}
		remaining -= int64(len(data))
		out[name] = makeEntry(filename, name, data)
	}
	return out, skipped, nil
}

func makeEntry(archive, name string, raw []byte) entry {
	e := entry{data: raw, ext: strings.ToLower(path.Ext(name))}
	switch e.ext {
	case ".png", ".jpg", ".jpeg":
	default:
		e.doc = docID(archive, name)
	}
	return e
}

// UserError projects only conversion errors written for the import conversation.
func UserError(err error) (string, bool) {
	var message safeError
	if errors.As(err, &message) {
		return message.Error(), true
	}
	return "", false
}

type safeError string

func (e safeError) Error() string { return string(e) }
