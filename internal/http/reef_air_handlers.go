package httpx

import (
	"coast-monitoring/internal/service"
	"context"
	"net/http"
	"strconv"
)

func (h *AdminHandlers) ReefAirStations(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireReefDataAdmin(w, r, h != nil && h.ReefData != nil); !ok {
		return
	}
	store, ok := h.ReefData.(interface {
		AirStations(context.Context) ([]service.AirStation, error)
	})
	if !ok {
		writeError(w, 503, "氣溫測站未啟用")
		return
	}
	rows, err := store.AirStations(r.Context())
	if err != nil {
		writeServiceError(w, err, "氣溫測站載入失敗")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, rows)
}

func (h *AdminHandlers) ReefAirEnvironment(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireReefDataAdmin(w, r, h != nil && h.ReefData != nil); !ok {
		return
	}
	store, ok := h.ReefData.(interface {
		AirEnvironment(context.Context, int, string, string) (service.ReefEntryEnvironment, error)
	})
	if !ok {
		writeError(w, 503, "氣溫查詢未啟用")
		return
	}
	site, _ := strconv.Atoi(r.URL.Query().Get("site_id"))
	out, err := store.AirEnvironment(r.Context(), site, r.URL.Query().Get("date"), r.URL.Query().Get("time"))
	if err != nil {
		writeServiceError(w, err, "氣溫查詢失敗")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, out)
}
