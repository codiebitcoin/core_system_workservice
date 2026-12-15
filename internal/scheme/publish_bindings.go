package scheme

import (
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// PublishBinding authorizes specific objects for one output destination of the active root Scheme.
type PublishBinding struct {
	Remote            string   `yaml:"remote"`
	ReleaseRepository string   `yaml:"releaseRepository,omitempty"`
	Objects           []string `yaml:"objects"`
}

func readPublishBindings(runtime map[string]any) ([]PublishBinding, error) {
	value, ok := runtime["publishBindings"]
	if !ok {
		return nil, nil
	}
	raw, err := yaml.Marshal(value)
	if err != nil {
		return nil, err
	}
	var bindings []PublishBinding
	decoder := yaml.NewDecoder(strings.NewReader(string(raw)))
	decoder.KnownFields(true)
	if err := decoder.Decode(&bindings); err != nil {
		return nil, fmt.Errorf("scheme: publishBindings: %w", err)
	}
	for i, binding := range bindings {
		if binding.Remote != strings.TrimSpace(binding.Remote) || strings.HasPrefix(binding.Remote, "-") ||
			len(binding.Objects) == 0 {
			return nil, fmt.Errorf("scheme: invalid publish binding %d", i+1)
		}
		if binding.ReleaseRepository != "" {
			owner, repo, ok := strings.Cut(binding.ReleaseRepository, "/")
			if !ok || owner == "" || repo == "" || strings.Contains(repo, "/") || binding.Remote == "" {
				return nil, fmt.Errorf("scheme: invalid release target in publish binding %d", i+1)
			}
		}
		for _, ref := range binding.Objects {
			parts := strings.Split(ref, "/")
			if len(parts) < 3 || len(parts) > 4 || strings.ContainsAny(ref, "*?#\\ \t\r\n") {
				return nil, fmt.Errorf("scheme: publish binding %d requires exact kind/scope/name refs", i+1)
			}
			for _, part := range parts {
				if part == "" || part == "." || part == ".." {
					return nil, fmt.Errorf("scheme: invalid object ref in publish binding %d", i+1)
				}
			}
		}
	}
	return bindings, nil
}

// PublishObjects resolves a destination from the current root. An empty result grants nothing.
func (s *Scheme) PublishObjects(remote, releaseRepository string) (map[string]bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	bindings, err := readPublishBindings(s.Spec.Runtime)
	if err != nil {
		return nil, err
	}
	objects := make(map[string]bool)
	for _, binding := range bindings {
		if binding.Remote != remote || releaseRepository != "" && binding.ReleaseRepository != releaseRepository {
			continue
		}
		for _, ref := range binding.Objects {
			objects[ref] = true
		}
	}
	return objects, nil
}
