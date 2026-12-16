package docimport

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/docmedia"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

var credentialText = regexp.MustCompile(`(?i)密码|口令|账号|帐号|账户|密钥|私钥|令牌|凭据|凭证|用户名|authorization|openvpn static key|begin [a-z ]*private key|\b(pass(word|wd|phrase)?|credentials?|secrets?|tokens?|user(name)?|api[-_ ]?key|access[-_ ]?key|client[-_ ]?key[-_ ]?data)\b|://[^\s/@:]+:[^\s/@]+@`)
var credentialTitle = regexp.MustCompile(`(?i)账号|帐号|口令|凭据|凭证|密钥|私钥|密码|openvpn|\b(credentials?|secrets?|passwords?|accounts?)\b`)
var credentialBody = regexp.MustCompile(`(?i)(?:账号|帐号|口令|凭据|凭证|密钥|私钥|密码|用户名|token|password|passwd|api[-_ ]?key|secret)\s*[:：=]|begin [a-z ]*private key|openvpn static key|://[^\s/@:]+:[^\s/@]+@`)

type converter struct {
	scope   string
	name    string
	entries map[string]entry
	images  map[string]docmedia.Media
	seen    map[string]bool
	secrets Secrets
	refs    []docmedia.Media
	sealed  int
	title   string
	facts   sourceFacts
}

func (c *converter) convert(item entry) (string, error) {
	if !utf8.Valid(item.data) && item.ext != ".ovpn" {
		return "", safeError("文本文件不是有效 UTF-8")
	}
	c.facts.Category = guideCategory("", item.ext)
	switch item.ext {
	case ".html", ".htm":
		root, err := html.Parse(bytes.NewReader(item.data))
		if err != nil {
			return "", safeError("无法转换 HTML 文档")
		}
		c.title = findTitle(root)
		c.facts = analyzePage(root, c.title)
		if err := c.credentialRecords(root); err != nil {
			return "", err
		}
		if credentialTitle.MatchString(c.title) || credentialBody.MatchString(textOf(root)) {
			secret, err := c.seal(item.data)
			if err != nil {
				return "", err
			}
			links, err := c.renderLinks(root)
			return secret + links, err
		}
		if c.facts.Records != nil {
			for _, record := range c.facts.Records {
				if record.Kind == "credential" {
					secret, err := c.seal(item.data)
					if err != nil {
						return "", err
					}
					links, err := c.renderLinks(root)
					return secret + links, err
				}
			}
		}
		return c.render(root)
	case ".json":
		if !json.Valid(item.data) {
			return "", safeError("附件包含无效 JSON")
		}
		if credentialText.Match(item.data) {
			return c.seal(item.data)
		}
		return fence("json", string(item.data)), nil
	case ".txt", ".ovpn":
		return c.seal(item.data)
	default:
		if credentialText.Match(item.data) {
			return c.seal(item.data)
		}
		return fence("text", string(item.data)), nil
	}
}

func (c *converter) seal(raw []byte) (string, error) {
	if c.secrets == nil {
		return "", safeError("附件包含凭据或配置，cored 须先启用加密 Secret 存储")
	}
	ref, err := c.secrets.Seal(c.scope, raw)
	if err != nil {
		return "", safeError("凭据写入失败，文档批次未提交")
	}
	c.sealed++
	return "\n\n凭据或含凭据的配置已存入 Secret  " + code(ref) + "\n\n", nil
}

func findTitle(n *html.Node) string {
	if n.DataAtom == atom.Title {
		return strings.TrimSpace(textOf(n))
	}
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		if title := findTitle(child); title != "" {
			return title
		}
	}
	return ""
}

func textOf(n *html.Node) string {
	if n.Type == html.TextNode {
		return n.Data
	}
	var b strings.Builder
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		b.WriteString(textOf(child))
		b.WriteByte('\n')
	}
	return b.String()
}

