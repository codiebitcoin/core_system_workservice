package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestUpdateChannelDecisions(t *testing.T) {
	base := strings.Repeat("a", 40)
	for _, tc := range []struct{ remote, target, decision string }{{"https://example.org/a.git", base, "current"}, {"https://example.org/a.git", strings.Repeat("b", 40), "upgrade"}, {"https://example.org/a.git", "", "unsupported"}, {"file:///tmp/sample", base, "unsupported"}} {
		var out struct{ Decision string }
		raw := compareChannel(context.Background(), tc.remote, "refs/heads/main", base, func(context.Context, string, string) string { return tc.target })
		if json.Unmarshal(raw, &out) != nil || out.Decision != tc.decision {
			t.Fatal(string(raw))
		}
	}
}
