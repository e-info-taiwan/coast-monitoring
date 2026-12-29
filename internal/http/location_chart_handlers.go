package httpx

import (
	"coast-monitoring/internal/service"
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type locationChartStore interface {
	ReefLocations(context.Context, bool) ([]service.ReefLocation, error)
	SaveReefLocation(context.Context, int, string, string, string) (service.ReefLocation, error)
	LocationDisplay(context.Context, int, bool) (service.LocationDisplay, error)
	SaveLocationChart(context.Context, int, service.LocationChartSettingInput, string) (service.LocationChartSettingInput, error)
	LocationSeries(context.Context, int, service.PublicReefFilter, int, []string) (service.LocationDisplay, error)
}

func (h *PublicHandlers) LocationCharts(w http.ResponseWriter, r *http.Request) {
	admin := strings.HasPrefix(r.URL.Path, "/api/admin/")
	actor := ""
	if admin {
		u, ok := requireReefDataAdmin(w, r, h != nil)
		if !ok {
			return
		}
		actor = u.ID.String()
	}
	if h == nil {
		writeError(w, 503, "地點服務暫時無法使用")
		return
	}
	store, ok := h.Content.(locationChartStore)
	if !ok {
		writeError(w, 503, "地點服務暫時無法使用")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	if strings.HasSuffix(r.URL.Path, "/reef-locations") || strings.HasSuffix(r.URL.Path, "/locations") {
		if r.Method == http.MethodPost {
			var in struct {
				Name string `json:"name"`
			}
			if !decodeAdminJSON(w, r, &in) {
				return
			}
			in.Name = strings.TrimSpace(in.Name)
			if in.Name == "" || len([]rune(in.Name)) > 100 {
				writeError(w, 400, "請填寫 100 字以內的地點名稱")
				return
			}
			out, err := store.SaveReefLocation(ctx, 0, in.Name, "", actor)
			if err != nil {
				writeServiceError(w, err, "")
				return
			}
			writeJSON(w, 201, out)
			return
		}
		out, err := store.ReefLocations(ctx, !admin)
		if err != nil {
			writeServiceError(w, err, "")
			return
		}
		writeJSON(w, 200, out)
		return
	}
	id, ok := reefDataID(w, r)
	if !ok {
		return
	}
	if r.Method == http.MethodPatch {
		if strings.HasSuffix(r.URL.Path, "/charts") {
			var in service.LocationChartSettingInput
			if !decodeAdminJSON(w, r, &in) {
				return
			}
			out, err := store.SaveLocationChart(ctx, id, in, actor)
			if err != nil {
				writeServiceError(w, err, "")
				return
			}
			writeJSON(w, 200, out)
			return
		}
		var in struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		}
		if !decodeAdminJSON(w, r, &in) {
			return
		}
		in.Name = strings.TrimSpace(in.Name)
		if in.Name == "" || len([]rune(in.Name)) > 100 {
			writeError(w, 400, "請填寫 100 字以內的地點名稱")
			return
		}
		out, err := store.SaveReefLocation(ctx, id, in.Name, in.Version, actor)
		if err != nil {
			writeServiceError(w, err, "")
			return
		}
		writeJSON(w, 200, out)
		return
	}
	if strings.HasSuffix(r.URL.Path, "/display") {
		out, err := store.LocationDisplay(ctx, id, admin)
		if err != nil {
			writeServiceError(w, err, "")
			return
		}
		writeJSON(w, 200, out)
		return
	}
	q := r.URL.Query()
	keys := []string{}
	if raw := q.Get("chart_keys"); raw != "" {
		keys = strings.Split(raw, ",")
	}
	// This endpoint has ten presentation charts; the original statistics API is retained.
	for _, key := range []string{"charts", "taxon_ids", "category_keys", "taxon_group", "unit", "size_class", "fish_size_mode", "group_id", "method", "bbox"} {
		if q.Get(key) != "" {
			writeError(w, 400, "地點圖表請使用 chart_keys 與日期／深度／場次篩選")
			return
		}
	}
	parsedQuery := r.URL.Query()
	parsedQuery.Del("year") // annual selection is separate from the history range
	f, err := service.ParsePublicReefFilter(parsedQuery)
	if err != nil {
		writeServiceError(w, err, "")
		return
	}
	if raw := q.Get("site_id"); raw != "" {
		f.SiteID, err = strconv.Atoi(raw)
		if err != nil || f.SiteID <= 0 {
			writeError(w, 400, "無效樣點")
			return
		}
	}
	year := 0
	if raw := q.Get("year"); raw != "" {
		year, err = strconv.Atoi(raw)
		if err != nil || year < 1900 || year > 2100 {
			writeError(w, 400, "調查年度無效")
			return
		}
	}
	out, err := store.LocationSeries(ctx, id, f, year, keys)
	if err != nil {
		writePublicQueryError(w, err, "地點圖表載入失敗")
		return
	}
	if strings.HasSuffix(r.URL.Path, ".csv") {
		all := []service.PublicReefSeries{}
		for _, c := range out.Charts {
			all = append(all, c.Series...)
		}
		writeReefCSV(w, all)
		return
	}
	writeJSON(w, 200, out)
}
