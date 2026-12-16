package repository

import (
	"context"
	"errors"
	"os"
	"testing"

	"coast-monitoring/internal/service"
)

func TestCanonicalEventIDsAndSiteCodeAPI(t *testing.T) {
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
	repo := NewReefDataRepository(tx)
	code := "TEST-HBG"
	site, err := repo.CreateSite(ctx, service.ReefDataSiteInput{NameZH: "新規則測試站", NameEN: "UnrelatedEnglishName", SiteCode: &code})
	if err != nil || site.SiteCode != code {
		t.Fatalf("create site: %+v %v", site, err)
	}
	site, err = repo.UpdateSite(ctx, site.ID, service.ReefDataSiteInput{NameEN: "RenamedEnglishName"})
	if err != nil || site.SiteCode != code {
		t.Fatalf("rename lost code: %+v %v", site, err)
	}
	sites, err := repo.ListSites(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, s := range sites {
		if s.ID == site.ID {
			found = s.SiteCode == code
		}
	}
	if !found {
		t.Fatal("site list missing assigned code")
	}
	for _, clock := range []string{"09:30", ""} {
		input := service.ReefDataCreateInput{SiteID: site.ID, SurveyDate: "2026-10-28", EventTime: clock, DepthM: 5, Methods: []string{"line"}}
		if err = input.Validate(nil); err != nil {
			t.Fatal(err)
		}
		detail, e := repo.CreateEvent(ctx, input)
		if e != nil {
			t.Fatal(e)
		}
		suffix := "0930"
		if clock == "" {
			suffix = "na"
		}
		want := "RC_20261028_TEST-HBG_" + suffix + "_5"
		if detail.Event.EventID != want {
			t.Fatalf("%s != %s", detail.Event.EventID, want)
		}
		if _, e = repo.CreateEvent(ctx, input); !errors.Is(e, service.ErrConflict) {
			t.Fatalf("duplicate did not conflict: %v", e)
		}
	}
	// Public submissions use the same rule, ignore a client-supplied old ID and
	// normalize unrecorded times. A repeat joins the same event, never adds a suffix.
	sub := service.ReefCheckSurveySubmission{Event: service.ReefCheckEventInput{SiteID: site.ID, SurveyDate: "2026-10-29", DepthM: 5, EventID: "fabricated-old-name"}, Transects: []service.ReefCheckTransectInput{{Method: "line", TransectKey: "line", Recorders: []string{"Test recorder"}}}}
	for seg := 1; seg <= 4; seg++ {
		for i := 0; i < 40; i++ {
			sub.SubstratePoints = append(sub.SubstratePoints, service.ReefCheckSubstratePointInput{TransectKey: "line", Segment: seg, PositionM: float64((seg-1)*25) + float64(i)/2, SubstrateCode: "RC", SubstrateLayer: "surface"})
		}
	}
	for segment := 1; segment <= 4; segment++ {
		for _, code := range []string{"HC", "SC"} {
			zero := 0
			sub.SubstrateBleaching = append(sub.SubstrateBleaching, service.ReefCheckBleachingInput{TransectKey: "line", Segment: segment, SubstrateCode: code, BleachedPoints: &zero, RecordStatus: "recorded"})
		}
	}
	first, err := repo.SubmitSurvey(ctx, sub, nil)
	if err != nil {
		t.Fatal(err)
	}
	if first.EventID != "RC_20261029_TEST-HBG_na_5" {
		t.Fatal(first.EventID)
	}
	next, err := repo.SubmitSurvey(ctx, sub, nil)
	if err != nil || next.EventDBID != first.EventDBID {
		t.Fatalf("repeat: %+v %v", next, err)
	}
	// Historical HH-MM rows still match and retain their stored ID on materialization.
	_, err = tx.Exec(ctx, `UPDATE event SET event_id='Legacy_2026_10_29_09-30_5m',event_time='09-30' WHERE id=$1`, first.EventDBID)
	if err != nil {
		t.Fatal(err)
	}
	sub.Event.EventTime = "09:30"
	legacy, err := repo.materializeSurvey(ctx, sub, nil, first.EventDBID)
	if err != nil || legacy.EventID != "Legacy_2026_10_29_09-30_5m" {
		t.Fatalf("legacy materialization: %+v %v", legacy, err)
	}
	first = legacy
	// Existing events do not need to be renamed when site codes change or are absent.
	_, err = tx.Exec(ctx, `UPDATE site SET site_code=NULL WHERE id=$1`, site.ID)
	if err != nil {
		t.Fatal(err)
	}
	next, err = repo.SubmitSurvey(ctx, sub, nil)
	if err != nil || next.EventID != first.EventID {
		t.Fatalf("legacy event: %+v %v", next, err)
	}
	sub.Event.SurveyDate = "2026-10-30"
	if _, err = repo.SubmitSurvey(ctx, sub, nil); !errors.Is(err, service.ErrValidation) {
		t.Fatalf("missing code accepted: %v", err)
	}
}
