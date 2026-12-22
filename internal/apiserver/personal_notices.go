package apiserver

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
)

// Workflow writers publish a small, atomic snapshot per recipient. The
// authenticated identity alone selects the file. No outbound notification.
type personalNotice struct {
	ID    string `json:"id"`
	User  string `json:"user"`
	Title string `json:"title"`
	Text  string `json:"text"`
	URL   string `json:"url"`
	At    string `json:"at"`
}

func privateNotices(dir, user string) ([]personalNotice, error) {
	list := []personalNotice{}
	if dir == "" || user == "" {
		return list, nil
	}
	f, err := os.Open(filepath.Join(dir, fmt.Sprintf("%x.json", sha256.Sum256([]byte(user)))))
	if os.IsNotExist(err) {
		return list, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var items []personalNotice
	if err = json.NewDecoder(io.LimitReader(f, 512<<10)).Decode(&items); err != nil {
		return nil, err
	}
	for _, item := range items {
		if item.User == user && item.ID != "" && item.Title != "" {
			list = append(list, item)
		}
		if len(list) == 100 {
			break
		}
	}
	return list, nil
}
func personalNotices(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if !authenticatedSubject(r) {
		writeJSON(w, 403, map[string]string{"error": "请先登录"})
		return
	}
	items, err := privateNotices(os.Getenv("CORE_CONSOLE_NOTICE_DIR"), subjectFrom(r, nil).User)
	if err != nil {
		writeJSON(w, 503, map[string]string{"error": "站内通知暂不可用"})
		return
	}
	writeJSON(w, 200, map[string]any{"items": items})
}
