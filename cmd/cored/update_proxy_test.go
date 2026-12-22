package main

import (
	"slices"
	"testing"
)

func TestUpdateChannelScopedProxy(t *testing.T) {
	t.Setenv("HTTPS_PROXY", "http://ambient.invalid")
	const proxy = "https://proxy.example.org:8443"
	env, ok := updateCheckEnvironment(proxy)
	if !ok || !slices.Contains(env, "https_proxy="+proxy) || slices.Contains(env, "HTTPS_PROXY=http://ambient.invalid") {
		t.Fatal("unexpected proxy environment")
	}
	if env, ok := updateCheckEnvironment(""); !ok || len(env) != 4 {
		t.Fatal("ambient environment leaked")
	}
	for _, raw := range []string{"file:///tmp/proxy", "https://name@example.org", "https://example.org/?query=1"} {
		if _, ok := updateCheckEnvironment(raw); ok {
			t.Fatal("unsafe proxy accepted")
		}
	}
}
