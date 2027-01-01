package repository

import (
	"archive/zip"
	"bytes"
	"coast-monitoring/internal/service"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"testing"
)

func TestCustomerBackendRosterHistoryStatisticsAndArchives(t *testing.T) {
	dsn := os.Getenv("REEF_DATA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("isolated database required")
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
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(sql string, args ...any) { t.Helper(); _, err := tx.Exec(ctx, sql, args...); must(err) }
	scan := func(sql string, dst any, args ...any) { t.Helper(); must(tx.QueryRow(ctx, sql, args...).Scan(dst)) }
	var site, empty, hidden, loc1, loc2, survey int
	scan(`INSERT INTO site(name_zh,name_en,site_code,is_approved,historical_aliases,site_defaults) VALUES('規格站','Spec site','SPEC',true,ARRAY['PrivateAlias'],'{"country":"Taiwan","email":"private@example.invalid"}') RETURNING id`, &site)
	scan(`INSERT INTO site(name_zh,site_code,is_approved) VALUES('無資料核定站','SPEC0',true) RETURNING id`, &empty)
	scan(`INSERT INTO site(name_zh,site_code) VALUES('未核定站','SPECX') RETURNING id`, &hidden)
	scan(`INSERT INTO reef_location(name) VALUES('規格單站群') RETURNING id`, &loc1)
	scan(`INSERT INTO reef_location(name) VALUES('規格多站群') RETURNING id`, &loc2)
	exec(`INSERT INTO reef_location_site VALUES($1,$3),($2,$3)`, loc1, loc2, site)
	scan(`INSERT INTO survey(site_id,start_date,end_date) VALUES($1,'2020-01-01','2020-12-31') RETURNING id`, &survey, site)
	exec(`INSERT INTO event(survey_id,event_id,survey_date,event_time,depth_m,publication_status,site_snapshot) SELECT $1,'spec-'||n,'2020-01-01'::date+n,'na',5,'published','{"country":"Historic country"}' FROM generate_series(1,125) n`, survey)
	exec(`INSERT INTO event(survey_id,event_id,survey_date,event_time,depth_m,publication_status) VALUES($1,'spec-draft','2020-07-01','na',5,'draft'),($1,'spec-deep','2020-07-01','na',10,'published')`, survey)
	var first, last, line int
	scan(`SELECT id FROM event WHERE event_id='spec-1'`, &first)
	scan(`SELECT id FROM event WHERE event_id='spec-125'`, &last)
	scan(`INSERT INTO transect(event_id,method) VALUES('spec-1','line') RETURNING id`, &line)
	// 10/40 and 10/20 => 20/60. SI(HC-a) counts as SI, never surface HC.
	exec(`INSERT INTO substrate_point(transect_id,segment,position_m,substrate_code) SELECT $1,1,n*0.5,CASE WHEN n<10 THEN 'HC-a' ELSE 'SI(HC-a)' END FROM generate_series(0,39) n`, line)
	exec(`INSERT INTO substrate_point(transect_id,segment,position_m,substrate_code) SELECT $1,2,25+n*0.5,CASE WHEN n<10 THEN 'HC-b' ELSE 'NA' END FROM generate_series(0,39) n`, line)
	// Ten RC points complete the second segment's twenty valid observations.
	exec(`UPDATE substrate_point SET substrate_code='RC' WHERE transect_id=$1 AND segment=2 AND position_m BETWEEN 30 AND 34.5`, line)
	exec(`UPDATE event SET publication_status='published' WHERE id=$1`, first)
	repo := NewReefDataRepository(tx)
	f, _ := service.ParsePublicReefFilter(nil)
	roster, err := repo.PublicSites(ctx, f)
	must(err)
	found := map[int]map[string]any{}
	for _, raw := range roster {
		var v map[string]any
		must(json.Unmarshal(raw, &v))
		found[int(v["id"].(float64))] = v
		if bytes.Contains(raw, []byte("site_defaults")) || bytes.Contains(raw, []byte("PrivateAlias")) || bytes.Contains(raw, []byte("private@example.invalid")) {
			t.Fatal("public roster leaked private fields")
		}
	}
	if _, ok := found[hidden]; ok {
		t.Fatal("unapproved site exposed")
	}
	if found[empty]["event_count"] != float64(0) || found[empty]["latest_survey_date"] != nil {
		t.Fatal("empty approved site lost or fabricated")
	}
	if len(found[site]["reef_locations"].([]any)) != 2 || found[site]["event_count"] != float64(126) {
		t.Fatal("M:N duplicated observations or lost membership")
	}
	page, err := repo.PublicSeriesPage(ctx, site, f, 0)
	must(err)
	if page.Total != 125 || len(page.EventIDs) != 10 || !page.HasNext || page.Depth == nil || *page.Depth != 5 || page.EventIDs[0] != "RC_20200505_SPEC_na_5" {
		t.Fatalf("event pagination: %+v", page)
	}
	selected, err := repo.Event(ctx, first)
	must(err)
	history, err := repo.ReportHistory(ctx, []service.ReefDataDetail{selected})
	must(err)
	if len(history) != 125 {
		t.Fatalf("history truncated or included unselected drafts/depths: %d", len(history))
	}
	for _, d := range history {
		if d.Event.EventID == "spec-draft" || d.Event.EventID == "spec-deep" {
			t.Fatal("history scope leaked")
		}
	}
	verify := func(rows []service.PublicReefSeries, key string) {
		t.Helper()
		for _, r := range rows {
			if r.Key == key {
				if r.Value == nil || math.Abs(*r.Value-100.0/3) > 1e-10 || r.Mean == nil || math.Abs(*r.Mean-*r.Value) > 1e-10 || r.N != 2 {
					t.Fatalf("wrong pooled cover: %+v", r)
				}
				return
			}
		}
		t.Fatal("missing cover")
	}
	f.EventID = "spec-1"
	legacy, err := repo.PublicSeries(ctx, site, f)
	must(err)
	verify(legacy, "HC")
	f.ChartKeys = []string{"substrate_cover", "coral_morphology"}
	modern, err := repo.PublicSeries(ctx, site, f)
	must(err)
	verify(modern, "HC")
	loc, err := repo.LocationSeries(ctx, loc2, f, 0, []string{"substrate_cover"})
	must(err)
	verify(loc.Charts[0].Series, "HC")
	for _, public := range []bool{true, false} {
		display, e := repo.LocationDisplay(ctx, loc2, !public)
		must(e)
		encoded, e := json.Marshal(display)
		must(e)
		if public && bytes.Contains(encoded, []byte("site_defaults")) {
			t.Fatal("public location leaked defaults")
		}
		if !public && !bytes.Contains(encoded, []byte("site_defaults")) {
			t.Fatal("admin defaults lost")
		}
	}
	encoded, e := json.Marshal(loc)
	must(e)
	if bytes.Contains(encoded, []byte("site_defaults")) {
		t.Fatal("public location series leaked defaults")
	}

	metadata, err := repo.Event(ctx, first)
	must(err)
	if metadata.Event.EntryMetadata == nil || metadata.Event.EntryMetadata.SiteSnapshot == nil || metadata.Event.EntryMetadata.SiteSnapshot.Country != "Historic country" {
		t.Fatal("historical snapshot replaced with current defaults")
	}
	// Explicit activity linkage is the only source of survey type, on both APIs.
	for _, kind := range []string{"reef_check", "ecodiver"} {
		var activityID int
		scan(`INSERT INTO public_content(kind,data) VALUES('activity',jsonb_build_object('title','Uninformative title','recruitment_type',$1::text)) RETURNING id`, &activityID, kind)
		exec(`UPDATE event SET activity_id=$1,publication_status='published' WHERE id=$2`, activityID, first)
		series, e := repo.PublicSeries(ctx, site, f)
		must(e)
		location, e := repo.LocationSeries(ctx, loc2, f, 0, []string{"substrate_cover"})
		must(e)
		for _, rows := range [][]service.PublicReefSeries{series, location.Charts[0].Series} {
			if len(rows) == 0 {
				t.Fatal("missing linked series")
			}
			for _, row := range rows {
				if row.ActivityID == nil || *row.ActivityID != activityID || row.ActivityType != kind {
					t.Fatalf("activity link lost: %+v", row)
				}
			}
		}
	}
	// Environmental scopes include explicit sites and all members of selected locations.
	var actor string
	scan(`INSERT INTO users(email,name,role) VALUES('scope-fixture@example.invalid','Fixture','admin') RETURNING id::text`, &actor)
	exec(`INSERT INTO reef_location_site VALUES($1,$2)`, loc2, empty)
	for i, scope := range []service.ContentData{
		{SiteIDs: []int{site}},
		{SiteIDs: []int{site, empty}, LocationIDs: []int{loc1, loc2}},
		{LocationIDs: []int{loc2}},
	} {
		scope.Title = fmt.Sprintf("驗收環境事件 %d", i)
		scope.Date = "2026-12-29"
		scope.EndDate = "2026-12-30"
		scope.EventType = "typhoon"
		scope.Summary = "純測試資料"
		scope.SourceURL = "https://example.invalid/test-fixture"
		input := service.PublicContentInput{Kind: "annotation", Status: "published", Data: scope}
		created, e := repo.SaveContent(ctx, 0, input, actor)
		must(e)
		rows, e := repo.ListContent(ctx, "annotation", true)
		must(e)
		for _, r := range rows {
			if r.ID == created.ID {
				t.Fatal("annotation draft exposed")
			}
		}
		input.Version = created.UpdatedAt
		_, e = repo.SaveContent(ctx, created.ID, input, actor)
		must(e)
		rows, e = repo.ListContent(ctx, "annotation", true)
		must(e)
		found := false
		for _, r := range rows {
			if r.ID != created.ID {
				continue
			}
			found = true
			var data struct {
				service.ContentData
				AffectedSites []struct {
					ID   int
					Name string `json:"name_zh"`
				} `json:"affected_sites"`
				AffectedLocations []struct {
					ID   int
					Name string
				} `json:"affected_locations"`
			}
			must(json.Unmarshal(r.Data, &data))
			wantSites := 2
			if i == 0 {
				wantSites = 1
			}
			if len(data.AffectedSites) != wantSites || len(data.AffectedLocations) != 2 || data.Date != scope.Date || data.EndDate != scope.EndDate || data.Summary != scope.Summary || data.EventType != scope.EventType || data.SourceURL != scope.SourceURL {
				t.Fatalf("annotation scope/metadata lost: %s", r.Data)
			}
			for _, v := range data.AffectedSites {
				if v.Name == "" {
					t.Fatal("missing site name")
				}
			}
			for _, v := range data.AffectedLocations {
				if v.Name == "" {
					t.Fatal("missing location name")
				}
			}
		}
		if !found {
			t.Fatal("published annotation absent")
		}
	}

	// Plain HC excludes only the whole-event morphology chart.
	exec(`UPDATE substrate_point SET substrate_code='HC' WHERE transect_id=$1 AND segment=1 AND position_m=0`, line)
	exec(`UPDATE event SET publication_status='published' WHERE id=$1`, first)
	modern, err = repo.PublicSeries(ctx, site, f)
	must(err)
	for _, r := range modern {
		if r.ChartKey == "coral_morphology" && (r.Value != nil || r.N != 0 || r.MissingReason == "") {
			t.Fatal("mixed morphology must be unavailable", r)
		}
	}
	// Annual backup remains independent of report selection limits.
	var original bytes.Buffer
	z := zip.NewWriter(&original)
	w, err := z.Create("xl/workbook.xml")
	must(err)
	_, err = w.Write([]byte(`<workbook/>`))
	must(err)
	must(z.Close())
	fileID, err := repo.SaveOriginalExcel(ctx, "原始手板.xlsx", original.Bytes(), []int{first}, "")
	must(err)
	fileID2, err := repo.SaveOriginalExcel(ctx, "原始手板.xlsx", original.Bytes(), []int{first}, "")
	must(err)
	if fileID != fileID2 {
		t.Fatal("original file duplicated")
	}
	manifest, err := repo.AnnualBackupManifest(ctx, 2020)
	must(err)
	again, err := repo.AnnualBackupManifest(ctx, 2020)
	must(err)
	if manifest.EventCount < 127 || manifest.Version != again.Version || len(manifest.Files) != 1 || manifest.TotalBytes != int64(original.Len()) {
		t.Fatalf("annual backup wrong: %+v", manifest)
	}
	var archive bytes.Buffer
	must(repo.WriteAnnualBackup(ctx, &archive, 2020, 0, 25, manifest.Version))
	backup, err := zip.NewReader(bytes.NewReader(archive.Bytes()), int64(archive.Len()))
	must(err)
	if len(backup.File) != 2 || backup.File[1].Name != fmt.Sprintf("original/%d/原始手板.xlsx", fileID) {
		t.Fatal("original filename/manifest missing")
	}
	if err = repo.WriteAnnualBackup(ctx, &archive, 2020, 0, 25, "stale"); !errors.Is(err, service.ErrConflict) {
		t.Fatal("stale backup version accepted", err)
	}
	_ = last
}
