package scheme

import "testing"

func TestDNSScopedEdit(t *testing.T) {
	s, err := Load([]byte(`apiVersion: core/v1
kind: Scheme
metadata: {name: default, scope: builtin}
spec:
  version: "1"
  kinds: [{kind: Scheme, storage: git}]
  runtime:
    maintenanceRules:
      dns:
        mode: scoped-edit
        scopes:
          test-site: {mode: scoped-edit, workflow: publish-test, connector: dns-cli, provider: test-zone, record: "*.dev.example.com", addressFrom: provider.config.address}
`))
	if err != nil {
		t.Fatal(err)
	}
	p := map[string]any{"name": "*.dev.example.com", "type": "A", "content": "192.0.2.1", "proxied": false}
	check := func(scope, w, c, provider string) bool {
		return s.AllowsDNSRecord(scope, w, c, provider, "192.0.2.1", p)
	}
	if !check("test-site", "publish-test", "dns-cli", "test-zone") {
		t.Fatal("explicit grant rejected")
	}
	for _, who := range [][4]string{{"other", "publish-test", "dns-cli", "test-zone"}, {"test-site", "other", "dns-cli", "test-zone"}, {"test-site", "publish-test", "other", "test-zone"}, {"test-site", "publish-test", "dns-cli", "other"}} {
		if check(who[0], who[1], who[2], who[3]) {
			t.Fatal("accepted wrong identity", who)
		}
	}
	for key, value := range map[string]any{"name": "*.prod.example.com", "content": "192.0.2.2", "type": "CNAME", "proxied": true, "binary": "/tmp/custom"} {
		old, existed := p[key]
		p[key] = value
		if check("test-site", "publish-test", "dns-cli", "test-zone") {
			t.Fatal("accepted override", key)
		}
		if existed {
			p[key] = old
		} else {
			delete(p, key)
		}
	}
	s.Spec.Runtime["maintenanceRules"] = map[string]any{"dns": map[string]any{"mode": "user-only"}}
	if !s.DNSMaintenanceConfigured() || check("test-site", "publish-test", "dns-cli", "test-zone") {
		t.Fatal("disabled grant accepted")
	}
	if !DNSWrite("dns-cli", "delete-record") || DNSWrite("dns-cli", "check-record") {
		t.Fatal("write classification")
	}
}
