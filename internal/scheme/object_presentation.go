package scheme

import "strings"

// ObjectPresentation returns the renderer declared on the registered kind or
// document type. Older Schemes inherit the built-in display formats.
func (s *Scheme) ObjectPresentation(name string) string {
	kind, err := s.Lookup(name)
	if err == nil && validObjectPresentation(kind.Presentation) {
		return kind.Presentation
	}
	if doc, ok := s.LookupDocType(name); ok && validObjectPresentation(doc.Presentation) {
		return doc.Presentation
	}
	switch name {
	case "ConnectorOps", "ConnectorScheme", "WorkService", "Notification", "Provider", "Ref":
		return "connection"
	case "AttentionReport", "VerifyReport", "DriftReport", "DocumentDiff", "DeploymentReport", "PageAuditReport", "Report":
		return "report"
	case "Doc", "DesignDoc", "Goal", "Rule", "Runbook", "Proposal", "Task", "BugDoc", "DocReview":
		return "markdown"
	}
	if strings.HasSuffix(strings.ToLower(kind.Storage), ".md") {
		return "markdown"
	}
	return "fields"
}

func validObjectPresentation(presentation string) bool {
	switch presentation {
	case "fields", "markdown", "connection", "report":
		return true
	default:
		return false
	}
}
