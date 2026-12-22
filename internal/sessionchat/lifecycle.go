package sessionchat

import (
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/lifecycle"
	"net/http"
	"strings"
)

func (s *Service) lifecycleTurn(w http.ResponseWriter, r *http.Request, t *messageTurn) bool {
	if s.Lifecycle == nil {
		return false
	}
	q, matched, err := lifecycle.Command(t.text)
	if !matched {
		return false
	}
	// Declaration bodies can contain sensitive fields. Keep only the command in chat.
	t.text, _, _ = strings.Cut(t.text, "\n")
	reply := ""
	if err == nil {
		if (q.Confirm != "" || q.Task) && !t.mode.AllowsTask() {
			reply = "当前会话仅支持预览。请切换到允许任务的模式。"
		} else {
			reply, err = s.Lifecycle(r, q)
		}
	}
	if err != nil {
		reply = err.Error()
	}
	s.mu.Lock()
	s.recordIntakeLocked(t, "assistant/message", map[string]any{"content": []map[string]any{{"type": "text", "text": reply}}, "model": "core-system-lifecycle", "provider": "intake"})
	s.save(t.sess)
	seq := t.sess.Seq
	s.mu.Unlock()
	writeJSON(w, 200, map[string]any{"ok": true, "seq": seq, "channel": "object", "reply": reply})
	return true
}
