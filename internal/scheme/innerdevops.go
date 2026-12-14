package scheme

// InnerDevOpsRuntime returns the current immutable Scheme subtree. A root Scheme
// replacement swaps the map while in-flight samplers keep their original snapshot.
func (s *Scheme) InnerDevOpsRuntime() map[string]any {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	spec, _ := s.Spec.Runtime["innerDevOps"].(map[string]any)
	return spec
}
