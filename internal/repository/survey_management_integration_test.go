package repository

import (
	"bytes"
	"coast-monitoring/internal/policy"
	"coast-monitoring/internal/service"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"os"
	"testing"
	"time"
)

func TestSurveyTankAutoMergeCoordinatesPhotosAndReviewRetention(t *testing.T) {
	dsn := os.Getenv("REEF_DATA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("isolated DB required")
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
	expiry := time.Now().Add(24 * time.Hour)
	var site int
	must(tx.QueryRow(ctx, `INSERT INTO site(name_zh,site_code,latitude,longitude) VALUES('調查管理驗收','TEST-MGMT',22.35,120.38) RETURNING id`).Scan(&site))
	first := policy.User{Role: policy.RoleAdmin, Status: policy.StatusActive}
	second := first
	must(tx.QueryRow(ctx, `INSERT INTO users(name,email,role) VALUES('First','mgmt-first@example.invalid','admin') RETURNING id`).Scan(&first.ID))
	must(tx.QueryRow(ctx, `INSERT INTO users(name,email,role) VALUES('Second','mgmt-second@example.invalid','admin') RETURNING id`).Scan(&second.ID))
	a, err := repo.CreateActivity(ctx, service.ReefCheckActivityInput{Name: "手板照片驗收", StartDate: "2026-10-28", EndDate: "2026-10-29", SiteIDs: []int{site}, ExpiresAt: &expiry}, first)
	must(err)
	var img bytes.Buffer
	must(png.Encode(&img, image.NewRGBA(image.Rect(0, 0, 8, 8))))
	photo, err := repo.UploadHandboardPhoto(ctx, service.HandboardPhotoUpload{ActivityCode: a.Code, SiteID: site, SurveyDate: "2026-10-28", Method: "line", Bytes: img.Bytes()})
	must(err)
	got, kind, err := repo.HandboardPhoto(ctx, photo.ID)
	must(err)
	if kind != "image/png" || !bytes.Equal(got, img.Bytes()) {
		t.Fatal("photo bytes not stored")
	}
	sub := service.ReefCheckSurveySubmission{Format: "reefcheck-web-v4", BleachingMode: "point_marks", ActivityCode: a.Code, HandboardPhotos: []service.HandboardPhoto{photo}, Event: service.ReefCheckEventInput{SiteID: site, SurveyDate: "2026-10-28", DepthM: 5}, Transects: []service.ReefCheckTransectInput{{TransectKey: "line", Method: "line", CoralMorphology: "general", Recorders: []string{"甲"}}}}
	for seg := 1; seg <= 4; seg++ {
		for i := 0; i < 40; i++ {
			sub.SubstratePoints = append(sub.SubstratePoints, service.ReefCheckSubstratePointInput{TransectKey: "line", Segment: seg, PositionM: float64((seg-1)*25) + float64(i)/2, SubstrateLayer: "surface", SubstrateCode: "RC"})
		}

	}
	initial, err := repo.SubmitSurvey(ctx, sub, nil)
	must(err)
	review, err := repo.MergeReview(ctx, initial.EventDBID)
	must(err)
	var merged service.ReefCheckSurveySubmission
	must(json.Unmarshal(review.Candidate, &merged))
	if review.Event.ReviewStatus != "pending" || merged.EntryMetadata.Latitude == nil || *merged.EntryMetadata.Latitude != 22.35 || len(merged.HandboardPhotos) != 1 {
		t.Fatal("auto-merge, fallback or photo missing", review.Event.ReviewStatus)
	}
	// A historic multi-day survey is not a different tank for the same site/date/time/depth.
	var legacySurvey int
	must(tx.QueryRow(ctx, `INSERT INTO survey(site_id,start_date,end_date) VALUES($1,'2026-10-27','2026-10-28') RETURNING id`, site).Scan(&legacySurvey))
	_, err = tx.Exec(ctx, `UPDATE event SET survey_id=$2 WHERE id=$1`, initial.EventDBID, legacySurvey)
	must(err)
	sub.Event.EventTime = "na"
	repeat, err := repo.SubmitSurvey(ctx, sub, nil)
	must(err)
	if repeat.EventDBID != initial.EventDBID || repeat.SurveyDBID != legacySurvey {
		t.Fatal("same no-time tank split across surveys")
	}
	review, err = repo.MergeReview(ctx, initial.EventDBID)
	must(err)
	must(repo.MergeEvent(ctx, initial.EventDBID, service.EventMergeInput{Version: review.Version}, first))
	review, err = repo.MergeReview(ctx, initial.EventDBID)
	must(err)
	// Both source copies must be corrected consistently; conflicting edits must not be published.
	must(repo.EditEventSubmission(ctx, initial.EventDBID, review.Submissions[0].ID, service.EventSubmissionEdit{Version: review.Version, Resolutions: map[string]json.RawMessage{"/entry_metadata/latitude": json.RawMessage(`22.4`)}}, first))
	review, err = repo.MergeReview(ctx, initial.EventDBID)
	must(err)
	if review.Event.ReviewStatus != "merged" || review.Event.MergedBy == nil || *review.Event.MergedBy != first.ID || len(review.Candidate) != 0 {
		t.Fatal("first review lost or conflicting candidate retained")
	}
	if err = repo.ConfirmEvent(ctx, initial.EventDBID, review.Version, first); !errors.Is(err, service.ErrValidation) {
		t.Fatal("self-review allowed", err)
	}
	resolutions := map[string]json.RawMessage{"/entry_metadata/latitude": json.RawMessage(`22.4`)}
	must(repo.MergeEvent(ctx, initial.EventDBID, service.EventMergeInput{Version: review.Version, Resolutions: resolutions}, first))
	review, err = repo.MergeReview(ctx, initial.EventDBID)
	must(err)
	_, err = tx.Exec(ctx, `UPDATE users SET status='disabled' WHERE id=$1`, second.ID)
	must(err)
	if err = repo.ConfirmEvent(ctx, initial.EventDBID, review.Version, second); !errors.Is(err, service.ErrForbidden) {
		t.Fatal("disabled reviewer accepted", err)
	}
	_, err = tx.Exec(ctx, `UPDATE users SET status='active' WHERE id=$1`, second.ID)
	must(err)
	must(repo.ConfirmEvent(ctx, initial.EventDBID, review.Version, second))
	must(repo.SetPublication(ctx, initial.EventDBID, "published", first.ID.String()))
	detail, err := repo.Event(ctx, initial.EventDBID)
	must(err)
	if detail.Event.EntryMetadata == nil || *detail.Event.EntryMetadata.Latitude != 22.4 {
		t.Fatal("observation coordinates not published")
	}
	var master float64
	must(tx.QueryRow(ctx, `SELECT latitude FROM site WHERE id=$1`, site).Scan(&master))
	if master != 22.35 {
		t.Fatal("observation overwrote site coordinates")
	}
	review, err = repo.MergeReview(ctx, initial.EventDBID)
	must(err)
	sid, err := repo.StartEventEdit(ctx, initial.EventDBID, review.Version, first)
	must(err)
	review, err = repo.MergeReview(ctx, initial.EventDBID)
	must(err)
	must(repo.EditEventSubmission(ctx, initial.EventDBID, sid, service.EventSubmissionEdit{Version: review.Version, Resolutions: map[string]json.RawMessage{"/entry_metadata/air_temperature_c": json.RawMessage(`0`)}}, first))
	review, err = repo.MergeReview(ctx, initial.EventDBID)
	must(err)
	if review.Event.ReviewStatus != "confirmed" || len(review.Candidate) == 0 || len(review.History) < 5 {
		t.Fatal("review/audit lost after correction")
	}
	must(json.Unmarshal(review.Candidate, &merged))
	if len(merged.HandboardPhotos) != 1 || merged.EntryMetadata.AirTemperature == nil || *merged.EntryMetadata.AirTemperature != 0 {
		t.Fatal("edit lost image or valid zero")
	}
	must(repo.SetReviewedPublication(ctx, initial.EventDBID, "published", first.ID.String(), review.Version))
	// Uploaded images cannot be attached to another survey date.
	sub.Event.SurveyDate = "2026-10-29"
	if _, err = repo.SubmitSurvey(ctx, sub, nil); !errors.Is(err, service.ErrValidation) {
		t.Fatal("foreign photo scope accepted", err)
	}
}
