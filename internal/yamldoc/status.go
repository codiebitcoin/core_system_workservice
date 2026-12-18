package yamldoc

import (
	"bytes"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// field rejects duplicate keys, merge keys and aliases at the targeted path.
func field(n *yaml.Node, key string) *yaml.Node {
	if n == nil || n.Kind != yaml.MappingNode || n.Anchor != "" {
		return nil
	}
	var found *yaml.Node
	for i := 0; i < len(n.Content); i += 2 {
		k := n.Content[i]
		if k.Kind != yaml.ScalarNode || k.Value == "<<" {
			return nil
		}
		if k.Value == key {
			if found != nil {
				return nil
			}
			found = n.Content[i+1]
		}
	}
	return found
}

func statusNode(src []byte) *yaml.Node {
	var root yaml.Node
	if yaml.Unmarshal(src, &root) != nil || len(root.Content) != 1 {
		return nil
	}
	n := field(field(root.Content[0], "spec"), "status")
	if n == nil || n.Kind != yaml.ScalarNode || n.Anchor != "" || n.Tag != "!!str" {
		return nil
	}
	return n
}

// FlipSpecStatus changes just the scalar. Node columns count code points, not
// bytes, including when a Chinese title precedes status in single-line JSON.
func FlipSpecStatus(content []byte, from, to string) ([]byte, bool) {
	if from == to || from == "" || (to != "approved" && to != "rejected") {
		return nil, false
	}
	src := FirstDocument(content)
	n := statusNode(src)
	if n == nil || n.Value != from {
		return nil, false
	}
	pos := bytes.Index(content, src)
	for line := 1; line < n.Line; line++ {
		delta := bytes.IndexByte(content[pos:], '\n')
		if delta < 0 {
			return nil, false
		}
		pos += delta + 1
	}
	for col := 1; col < n.Column && pos < len(content); col++ {
		_, width := utf8.DecodeRune(content[pos:])
		pos += width
	}
	if pos < len(content) && (content[pos] == '"' || content[pos] == '\'') {
		pos++
	}
	if !bytes.HasPrefix(content[pos:], []byte(from)) {
		return nil, false
	}
	out := append(bytes.Clone(content[:pos]), to...)
	out = append(out, content[pos+len(from):]...)
	next := statusNode(FirstDocument(out))
	if next == nil || next.Value != to {
		return nil, false
	}
	return out, true
}
