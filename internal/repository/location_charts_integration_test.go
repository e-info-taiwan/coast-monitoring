package repository

import (
	"coast-monitoring/internal/service"
	"context"
	"encoding/json"
	"math"
	"net/url"
	"os"
	"testing"
)

func TestLocationChartContract(t *testing.T) {
	dsn := os.Getenv("REEF_DATA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("isolated PostgreSQL required")
	}
	ctx := context.Background()
	pool, err := integrationPool(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	scan := func(q string, dst any, args ...any) {
		t.Helper()
		if err := tx.QueryRow(ctx, q, args...).Scan(dst); err != nil {
			t.Fatal(err)
		}
	}
	var loc, s1, s2, v1, v2 int
	scan(`INSERT INTO reef_location(name) VALUES('測試群島') RETURNING id`, &loc)
	scan(`INSERT INTO site(name_zh,site_code,is_approved,reef_location_id) VALUES('群島東','TEST-E',true,$1) RETURNING id`, &s1, loc)
	scan(`INSERT INTO site(name_zh,site_code,is_approved,reef_location_id) VALUES('群島西','TEST-W',true,$1) RETURNING id`, &s2, loc)
	scan(`INSERT INTO survey(site_id,start_date,end_date) VALUES($1,'2024-04-13','2025-06-01') RETURNING id`, &v1, s1)
	scan(`INSERT INTO survey(site_id,start_date,end_date) VALUES($1,'2025-06-01','2025-06-01') RETURNING id`, &v2, s2)
	exec(`INSERT INTO event(survey_id,event_id,survey_date,event_time,depth_m,publication_status) VALUES
 ($1,'loc-early','2024-04-13','na',5,'published'),($1,'loc-late','2024-04-13','14-30',5,'published'),
 ($1,'loc-new','2025-06-01','09-00',10,'published'),($2,'loc-west','2025-06-01','09-00',5,'published'),
 ($2,'loc-draft','2026-06-01','09-00',5,'draft')`, v1, v2)
	var newestLine int
	for _, event := range []string{"loc-early", "loc-late", "loc-new", "loc-west", "loc-draft"} {
		var line int
		scan(`INSERT INTO transect(event_id,method,coral_morphology) VALUES($1,'line','classified') RETURNING id`, &line, event)
		for seg := 1; seg <= 4; seg++ {
			for pos, code := range []string{"HC-a", "HC-b", "HC-c", "SC", "NIA"} {
				exec(`INSERT INTO substrate_point(transect_id,segment,position_m,substrate_code) VALUES($1,$2,$3,$4)`, line, seg, float64((seg-1)*25)+float64(pos)/2, code)
			}
		}
		if event == "loc-new" {
			newestLine = line
		}
	}
	var fish, invert int
	scan(`INSERT INTO transect(event_id,method,fish_size_mode) VALUES('loc-new','belt_fish','split') RETURNING id`, &fish)
	scan(`INSERT INTO transect(event_id,method) VALUES('loc-new','belt_invert') RETURNING id`, &invert)
	for seg := 1; seg <= 4; seg++ {
		exec(`INSERT INTO belt_observation(transect_id,taxon_id,segment,count,record_status) SELECT $1,id,$2::smallint,CASE WHEN size_class='<30cm' THEN 0 ELSE $2::smallint END,'recorded' FROM taxon WHERE name_en='Grouper' AND size_class IS NOT NULL AND NOT is_aggregate`, fish, seg)
		exec(`INSERT INTO belt_observation(transect_id,taxon_id,segment,count,record_status) SELECT $1,id,$2::smallint,CASE WHEN size_class IS NULL THEN 2 ELSE 1 END,'recorded' FROM taxon WHERE name_en='Butterflyfish' AND (size_class IS NULL OR size_class='<5cm')`, fish, seg)
		exec(`INSERT INTO belt_observation(transect_id,taxon_id,segment,count,record_status) SELECT $1,id,$2::smallint,1,'recorded' FROM taxon WHERE name_en='Giant clam' AND NOT is_aggregate`, invert, seg)
		exec(`INSERT INTO impact_observation(transect_id,impact_type_id,segment,raw_value,record_status,source_unit) SELECT $1,id,$2::smallint,$2-1,'recorded','level' FROM impact_type WHERE name_en='Coral damage: boat/anchor'`, invert, seg)
	}
	exec(`UPDATE event SET publication_status='published' WHERE event_id IN ('loc-early','loc-late','loc-new','loc-west')`)
	repo := NewReefDataRepository(tx)
	f, _ := service.ParsePublicReefFilter(url.Values{})
	get := func(year int, keys ...string) service.LocationDisplay {
		t.Helper()
		out, err := repo.LocationSeries(ctx, loc, f, year, keys)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	out := get(0)
	if len(out.Charts) != 11 || out.Year == nil || *out.Year != 2025 || len(out.Years) != 2 {
		t.Fatalf("catalog/year: %+v", out)
	}
	counts := []int{10, 10, 5, 10, 6, 5, 3, 10, 1, 1, 3}
	for i, c := range out.Charts {
		if len(c.Indicators) != counts[i] {
			t.Fatalf("%s indicators %d", c.Key, len(c.Indicators))
		}
	}
	publicIDs := map[string]string{"loc-early": "RC_20240413_TEST-E_na_5", "loc-late": "RC_20240413_TEST-E_1430_5", "loc-new": "RC_20250601_TEST-E_0900_10", "loc-west": "RC_20250601_TEST-W_0900_5"}
	row := func(chart, key, event string) service.PublicReefSeries {
		t.Helper()
		for _, c := range out.Charts {
			if c.Key == chart {
				for _, r := range c.Series {
					if r.Key == key && r.EventID == publicIDs[event] {
						return r
					}
				}
			}
		}
		t.Fatalf("missing %s %s %s", chart, key, event)
		return service.PublicReefSeries{}
	}
	check := func(r service.PublicReefSeries, want float64, n int) {
		t.Helper()
		if r.Value == nil || math.Abs(*r.Value-want) > 1e-8 || r.N != n {
			t.Fatalf("value %v want %g n=%d: %+v", r.Value, want, n, r)
		}
	}
	check(row("fish_density", "grouper_large", "loc-new"), 10, 4)
	combined := row("fish_density", "grouper_large", "loc-new")
	// Segment sums are 4, 8, 12, 16. SD must use these sums, not independent species SDs.
	if combined.SD == nil || combined.SE == nil || math.Abs(*combined.SD-math.Sqrt(80.0/3)) > 1e-8 || math.Abs(*combined.SE-math.Sqrt(80.0/3)/2) > 1e-8 {
		t.Fatalf("combined segment SD/SE: %+v", combined)
	}
	check(row("fish_density", "grouper_small", "loc-new"), 0, 4)
	check(row("fish_density", "butterfly", "loc-new"), 3, 4)
	check(row("fish_size", "butterfly_large", "loc-new"), 2, 4)
	check(row("invert_density", "clam", "loc-new"), 6, 4)
	check(row("impact_level", "anchor", "loc-new"), 1.5, 4)
	check(row("coral_morphology", "A", "loc-new"), 100.0/3, 4)
	check(row("live_coral_history", "live_coral", "loc-early"), 80, 4)
	check(row("algae_history", "NIA", "loc-new"), 20, 4)
	hist := out.Charts[8].Series
	if len(hist) != 4 {
		t.Fatalf("lost independent dates/sites/depths: %d", len(hist))
	}
	if row("live_coral_history", "live_coral", "loc-early").Time != nil || row("live_coral_history", "live_coral", "loc-late").Time == nil || *row("live_coral_history", "live_coral", "loc-late").Time != "14:30" {
		t.Fatal("event time identity lost")
	}
	// The PRD year range must not intersect an implicit latest-year filter.
	// Keep each event separate, including two observations on the same day.
	for _, tc := range []struct {
		name, query     string
		legacyYear      int
		annual, history []string
		responseYear    int
	}{
		{"single year", "from_year=2024&to_year=2024", 0, []string{"loc-early", "loc-late"}, []string{"loc-early", "loc-late"}, 2024},
		{"multiple years", "from_year=2024&to_year=2025", 0, []string{"loc-early", "loc-late", "loc-new", "loc-west"}, []string{"loc-early", "loc-late", "loc-new", "loc-west"}, 0},
		{"upper bound only", "to_year=2024", 0, []string{"loc-early", "loc-late"}, []string{"loc-early", "loc-late"}, 0},
		{"lower bound only", "from_year=2024", 0, []string{"loc-early", "loc-late", "loc-new", "loc-west"}, []string{"loc-early", "loc-late", "loc-new", "loc-west"}, 0},
		{"explicit full range", "from_year=1900&to_year=2100", 0, []string{"loc-early", "loc-late", "loc-new", "loc-west"}, []string{"loc-early", "loc-late", "loc-new", "loc-west"}, 0},
		{"no published data", "from_year=2026&to_year=2026", 0, nil, nil, 2026},
		{"date intersection", "from_year=2024&to_year=2024&survey_date=2025-06-01", 0, nil, nil, 2024},
		{"explicit old date", "survey_date=2024-04-13", 0, []string{"loc-early", "loc-late"}, []string{"loc-early", "loc-late"}, 0},
		{"event collection", "event_ids=loc-early,loc-new", 0, []string{"loc-early", "loc-new"}, []string{"loc-early", "loc-new"}, 0},
		{"legacy year", "", 2024, []string{"loc-early", "loc-late"}, []string{"loc-early", "loc-late", "loc-new", "loc-west"}, 2024},
		{"legacy year intersection", "from_year=2024&to_year=2024", 2025, nil, []string{"loc-early", "loc-late"}, 2025},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q, err := url.ParseQuery(tc.query)
			if err != nil {
				t.Fatal(err)
			}
			filter, err := service.ParsePublicReefFilter(q)
			if err != nil {
				t.Fatal(err)
			}
			result, err := repo.LocationSeries(ctx, loc, filter, tc.legacyYear, []string{"substrate_cover", "live_coral_history"})
			if err != nil {
				t.Fatal(err)
			}
			actualYear := 0
			if result.Year != nil {
				actualYear = *result.Year
			}
			if actualYear != tc.responseYear {
				t.Fatalf("response year = %d, want %d (0 means no single year)", actualYear, tc.responseYear)
			}
			if len(result.Charts) != 2 {
				t.Fatalf("charts: %d", len(result.Charts))
			}
			for i, expected := range [][]string{tc.annual, tc.history} {
				counts := map[string]int{}
				for _, row := range result.Charts[i].Series {
					counts[row.EventID]++
				}
				if len(counts) != len(expected) {
					t.Fatalf("%s events = %v, want %v", result.Charts[i].Key, counts, expected)
				}
				perEvent := 1
				if i == 0 {
					perEvent = 10
				}
				for _, event := range expected {
					if counts[publicIDs[event]] != perEvent {
						t.Fatalf("%s %s: %d rows, want %d", result.Charts[i].Key, event, counts[publicIDs[event]], perEvent)
					}
				}
			}
		})
	}
	// Missing size members must invalidate the combined segment, never count it as zero.
	exec(`UPDATE belt_observation SET count=NULL,record_status='not_recorded' WHERE transect_id=$1 AND segment=1 AND taxon_id=(SELECT id FROM taxon WHERE name_en='Giant clam' AND size_class='<10 cm')`, invert)
	out = get(2025)
	check(row("invert_density", "clam", "loc-new"), 6, 3)
	// New unrelated taxa cannot grow the fixed chart catalog.
	exec(`INSERT INTO taxon(taxon_group,name_zh,name_en) VALUES('fish','新物種','New species')`)
	out = get(2024)
	if len(out.Charts[0].Series) != 20 || len(out.Charts[8].Series) != 4 {
		t.Fatal("annual/history scopes mixed")
	}
	// Updated data and publication withdrawals are immediately reflected.
	exec(`UPDATE substrate_point SET substrate_code='RC' WHERE transect_id=$1 AND substrate_code='NIA'`, newestLine)
	out = get(2025)
	check(row("algae_history", "NIA", "loc-new"), 0, 4)
	exec(`UPDATE event SET publication_status='archived' WHERE event_id='loc-west'`)
	out = get(2025)
	if len(out.Charts[8].Series) != 3 {
		t.Fatal("withdrawn data remained")
	}
	f.SiteID = s2
	out = get(2025)
	for _, c := range out.Charts {
		if len(c.Series) != 0 {
			t.Fatal("site filter leaked")
		}
	}
	f.SiteID = 0
	var actor string
	scan(`INSERT INTO users(email,name,role) VALUES('location-test@example.invalid','Test','admin') RETURNING id::text`, &actor)
	setting, err := repo.SaveLocationChart(ctx, loc, service.LocationChartSettingInput{ChartKey: "algae_history", Visible: false}, actor)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = repo.SaveLocationChart(ctx, loc, service.LocationChartSettingInput{ChartKey: "algae_history", Visible: true}, actor); err != service.ErrConflict {
		t.Fatal("stale save allowed", err)
	}
	out = get(2025)
	if len(out.Charts) != 10 {
		t.Fatal("hidden chart leaked")
	}
	setting.Visible = true
	if _, err = repo.SaveLocationChart(ctx, loc, setting, actor); err != nil {
		t.Fatal(err)
	}
	if _, err = repo.LocationSeries(ctx, loc, f, 2025, []string{"bad"}); err == nil {
		t.Fatal("unknown chart accepted")
	}
	saved, err := repo.UpdateSite(ctx, s1, service.ReefDataSiteInput{ReefLocationID: &loc})
	if err != nil || saved.ReefLocationID == nil || *saved.ReefLocationID != loc {
		t.Fatal(saved, err)
	}
	raw, _ := json.Marshal(saved)
	if !json.Valid(raw) {
		t.Fatal("invalid site response")
	}
}
