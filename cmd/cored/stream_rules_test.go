package main

import (
	"regexp"
	"testing"
)

func TestTimeoutRulePrecedence(t *testing.T) {
	reject := []string{"INFO request timeout set to 5s", "DEBUG context deadline exceeded", "ERROR setting timeoutSeconds", "ERROR duplicate key"}
	accept := []string{"ERROR context deadline exceeded", "[ERROR] read tcp: i/o timeout", "{\"level\":\"error\",\"message\":\"Client.Timeout exceeded while awaiting headers\"}", "ERROR 请求超时", "[ERROR] request timed out"}
	re := regexp.MustCompile(timeoutPattern)
	for _, x := range reject {
		if re.MatchString(x) {
			t.Errorf("false positive: %q", x)
		}
	}
	for _, x := range accept {
		if !re.MatchString(x) {
			t.Errorf("dropped: %q", x)
		}
	}
	type m = map[string]any
	orig := []any{m{"category": "custom"}, m{"category": "application-error"}, m{"category": "dependency-timeout", "pattern": "custom"}}
	r := m{"monitor": m{"payload": m{"filter": m{"logRules": orig}}}}
	out := streamRules(streamRules(r))["monitor"].(m)["payload"].(m)["filter"].(m)["logRules"].([]any)
	if len(out) != 4 || out[1].(m)["pattern"] != timeoutPattern || orig[1].(m)["category"] != "application-error" {
		t.Fatal(out)
	}
}
