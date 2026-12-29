package httpx

import (
	"coast-monitoring/internal/service"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type PublicReefService interface {
	PublicSites(context.Context, service.PublicReefFilter) ([]json.RawMessage, error)
	PublicSeries(context.Context, int, service.PublicReefFilter) ([]service.PublicReefSeries, error)
	SetPublication(context.Context, int, string, string) error
}
type PublicContentService interface {
	PublicAudit(context.Context) ([]json.RawMessage, error)
	ListContent(context.Context, string, bool) ([]service.PublicContent, error)
	SaveContent(context.Context, int, service.PublicContentInput, string) (service.PublicContent, error)
}

type PublicHandlers struct {
	Reef    PublicReefService
	Content PublicContentService
}

func (h *PublicHandlers) ready(w http.ResponseWriter) bool {
	if h == nil || h.Reef == nil {
		writeError(w, 503, "公開資料服務暫時無法使用")
		return false
	}
	return true
}
func (h *PublicHandlers) Sites(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w) {
		return
	}
	f, err := service.ParsePublicReefFilter(r.URL.Query())
	if err != nil {
		writeServiceError(w, err, "")
		return
	}
	data, err := h.Reef.PublicSites(r.Context(), f)
	if err != nil {
		writeServiceError(w, err, "樣點載入失敗")
		return
	}
	writeJSON(w, 200, data)
}
func (h *PublicHandlers) Series(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	r = r.WithContext(ctx)
	if !h.ready(w) {
		return
	}
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil || id <= 0 {
		writeError(w, 400, "無效樣點")
		return
	}
	f, err := service.ParsePublicReefFilter(r.URL.Query())
	if r.URL.Query().Get("charts") == "" && len(f.ChartKeys) == 0 && len(f.TaxonIDs) == 0 && f.TaxonGroup == "" && f.SizeClass == "" && f.FishSizeMode == "" && f.GroupID == 0 {
		f.ChartKeys = service.PresentationChartKeys
	}
	if err != nil {
		writeServiceError(w, err, "")
		return
	}
	var page *service.ReefSeriesPage
	if !strings.HasSuffix(r.URL.Path, ".csv") {
		if pager, ok := h.Reef.(interface {
			PublicSeriesPage(context.Context, int, service.PublicReefFilter, int) (service.ReefSeriesPage, error)
		}); ok {
			n := 0
			if raw := r.URL.Query().Get("page"); raw != "" {
				var e error
				n, e = strconv.Atoi(raw)
				if e != nil || n < 0 || n > 100000 {
					writeError(w, 400, "無效頁碼")
					return
				}
			}
			p, e := pager.PublicSeriesPage(r.Context(), id, f, n)
			if e != nil {
				writePublicQueryError(w, e, "觀測分頁載入失敗")
				return
			}
			page = &p
			f.Depth = p.Depth
			f.EventIDs = p.EventIDs
			if len(p.EventIDs) == 0 {
				writeJSON(w, 200, map[string]any{"site_id": id, "filters": f, "pagination": page, "series": []service.PublicReefSeries{}, "availability": false})
				return
			}
		}
	}
	data, err := h.Reef.PublicSeries(r.Context(), id, f)
	if err != nil {
		writePublicQueryError(w, err, "圖表資料載入失敗")
		return
	}
	if strings.HasSuffix(r.URL.Path, ".csv") {
		writeReefCSV(w, data)
		return
	}
	observations := []service.PublicObservationInfo{}
	if store, ok := h.Reef.(interface {
		PublicObservationInfo(context.Context, int, []string) ([]service.PublicObservationInfo, error)
	}); ok {
		ids := []string{}
		seen := map[string]bool{}
		for _, row := range data {
			if !seen[row.EventID] {
				ids = append(ids, row.EventID)
				seen[row.EventID] = true
			}
		}
		observations, err = store.PublicObservationInfo(r.Context(), id, ids)
		if err != nil {
			writePublicQueryError(w, err, "調查資訊載入失敗")
			return
		}
	}
	writeJSON(w, 200, map[string]any{"site_id": id, "filters": f, "pagination": page, "series": data, "availability": len(data) > 0, "observations": observations})
}
func (h *PublicHandlers) Compare(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	r = r.WithContext(ctx)
	if !h.ready(w) {
		return
	}
	selections, err := service.ParseReefComparison(r.URL.Query())
	if err != nil {
		writeServiceError(w, err, "")
		return
	}
	f, err := service.ParsePublicReefFilter(r.URL.Query())
	if r.URL.Query().Get("charts") == "" && len(f.ChartKeys) == 0 && len(f.TaxonIDs) == 0 && f.TaxonGroup == "" && f.SizeClass == "" && f.FishSizeMode == "" && f.GroupID == 0 {
		f.ChartKeys = service.PresentationChartKeys
	}
	if err != nil {
		writeServiceError(w, err, "")
		return
	}
	results := []any{}
	all := []service.PublicReefSeries{}
	for _, selection := range selections {
		id := selection.SiteID
		selectedFilter := f
		if selection.Depth != nil {
			selectedFilter.Depth = selection.Depth
		}
		data, e := h.Reef.PublicSeries(r.Context(), id, selectedFilter)
		if e != nil {
			writePublicQueryError(w, e, "比較載入失敗")
			return
		}
		results = append(results, map[string]any{"site_id": id, "depth_m": selectedFilter.Depth, "series": data, "availability": len(data) > 0})
		all = append(all, data...)
	}
	if strings.HasSuffix(r.URL.Path, ".csv") {
		writeReefCSV(w, all)
		return
	}
	writeJSON(w, 200, map[string]any{"filters": f, "sites": results})
}
func writeReefCSV(w http.ResponseWriter, data []service.PublicReefSeries) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="reef-check.csv"`)
	_, _ = w.Write([]byte{0xef, 0xbb, 0xbf})
	c := csv.NewWriter(w)
	defer c.Flush()
	_ = c.Write([]string{"site_id", "site_name", "event_id", "survey_date", "event_time", "depth_m", "chart", "key", "name", "size_class", "fish_size_mode", "value", "unit", "total", "mean", "sd", "se", "n", "calculation_status", "missing_reason", "data_updated_at", "density_per_100m2", "unit_label", "taxon_id", "taxon_group", "chart_key", "activity_id", "activity_type", "method"})
	num := func(v *float64) string {
		if v == nil {
			return ""
		}
		return strconv.FormatFloat(*v, 'f', -1, 64)
	}
	for _, a := range data {
		mode := ""
		if a.Mode != nil {
			mode = *a.Mode
		}
		cells := []string{strconv.Itoa(a.SiteID), a.SiteName, a.EventID, a.Date, optionalString(a.Time), strconv.FormatFloat(a.Depth, 'f', -1, 64), a.Chart, a.Key, a.Name, optionalString(a.Size), mode, num(a.Value), a.Unit, num(a.Total), num(a.Mean), num(a.SD), num(a.SE), strconv.Itoa(a.N), a.Status, a.MissingReason, a.UpdatedAt, num(a.DensityPer100M2), a.UnitLabel}
		taxonID := ""
		if a.TaxonID != nil {
			taxonID = strconv.Itoa(*a.TaxonID)
		}
		activityID := ""
		if a.ActivityID != nil {
			activityID = strconv.Itoa(*a.ActivityID)
		}
		cells = append(cells, taxonID, a.TaxonGroup, a.ChartKey, activityID, a.ActivityType, a.Method)
		for i, v := range cells {
			if len(v) > 0 && strings.ContainsAny(v[:1], "=+-@\t\r") {
				cells[i] = "'" + v
			}
		}
		_ = c.Write(cells)
	}
}
func (h *PublicHandlers) Publish(w http.ResponseWriter, r *http.Request) {
	actor, ok := requireReefDataAdmin(w, r, h != nil && h.Reef != nil)
	if !ok {
		return
	}
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil || id <= 0 {
		writeError(w, 400, "無效場次")
		return
	}
	var req struct {
		Status  string `json:"publication_status"`
		Version string `json:"version"`
		Confirm bool   `json:"confirm"`
	}
	if !decodeAdminJSON(w, r, &req) {
		return
	}
	if req.Status == "archived" && !req.Confirm {
		writeError(w, 400, "封存需二次確認")
		return
	}
	if store, ok := h.Reef.(interface {
		SetReviewedPublication(context.Context, int, string, string, string) error
	}); ok && req.Status == "published" {
		err = store.SetReviewedPublication(r.Context(), id, req.Status, actor.ID.String(), req.Version)
	} else {
		err = h.Reef.SetPublication(r.Context(), id, req.Status, actor.ID.String())
	}
	if err != nil {
		writeServiceError(w, err, "發布失敗")
		return
	}
	writeJSON(w, 200, map[string]any{"id": id, "publication_status": req.Status})
}

func (h *PublicHandlers) Contents(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if h == nil || h.Content == nil {
		writeError(w, 503, "內容服務暫時無法使用")
		return
	}
	public := !strings.HasPrefix(r.URL.Path, "/api/admin/")
	kind := chi.URLParam(r, "kind")
	if !public {
		if _, ok := requireReefDataAdmin(w, r, true); !ok {
			return
		}
	}
	data, err := h.Content.ListContent(r.Context(), kind, public)
	if err != nil {
		writeServiceError(w, err, "內容載入失敗")
		return
	}
	writeJSON(w, 200, data)
}
func (h *PublicHandlers) SaveContent(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	actor, ok := requireReefDataAdmin(w, r, h != nil && h.Content != nil)
	if !ok {
		return
	}
	var input service.PublicContentInput
	if !decodeAdminJSON(w, r, &input) {
		return
	}
	input.Kind = chi.URLParam(r, "kind")
	id := 0
	if v := chi.URLParam(r, "id"); v != "" {
		var err error
		id, err = strconv.Atoi(v)
		if err != nil || id <= 0 {
			writeError(w, 400, "無效內容編號")
			return
		}
	}
	data, err := h.Content.SaveContent(r.Context(), id, input, actor.ID.String())
	if err != nil {
		writeServiceError(w, err, "內容儲存失敗")
		return
	}
	status := 200
	if id == 0 {
		status = 201
	}
	writeJSON(w, status, data)
}

func (h *PublicHandlers) Audit(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireReefDataAdmin(w, r, h != nil && h.Content != nil); !ok {
		return
	}
	data, err := h.Content.PublicAudit(r.Context())
	if err != nil {
		writeServiceError(w, err, "稽核紀錄載入失敗")
		return
	}
	writeJSON(w, 200, data)
}

func optionalString(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}
func writePublicQueryError(w http.ResponseWriter, err error, fallback string) {
	var pgerr *pgconn.PgError
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) || (errors.As(err, &pgerr) && pgerr.Code == "57014") {
		writeError(w, 504, "圖表資料查詢逾時")
		return
	}
	writeServiceError(w, err, fallback)
}
