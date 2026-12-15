package sessionchat

import "embed"

//go:embed mode_design/*.md
var modeDesignDocs embed.FS

// DesignDocs returns the bundled Markdown for modes in this session's route.
func (r ModeRoute) DesignDocs() map[string]string {
	docs := make(map[string]string, len(r.Modes))
	for _, mode := range r.Modes {
		if content, err := modeDesignDocs.ReadFile("mode_design/" + mode.Name + ".md"); err == nil {
			docs[mode.Name] = string(content)
		}
	}
	return docs
}
