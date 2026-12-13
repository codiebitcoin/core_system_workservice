// Package pagination provides small, filter-bound keyset pages for HTTP lists.
package pagination

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

const defaultLimit = 50
const maxLimit = 100

type Options struct {
	Active bool
	Limit  int
	After  string
	filter string
}

// Parse opts into pagination when the request supplies limit or cursor.
// The token is scoped to this list and to the filters that produced it.
func Parse(query url.Values, list string) (Options, error) {
	if !query.Has("limit") && !query.Has("cursor") {
		return Options{}, nil
	}
	opts := Options{Active: true, Limit: defaultLimit}
	if query.Has("limit") {
		limit, err := strconv.Atoi(query.Get("limit"))
		if err != nil || limit < 1 || limit > maxLimit {
			return Options{}, fmt.Errorf("limit 必须为 1 到 %d 的整数", maxLimit)
		}
		opts.Limit = limit
	}
	filters := make(url.Values, len(query))
	for key, values := range query {
		if key != "limit" && key != "cursor" {
			filters[key] = values
		}
	}
	hash := sha256.Sum256([]byte(list + "\x00" + filters.Encode()))
	opts.filter = base64.RawURLEncoding.EncodeToString(hash[:12])
	if token := query.Get("cursor"); token != "" {
		encoded, err := base64.RawURLEncoding.DecodeString(token)
		filter, after, ok := strings.Cut(string(encoded), "\x00")
		if err != nil || !ok || filter != opts.filter || after == "" || len(after) > 8192 {
			return Options{}, errors.New("分页游标无效或筛选条件已改变")
		}
		opts.After = after
	}
	return opts, nil
}

// Desc encodes an unsigned integer so string ascending order means numeric descending order.
func Desc(value uint64) string { return fmt.Sprintf("%020d", uint64(math.MaxUint64)-value) }

func Matches(search string, fields ...string) bool {
	return strings.Contains(strings.ToLower(strings.Join(fields, " ")), strings.ToLower(strings.TrimSpace(search)))
}

// Add publishes the common page envelope alongside existing names used by older clients.
func (opts Options) Add(response map[string]any, items any, next string, more bool) {
	if opts.Active {
		response["items"] = items
		response["nextCursor"] = next
		response["hasMore"] = more
	}
}

// Slice pages a projected list by unique sortable key. Legacy calls keep their original order.
func Slice[T any](rows []T, opts Options, key func(T) string) ([]T, string, bool) {
	if !opts.Active {
		return rows, "", false
	}
	type keyed struct {
		value T
		key   string
	}
	ordered := make([]keyed, 0, len(rows))
	for _, row := range rows {
		k := key(row)
		if k > opts.After {
			ordered = append(ordered, keyed{row, k})
		}
	}
	slices.SortFunc(ordered, func(a, b keyed) int { return strings.Compare(a.key, b.key) })
	page := make([]T, 0, min(len(ordered), opts.Limit))
	for _, item := range ordered[:min(len(ordered), opts.Limit)] {
		page = append(page, item.value)
	}
	return Finish(page, opts, len(ordered) > opts.Limit, key)
}

// Finish creates the continuation token for a page already bounded by its store.
func Finish[T any](rows []T, opts Options, more bool, key func(T) string) ([]T, string, bool) {
	if !more || len(rows) == 0 {
		return rows, "", false
	}
	token := base64.RawURLEncoding.EncodeToString([]byte(opts.filter + "\x00" + key(rows[len(rows)-1])))
	return rows, token, true
}
