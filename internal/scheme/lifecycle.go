package scheme

// Native declarations and interpreted changes share the active registry. They
// survive a Scheme reload without patching the user's stored root YAML.
var lifecycleEvents = []string{"SystemChanged", "SystemImported", "SystemDeleted", "SystemPublished", "SystemDocumentsSynced", "ProviderCreated", "ProviderUpdated", "ProviderDependencyChanged", "ProviderUnavailable", "ProviderRecovered", "ProviderDeprecated", "ProviderReplaceRequested", "ProviderDeleteRequested", "ProviderDeleted", "ChangePlanned", "ChangeVerified"}

func (s *Scheme) EnableLifecycle() {
	for _, k := range []Kind{
		{Name: "Capability", DesignRef: "concepts/capability.md", Builtin: true, Storage: "global/capabilities/<name>.yaml | systems/<s>/capabilities/<name>.yaml", Spec: map[string]any{"version": "!string", "operations": "![]string", "protocol": "?string", "constraints": "?object"}},
		{Name: "SystemScheme", DesignRef: "concepts/systemscheme.md", Builtin: true, Storage: "systems/<s>/schemes/<name>.yaml", Spec: map[string]any{"dependencies": "?[]{providerRef: ?ref, capabilityRef: ?ref, level: ?string, version: ?string, protocol: ?string, operations: ?[]string}", "workflows": "?object", "source": "?object", "evidence": "?object"}, Relations: map[string]any{"requires": "Capability", "binds": "Provider", "dispatches": "Workflow"}},
		{Name: "ChangeScheme", DesignRef: "concepts/changescheme.md", Storage: "global/change-schemes/<name>.yaml | systems/<s>/change-schemes/<name>.yaml", Spec: map[string]any{"triggers": "![]string", "workflows": "?object", "stages": "?[]string", "mode": "?string"}, Relations: map[string]any{"creates": "ChangePlan"}},
		{Name: "ChangePlan", DesignRef: "concepts/changeplan.md", Storage: "global/change-plans/<name>.yaml | systems/<s>/change-plans/<name>.yaml", Spec: map[string]any{"operation": "!string", "target": "!string", "impact": "?[]string", "schemeRef": "?ref", "digest": "!string"}, Status: map[string]any{"phase": "string", "runs": "[]string"}, Relations: map[string]any{"uses": "ChangeScheme", "runs": "Workflow"}},
	} {
		if _, err := s.Lookup(k.Name); err != nil {
			s.RegisterRuntimeKind(k)
		}
	}
	s.mu.Lock()
	s.lifecycle = true
	s.mu.Unlock()
}
