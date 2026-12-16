package apiserver

import (
	"context"
	"net/http"
)

func WithInnerDevOpsOverview(read func(context.Context) (map[string]any, error)) Option {
	return func(o *options) { o.innerDevOpsOverview = read }
}

func registerInnerDevOpsRoutes(d *deps, mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/inner-devops/overview", func(w http.ResponseWriter, r *http.Request) {
		if d.o == nil || d.o.innerDevOpsOverview == nil {
			writeJSON(w, http.StatusOK, map[string]any{"configured": false})
			return
		}
		state, err := d.o.innerDevOpsOverview(r.Context())
		if err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "内部交付运行回执暂时不可读"})
			return
		}
		writeJSON(w, http.StatusOK, state)
	})
}
