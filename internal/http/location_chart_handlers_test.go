package httpx

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"coast-monitoring/internal/policy"
	"coast-monitoring/internal/service"
	"github.com/go-chi/chi/v5"
)

type locationChartFake struct {
	PublicContentService
	locationChartStore
	filters  []service.PublicReefFilter
	years    []int
	keys     [][]string
	deadline time.Time
	err      error
}

func (f *locationChartFake) LocationSeries(ctx context.Context, id int, filter service.PublicReefFilter, year int, keys []string) (service.LocationDisplay, error) {
	f.filters = append(f.filters, filter)
	f.years = append(f.years, year)
	f.keys = append(f.keys, keys)
	f.deadline, _ = ctx.Deadline()
	zero := 0.0
	return service.LocationDisplay{Location: service.ReefLocation{ID: id}, Charts: []service.LocationChart{{Key: "algae_history", Series: []service.PublicReefSeries{
		{SiteID: 102, EventID: "recorded", Chart: "algae_history", Key: "NIA", Unit: "percent", Value: &zero, Mean: &zero, N: 4, Status: "ok", UpdatedAt: "2026-11-05T01:00:00Z"},
		{SiteID: 102, EventID: "missing", Chart: "algae_history", Key: "NIA", Unit: "percent", N: 0, Status: "not_calculable", MissingReason: "未記錄", UpdatedAt: "2026-11-05T01:00:00Z"},
	}}}}, f.err
}

func TestLocationChartJSONCSVFiltersAndFailures(t *testing.T) {
	fake := &locationChartFake{}
	h := &PublicHandlers{Content: fake}
	router := chi.NewRouter()
	router.Get("/locations/{id}/series", h.LocationCharts)
	router.Get("/locations/{id}/export.csv", h.LocationCharts)
	query := "?from_year=2024&to_year=2024&site_id=102&chart_keys=algae_history&depth_m=5&event_ids=recorded,missing"
	for _, path := range []string{"/locations/7/series", "/locations/7/export.csv"} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest("GET", path+query, nil))
		if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%d %s", rec.Code, rec.Body.String())
		}
		if strings.HasSuffix(path, ".csv") {
			rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(rec.Body.String(), "\ufeff"))).ReadAll()
			if err != nil {
				t.Fatal(err)
			}
			if len(rows) != 3 {
				t.Fatalf("CSV rows: %v", rows)
			}
			col := map[string]int{}
			for i, name := range rows[0] {
				col[name] = i
			}
			if rows[1][col["value"]] != "0" || rows[2][col["value"]] != "" || rows[2][col["missing_reason"]] != "未記錄" || rows[1][col["data_updated_at"]] != "2026-11-05T01:00:00Z" {
				t.Fatalf("CSV null/zero/provenance lost: %v", rows)
			}
		} else {
			var data service.LocationDisplay
			if err := json.Unmarshal(rec.Body.Bytes(), &data); err != nil {
				t.Fatal(err)
			}
			if data.Location.ID != 7 || data.Charts[0].Series[0].Value == nil || data.Charts[0].Series[1].Value != nil {
				t.Fatal("JSON null/zero lost")
			}
		}
	}
	if !reflect.DeepEqual(fake.filters[0], fake.filters[1]) || fake.filters[0].SiteID != 102 || fake.filters[0].FromYear != 2024 || fake.filters[0].ToYear != 2024 || !fake.filters[0].YearRangeSet || fake.years[0] != 0 || fake.years[1] != 0 || !reflect.DeepEqual(fake.keys[0], []string{"algae_history"}) {
		t.Fatal("JSON/CSV filters differ")
	}
	if time.Until(fake.deadline) > 20*time.Second || time.Until(fake.deadline) < 19*time.Second {
		t.Fatal("missing query deadline")
	}
	for _, query := range []string{"year=bad", "site_id=0", "charts=taxa", "taxon_ids=42", "depth_m=bad", "from_year=bad", "to_year=2101", "from_year=2025&to_year=2024"} {
		for _, path := range []string{"/locations/7/series", "/locations/7/export.csv"} {
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest("GET", path+"?"+query, nil))
			if rec.Code != 400 {
				t.Fatalf("%s?%s: %d", path, query, rec.Code)
			}
		}
	}
	fake.err = context.DeadlineExceeded
	for _, path := range []string{"/locations/7/series", "/locations/7/export.csv"} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != 504 {
			t.Fatalf("timeout became success: %d", rec.Code)
		}
	}
}

func TestLocationChartYearRangeForwarding(t *testing.T) {
	for _, tc := range []struct {
		query                string
		from, to, legacyYear int
		explicit             bool
	}{
		{"", 1900, 2100, 0, false},
		{"from_year=2024&to_year=2025", 2024, 2025, 0, true},
		{"to_year=2024", 1900, 2024, 0, true},
		{"from_year=2024", 2024, 2100, 0, true},
		{"from_year=1900&to_year=2100", 1900, 2100, 0, true},
		{"year=2024", 1900, 2100, 2024, false},
		{"year=2025&from_year=2024&to_year=2024", 2024, 2024, 2025, true},
	} {
		t.Run(tc.query, func(t *testing.T) {
			fake := &locationChartFake{}
			h := &PublicHandlers{Content: fake}
			router := chi.NewRouter()
			router.Get("/locations/{id}/series", h.LocationCharts)
			router.Get("/locations/{id}/export.csv", h.LocationCharts)
			for _, path := range []string{"/locations/7/series", "/locations/7/export.csv"} {
				rec := httptest.NewRecorder()
				router.ServeHTTP(rec, httptest.NewRequest("GET", path+"?"+tc.query, nil))
				if rec.Code != 200 {
					t.Fatalf("%s: %d %s", path, rec.Code, rec.Body.String())
				}
			}
			if len(fake.filters) != 2 || !reflect.DeepEqual(fake.filters[0], fake.filters[1]) {
				t.Fatal("JSON/CSV filters differ")
			}
			f := fake.filters[0]
			if f.FromYear != tc.from || f.ToYear != tc.to || f.YearRangeSet != tc.explicit || fake.years[0] != tc.legacyYear || fake.years[1] != tc.legacyYear {
				t.Fatalf("range/legacy year changed: %+v %v", f, fake.years)
			}
		})
	}
}

func TestLocationChartAdminRequiresStaff(t *testing.T) {
	h := &PublicHandlers{Content: &locationChartFake{}}
	for _, role := range []policy.Role{policy.RoleVolunteer} {
		rec := httptest.NewRecorder()
		h.LocationCharts(rec, dataHandlerRequest("PATCH", "/api/admin/reef-locations/7/charts", `{"chart_key":"algae_history","is_visible":true}`, role))
		if rec.Code != 403 {
			t.Fatalf("volunteer write: %d", rec.Code)
		}
	}
	rec := httptest.NewRecorder()
	h.LocationCharts(rec, httptest.NewRequest("GET", "/api/admin/reef-locations", nil))
	if rec.Code != 401 {
		t.Fatal("anonymous access allowed")
	}
}
