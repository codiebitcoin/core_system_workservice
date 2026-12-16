package apiserver

import (
	"net/url"
	"sort"
	"strings"
)

type snapshotSelection struct {
	fields map[string]bool
	kinds  map[string]bool
	key    string
}

func selectionFromQuery(query url.Values) snapshotSelection {
	if len(query.Get("fields")) > 1024 || len(query.Get("objectKinds")) > 1024 {
		return snapshotSelection{fields: map[string]bool{}, key: "-"}
	}
	fields := selectionSet(query.Get("fields"))
	kinds := selectionSet(query.Get("objectKinds"))
	return snapshotSelection{fields, kinds, selectionKey(fields) + ";" + selectionKey(kinds)}
}

func selectionSet(raw string) map[string]bool {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	out := map[string]bool{}
	for _, value := range strings.Split(raw, ",") {
		if key := strings.TrimSpace(value); key != "" && strings.IndexFunc(key, func(r rune) bool {
			return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9')
		}) < 0 {
			out[key] = true
		}
	}
	return out
}

func selectionKey(values map[string]bool) string {
	if values == nil {
		return "*"
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return "+" + strings.Join(keys, ",")
}

func (s snapshotSelection) project(full map[string]any) map[string]any {
	if s.fields == nil && s.kinds == nil {
		return full
	}
	out := make(map[string]any, len(s.fields)+1)
	for key, value := range full {
		if !s.fields[key] && s.fields != nil && key != snapshotKeyGeneratedAt {
			continue
		}
		if key == "objects" && s.kinds != nil {
			objects, ok := value.(map[string][]map[string]any)
			if ok && objects != nil {
				filtered := make(map[string][]map[string]any, len(s.kinds))
				for kind := range s.kinds {
					if rows, present := objects[kind]; present {
						filtered[kind] = rows
					}
				}
				value = filtered
			}
		}
		out[key] = value
	}
	return out
}
