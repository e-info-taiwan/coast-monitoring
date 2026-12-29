package httpx

import (
	"context"
	"encoding/json"
	"net/http"
)

func (h *AdminHandlers) ReefImportSiteMatches(w http.ResponseWriter, r *http.Request) {
	actor, ok := requireReefDataAdmin(w, r, h != nil && h.ReefData != nil)
	if !ok {
		return
	}
	store, ok := h.ReefData.(interface {
		ImportSiteReviews(context.Context) ([]json.RawMessage, error)
		ResolveImportSite(context.Context, int, int, string, string) error
	})
	if !ok {
		writeError(w, 503, "匯入核對尚未啟用")
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	if r.Method == http.MethodGet {
		rows, err := store.ImportSiteReviews(r.Context())
		if err != nil {
			writeServiceError(w, err, "")
			return
		}
		writeJSON(w, 200, rows)
		return
	}
	id, ok := reefDataID(w, r)
	if !ok {
		return
	}
	var in struct {
		SiteID  int    `json:"site_id"`
		Version string `json:"version"`
	}
	if !decodeAdminJSON(w, r, &in) {
		return
	}
	if err := store.ResolveImportSite(r.Context(), id, in.SiteID, in.Version, actor.ID.String()); err != nil {
		writeServiceError(w, err, "")
		return
	}
	writeJSON(w, 200, map[string]bool{"saved": true})
}
func (h *AdminHandlers) ReefEventIdentity(w http.ResponseWriter, r *http.Request) {
	actor, ok := requireReefDataAdmin(w, r, h != nil && h.ReefData != nil)
	if !ok {
		return
	}
	store, ok := h.ReefData.(interface {
		ResolveEventIdentity(context.Context, int, int, string, string) error
	})
	if !ok {
		writeError(w, 503, "氣瓶歸屬核對尚未啟用")
		return
	}
	id, ok := reefDataID(w, r)
	if !ok {
		return
	}
	var in struct {
		Target  int    `json:"target_event_id"`
		Version string `json:"version"`
	}
	if !decodeAdminJSON(w, r, &in) {
		return
	}
	if err := store.ResolveEventIdentity(r.Context(), id, in.Target, in.Version, actor.ID.String()); err != nil {
		writeServiceError(w, err, "")
		return
	}
	writeJSON(w, 200, map[string]bool{"saved": true})
}
