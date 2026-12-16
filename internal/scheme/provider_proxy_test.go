package scheme

import "testing"

func TestProxyProviderSubtype(t *testing.T) {
	valid := map[string]any{"type": "proxy", "endpoint": "http://proxy.example.test:8080"}
	if err := ValidateProviderSubtypeSpec(valid); err != nil {
		t.Fatal(err)
	}
	for _, rejected := range []string{"", "ssh://proxy.example.test", "http://user:example@proxy.example.test"} {
		if err := ValidateProviderSubtypeSpec(map[string]any{"type": "proxy", "endpoint": rejected}); err == nil {
			t.Fatal("accepted invalid proxy endpoint")
		}
	}
}