func (c *converter) render(n *html.Node) (string, error) {
	if n.Type == html.TextNode {
		return escapeText(n.Data), nil
	}
	switch n.DataAtom {
	case atom.Head, atom.Script, atom.Style, atom.Iframe, atom.Object, atom.Template, atom.Form, atom.Svg:
		return "", nil
	case atom.Pre, atom.Table, atom.P, atom.Li, atom.Blockquote, atom.Code, atom.Dd:
		if value := strings.TrimSpace(textOf(n)); credentialText.MatchString(value) {
			return c.seal([]byte(value))
		}
	}
	switch n.DataAtom {
	case atom.Img:
		return c.link(attr(n, "src"), attr(n, "alt"), true), nil
	case atom.A:
		// An image wrapped in a link still renders the referenced image.
		for node := n.FirstChild; node != nil; node = node.NextSibling {
			if node.DataAtom == atom.Img {
				return c.render(node)
			}
		}
		return c.link(attr(n, "href"), strings.Join(strings.Fields(textOf(n)), " "), false), nil
	case atom.Pre:
		return fence("text", strings.TrimSpace(textOf(n))), nil
	case atom.Table:
		return c.table(n)
	case atom.Br:
		return "\n", nil
	case atom.Hr:
		return "\n\n---\n\n", nil
	}
	var out strings.Builder
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		part, err := c.render(child)
		if err != nil {
			return "", err
		}
		out.WriteString(part)
	}
	text := out.String()
	switch n.DataAtom {
	case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
		if credentialText.MatchString(textOf(n)) {
			return "\n\n## 凭据说明\n\n", nil
		}
		return "\n\n" + strings.Repeat("#", int(n.Data[1]-'0')) + " " + strings.TrimSpace(text) + "\n\n", nil
	case atom.P, atom.Div, atom.Section, atom.Article, atom.Ul, atom.Ol:
		return "\n\n" + strings.TrimSpace(text) + "\n\n", nil
	case atom.Li:
		return "\n- " + strings.TrimSpace(text) + "\n", nil
	case atom.Strong, atom.B:
		return "**" + text + "**", nil
	case atom.Em, atom.I:
		return "*" + text + "*", nil
	case atom.Code:
		return code(strings.TrimSpace(textOf(n))), nil
	}
	return text, nil
}

func (c *converter) renderLinks(n *html.Node) (string, error) {
	var out strings.Builder
	switch n.DataAtom {
	case atom.Img:
		out.WriteString("\n\n" + c.link(attr(n, "src"), "", true))
	case atom.A:
		href := attr(n, "href")
		if u, err := url.Parse(href); err == nil && u.Host == "" && u.Scheme == "" && u.Path != "" {
			out.WriteString("\n\n" + c.link(href, "关联资料", false))
		}
	}
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		part, err := c.renderLinks(child)
		if err != nil {
			return "", err
		}
		out.WriteString(part)
	}
	return out.String(), nil
}

func (c *converter) table(n *html.Node) (string, error) {
	var rows [][]string
	var visit func(*html.Node) error
	visit = func(row *html.Node) error {
		if row.DataAtom == atom.Tr {
			var cols []string
			for cell := row.FirstChild; cell != nil; cell = cell.NextSibling {
				if cell.DataAtom != atom.Td && cell.DataAtom != atom.Th {
					continue
				}
				part, err := c.render(cell)
				if err != nil {
					return err
				}
				cols = append(cols, strings.Join(strings.Fields(part), " "))
			}
			if len(cols) > 0 {
				rows = append(rows, cols)
			}
			return nil
		}
		for child := row.FirstChild; child != nil; child = child.NextSibling {
			if err := visit(child); err != nil {
				return err
			}
		}
		return nil
	}
	if err := visit(n); err != nil || len(rows) == 0 {
		return "", err
	}
	var out strings.Builder
	out.WriteString("\n\n")
	for i, row := range rows {
		out.WriteString("| " + strings.Join(row, " | ") + " |\n")
		if i == 0 {
			out.WriteString("|" + strings.Repeat(" --- |", len(row)) + "\n")
		}
	}
	return out.String(), nil
}

func attr(n *html.Node, key string) string {
	for _, value := range n.Attr {
		if value.Key == key {
			return value.Val
		}
	}
	return ""
}

func (c *converter) link(raw, label string, image bool) string {
	label = escapeText(strings.TrimSpace(label))
	if credentialText.MatchString(label) {
		label = "关联资料"
	}
	u, err := url.Parse(raw)
	if err != nil || raw == "" || u.User != nil {
		return label
	}
	if u.Scheme == "" && u.Host == "" {
		name := path.Join(path.Dir(c.name), u.Path)
		if ref, ok := c.images[name]; ok {
			c.seen[name] = true
			if !slices.Contains(c.refs, ref) {
				c.refs = append(c.refs, ref)
			}
			if image {
				return "![" + label + "](media:" + ref.ID + ")"
			}
			return "[" + label + "](media:" + ref.ID + ")"
		}
		if item, ok := c.entries[name]; ok && item.doc != "" {
			ref := "Doc/" + c.scope + "/" + item.doc
			if !slices.Contains(c.facts.Refs, ref) {
				c.facts.Refs = append(c.facts.Refs, ref)
			}
			return "[" + label + "](doc:" + item.doc + ")"
		}
		return label
	}
	if !image && (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" {
		u.RawQuery, u.Fragment, u.RawFragment, u.ForceQuery = "", "", "", false
		return "[" + label + "](<" + u.String() + ">)"
	}
	return label
}

func escapeText(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\\", "\\\\", "[", "\\[", "]", "\\]", "|", "\\|", "*", "\\*", "_", "\\_", "`", "\\`")
	return r.Replace(s)
}

func fence(language, text string) string {
	marker := "```"
	for strings.Contains(text, marker) {
		marker += "`"
	}
	return fmt.Sprintf("\n\n%s%s\n%s\n%s\n\n", marker, language, text, marker)
}

func code(text string) string {
	marker := "`"
	for strings.Contains(text, marker) {
		marker += "`"
	}
	return marker + " " + text + " " + marker
}
