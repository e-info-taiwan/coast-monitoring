package repository

import (
	"coast-monitoring/internal/policy"
	"coast-monitoring/internal/service"
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"
)

func TestAirStationAndTemperatureProvenance(t *testing.T) {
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
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	repo := NewReefDataRepository(tx)
	actor := policy.User{Role: policy.RoleAdmin, Status: policy.StatusActive}
	must(tx.QueryRow(ctx, `INSERT INTO users(name,email,role) VALUES('Air reviewer','air@example.invalid','admin') RETURNING id`).Scan(&actor.ID))
	station, code := "C0AJ20", "AIR-TEST"
	site, err := repo.CreateSite(ctx, service.ReefDataSiteInput{NameZH: "氣溫來源測試", SiteCode: &code, CWAAirStationID: &station, CWAStationUpdatedBy: actor.ID.String()})
	must(err)
	if site.CWAAirStationID == nil || *site.CWAAirStationID != station || site.CWAAirStationSource != "manual" || site.CWAAirStationUpdatedAt == nil || site.CWAAirStationUpdatedBy == nil {
		t.Fatalf("mapping not saved: %+v", site)
	}
	originalMappingTime := *site.CWAAirStationUpdatedAt
	site, err = repo.UpdateSite(ctx, site.ID, service.ReefDataSiteInput{NameZH: "重新命名"})
	must(err)
	if *site.CWAAirStationID != station || !site.CWAAirStationUpdatedAt.Equal(originalMappingTime) {
		t.Fatal("unrelated save changed manual mapping")
	}
	observed := time.Date(2026, 10, 28, 1, 0, 0, 0, time.UTC)
	observations, _ := json.Marshal([]service.AirObservation{{ObservedAt: observed, Temperature: 0}})
	var fetched time.Time
	must(tx.QueryRow(ctx, `INSERT INTO cwa_air_daily_cache(station_id,observed_date,observations) VALUES($1,'2026-10-28',$2) RETURNING fetched_at`, station, observations).Scan(&fetched))
	env, err := repo.AirEnvironment(ctx, site.ID, "2026-10-28", "09:30")
	must(err)
	if env.AirTempC == nil || *env.AirTempC != 0 || env.Reference == nil || env.FetchedAt == nil || !env.FetchedAt.Equal(fetched) || !env.Reference.ObservedAt.Equal(observed) {
		t.Fatalf("reference missing/zero lost: %+v", env)
	}
	again, err := repo.AirEnvironment(ctx, site.ID, "2026-10-28", "09:30")
	must(err)
	if again.Reference.ID != env.Reference.ID || !again.FetchedAt.Equal(*env.FetchedAt) {
		t.Fatal("cached result invented fetch time/reference")
	}
	stations, err := repo.AirStations(ctx)
	must(err)
	found := false
	for _, s := range stations {
		if s.ID == station {
			found = s.LastFetchedAt != nil && s.LastFetchedAt.Equal(fetched)
		}
	}
	if !found {
		t.Fatal("station list missing fetch status")
	}
	missing, err := repo.AirEnvironment(ctx, site.ID, "2026-10-28", "12:30")
	must(err)
	if missing.AirTempC != nil || missing.Reference != nil {
		t.Fatal("distant observation substituted")
	}
	noTime, err := repo.AirEnvironment(ctx, site.ID, "2026-10-28", "na")
	must(err)
	if noTime.AirTempC != nil || noTime.Reference != nil {
		t.Fatal("unknown time acquired source")
	}

	metadata := service.ReefCheckEntryMetadata{AirTemperature: env.AirTempC, AirTemperatureSource: "cwa_codis", AirTemperatureReference: env.Reference}
	for _, change := range []string{"site", "date", "time", "value"} {
		m := metadata
		sid, date, tm := site.ID, "2026-10-28", "09:30"
		switch change {
		case "site":
			sid++
		case "date":
			date = "2026-10-29"
		case "time":
			tm = "10:00"
		case "value":
			v := 1.0
			m.AirTemperature = &v
		}
		if err := resolveAirSource(ctx, tx, &m, sid, date, tm); !errors.Is(err, service.ErrValidation) {
			t.Fatalf("mismatched %s accepted: %v", change, err)
		}
	}
	// Client-supplied station/time descriptions are not accepted as evidence.
	forged := *env.Reference
	forged.StationName = "invented"
	forged.FetchedAt = time.Time{}
	metadata.AirTemperatureReference = &forged
	must(resolveAirSource(ctx, tx, &metadata, site.ID, "2026-10-28", "09:30"))
	if metadata.AirTemperatureReference.StationName == "invented" || metadata.AirTemperatureReference.FetchedAt.IsZero() {
		t.Fatal("forged evidence stored")
	}

	expiry := time.Now().Add(24 * time.Hour)
	activity, err := repo.CreateActivity(ctx, service.ReefCheckActivityInput{Name: "氣溫驗收", StartDate: "2026-10-28", EndDate: "2026-10-28", SiteIDs: []int{site.ID}, ExpiresAt: &expiry}, actor)
	must(err)
	sub := service.ReefCheckSurveySubmission{Format: "reefcheck-web-v4", BleachingMode: "point_marks", ActivityCode: activity.Code, EntryMetadata: metadata, Event: service.ReefCheckEventInput{SiteID: site.ID, SurveyDate: "2026-10-28", EventTime: "09:30", DepthM: 5}, Transects: []service.ReefCheckTransectInput{{TransectKey: "line", Method: "line", CoralMorphology: "general", Recorders: []string{"甲"}}}}
	for segment := 1; segment <= 4; segment++ {
		for p := 0; p < 40; p++ {
			sub.SubstratePoints = append(sub.SubstratePoints, service.ReefCheckSubstratePointInput{TransectKey: "line", Segment: segment, PositionM: float64((segment-1)*25) + float64(p)/2, SubstrateLayer: "surface", SubstrateCode: "RC"})
		}
	}
	submission, err := repo.SubmitSurvey(ctx, sub, nil)
	must(err)
	review, err := repo.MergeReview(ctx, submission.EventDBID)
	must(err)
	var candidate service.ReefCheckSurveySubmission
	must(json.Unmarshal(review.Candidate, &candidate))
	if candidate.EntryMetadata.AirTemperatureReference == nil || candidate.EntryMetadata.AirTemperatureReference.ID != env.Reference.ID {
		t.Fatal("draft lost provenance")
	}
	// Publish through the existing staff workflow, exercising the relational writer.
	must(repo.MergeEvent(ctx, submission.EventDBID, service.EventMergeInput{Version: review.Version}, actor))
	second := actor
	must(tx.QueryRow(ctx, `INSERT INTO users(name,email,role) VALUES('Second','air-second@example.invalid','admin') RETURNING id`).Scan(&second.ID))
	review, err = repo.MergeReview(ctx, submission.EventDBID)
	must(err)
	must(repo.ConfirmEvent(ctx, submission.EventDBID, review.Version, second))
	must(repo.SetPublication(ctx, submission.EventDBID, "published", actor.ID.String()))
	detail, err := repo.Event(ctx, submission.EventDBID)
	must(err)
	if detail.Event.EntryMetadata.AirTemperatureReference == nil || detail.Event.EntryMetadata.AirTemperatureReference.ID != env.Reference.ID {
		t.Fatal("published source not readable")
	}
	replacement := "C0B050"
	_, err = repo.UpdateSite(ctx, site.ID, service.ReefDataSiteInput{CWAAirStationID: &replacement, CWAStationUpdatedBy: actor.ID.String()})
	must(err)
	detail, err = repo.Event(ctx, submission.EventDBID)
	must(err)
	if detail.Event.EntryMetadata.AirTemperatureReference.StationID != station {
		t.Fatal("master mapping rewrote historical source")
	}
	must(resolveAirSource(ctx, tx, &metadata, site.ID, "2026-10-28", "09:30"))
	var saved []byte
	must(tx.QueryRow(ctx, `SELECT reef_submission_from_event($1)`, submission.EventDBID).Scan(&saved))
	var snapshot service.ReefCheckSurveySubmission
	must(json.Unmarshal(saved, &snapshot))
	if snapshot.EntryMetadata.AirTemperatureReference == nil || snapshot.EntryMetadata.AirTemperatureReference.ID != env.Reference.ID {
		t.Fatal("edit snapshot lost source")
	}
	review, err = repo.MergeReview(ctx, submission.EventDBID)
	must(err)
	sid, err := repo.StartEventEdit(ctx, submission.EventDBID, review.Version, actor)
	must(err)
	review, err = repo.MergeReview(ctx, submission.EventDBID)
	must(err)
	must(repo.EditEventSubmission(ctx, submission.EventDBID, sid, service.EventSubmissionEdit{Version: review.Version, Resolutions: map[string]json.RawMessage{"/entry_metadata/air_temperature_c": json.RawMessage(`23`)}}, actor))
	review, err = repo.MergeReview(ctx, submission.EventDBID)
	must(err)
	must(json.Unmarshal(review.Candidate, &candidate))
	if candidate.EntryMetadata.AirTemperatureSource != "manual" || candidate.EntryMetadata.AirTemperatureReference != nil || *candidate.EntryMetadata.AirTemperature != 23 {
		t.Fatal("manual edit retained automatic source")
	}
	history, _ := json.Marshal(review.History)
	if !json.Valid(history) || len(review.History) < 4 {
		t.Fatal("source history lost")
	}
	must(repo.SetReviewedPublication(ctx, submission.EventDBID, "published", actor.ID.String(), review.Version))
	detail, err = repo.Event(ctx, submission.EventDBID)
	must(err)
	if detail.Event.EntryMetadata.AirTemperatureSource != "manual" || detail.Event.EntryMetadata.AirTemperatureReference != nil {
		t.Fatal("manual source not published")
	}
	empty := ""
	_, err = repo.UpdateSite(ctx, site.ID, service.ReefDataSiteInput{CWAAirStationID: &empty})
	must(err)
	absent, err := repo.AirEnvironment(ctx, site.ID, "2026-10-28", "09:30")
	must(err)
	if absent.StationID != nil || absent.AirTempC != nil {
		t.Fatal("cleared mapping substituted sea station")
	}
}
