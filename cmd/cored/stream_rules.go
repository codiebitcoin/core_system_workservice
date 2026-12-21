package main

import (
	"maps"
	"slices"
)

// Enrich only an enabled timeout category. Keep the operator's more specific
// rules ahead of the default, and never modify the shared Scheme snapshot.
func streamRules(runtime map[string]any) map[string]any {
	monitor, _ := runtime["monitor"].(map[string]any)
	payload, _ := monitor["payload"].(map[string]any)
	filter, _ := payload["filter"].(map[string]any)
	rules, _ := filter["logRules"].([]any)
	enabled := false
	fallback := len(rules)
	for i, v := range rules {
		rule, _ := v.(map[string]any)
		switch rule["category"] {
		case "dependency-timeout":
			if rule["pattern"] == timeoutPattern {
				return runtime
			}
			enabled = true
		case "application-error":
			if i < fallback {
				fallback = i
			}
		}
	}
	if !enabled || fallback == len(rules) {
		return runtime
	}
	f := maps.Clone(filter)
	f["logRules"] = slices.Insert(slices.Clone(rules), fallback, any(map[string]any{"category": "dependency-timeout", "pattern": timeoutPattern}))
	p := maps.Clone(payload)
	p["filter"] = f
	m := maps.Clone(monitor)
	m["payload"] = p
	out := maps.Clone(runtime)
	out["monitor"] = m
	return out
}

const timeoutPattern = "(?i)(?:\\b(?:error|fatal|critical|panic)\\b|错误|失败).*(?:\\b(?:context deadline exceeded|i/o timeout|(?:request|connection|read|write|dial|upstream|gateway|operation|client)(?:[. _-]+)(?:timed? out|timeout)|client\\.timeout exceeded)\\b|超时)"
