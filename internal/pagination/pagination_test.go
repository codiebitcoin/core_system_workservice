package pagination

import (
	"net/url"
	"slices"
	"testing"
)

func TestCursorContinuesAfterDeletedBoundary(t *testing.T) {
	query := url.Values{"limit": {"2"}, "scope": {"core"}}
	key := func(s string) string { return s }
	opts, err := Parse(query, "objects")
	if err != nil {
		t.Fatal(err)
	}
	first, cursor, more := Slice([]string{"d", "a", "b", "c"}, opts, key)
	if !slices.Equal(first, []string{"a", "b"}) || cursor == "" || !more {
		t.Fatalf("unexpected first page: %v %q %t", first, cursor, more)
	}
	query.Set("cursor", cursor)
	opts, err = Parse(query, "objects")
	if err != nil {
		t.Fatal(err)
	}
	last, next, more := Slice([]string{"0", "c", "d", "a"}, opts, key)
	if !slices.Equal(last, []string{"c", "d"}) || next != "" || more {
		t.Fatalf("unexpected last page: %v %q %t", last, next, more)
	}
	if _, err = Parse(query, "tasks"); err == nil {
		t.Fatal("accepted cursor for a different endpoint")
	}
	query.Set("scope", "global")
	if _, err = Parse(query, "objects"); err == nil {
		t.Fatal("accepted cursor with a different filter")
	}
}
