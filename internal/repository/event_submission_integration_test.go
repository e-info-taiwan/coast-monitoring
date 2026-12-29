package repository

import (
	"coast-monitoring/internal/policy"
	"coast-monitoring/internal/service"
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
)

func TestEventSubmissionMergeConfirmationPostgres(t *testing.T) {
	dsn := os.Getenv("REEF_DATA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set isolated test DB")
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
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var site int
	must(tx.QueryRow(ctx, `INSERT INTO site(name_zh,name_en,site_code,is_approved) VALUES('Submission workflow fixture','SubmissionWorkflow','TEST-SubmissionWorkflow',true) RETURNING id`).Scan(&site))
	admin := policy.User{Role: policy.RoleAdmin, Status: policy.StatusActive}
	other := admin
	must(tx.QueryRow(ctx, `INSERT INTO users(email,name,role) VALUES('merge-workflow@example.invalid','Merger','admin') RETURNING id`).Scan(&admin.ID))
	must(tx.QueryRow(ctx, `INSERT INTO users(email,name,role) VALUES('confirm-workflow@example.invalid','Reviewer','admin') RETURNING id`).Scan(&other.ID))
	sub := service.ReefCheckSurveySubmission{Event: service.ReefCheckEventInput{SiteID: site, SurveyDate: "2026-12-19", EventTime: "09:00", DepthM: 5}, Transects: []service.ReefCheckTransectInput{{TransectKey: "line", Method: "line", Recorders: []string{"甲"}}, {TransectKey: "fish", Method: "belt_fish", FishSizeMode: "split", Recorders: []string{"甲"}}, {TransectKey: "invert", Method: "belt_invert", Recorders: []string{"甲"}}}, MissingReason: "fixture recorded as NA"}
	fillSubmissionCatalog(t, ctx, tx, &sub)
	for segment := 1; segment <= 4; segment++ {
		for i := 0; i < 40; i++ {
			sub.SubstratePoints = append(sub.SubstratePoints, service.ReefCheckSubstratePointInput{TransectKey: "line", Segment: segment, PositionM: float64((segment-1)*25) + float64(i)/2, SubstrateCode: "NA", SubstrateLayer: "surface"})
		}
		for _, code := range []string{"HC", "SC"} {
			zero := 0
			sub.SubstrateBleaching = append(sub.SubstrateBleaching, service.ReefCheckBleachingInput{TransectKey: "line", Segment: segment, SubstrateCode: code, BleachedPoints: &zero, RecordStatus: "recorded"})
		}
	}
	first, err := repo.SubmitSurvey(ctx, sub, &admin)
	must(err)
	three := 3
	sub.BeltObservations[0].Count = &three
	sub.BeltObservations[0].RecordStatus = "recorded"
	sub.Transects[0].Recorders = []string{"乙"}
	second, err := repo.SubmitSurvey(ctx, sub, &other)
	must(err)
	if first.EventDBID != second.EventDBID || first.SubmissionID == second.SubmissionID {
		t.Fatal("same event must have independent submissions")
	}
	var count int
	must(tx.QueryRow(ctx, `SELECT count(*) FROM transect WHERE event_id=$1`, first.EventID).Scan(&count))
	if count != 0 {
		t.Fatal("draft materialized prematurely")
	}
	review, err := repo.MergeReview(ctx, first.EventDBID)
	must(err)
	if len(review.Submissions) != 2 {
		t.Fatal("submissions missing")
	}
	if err = repo.MergeEvent(ctx, first.EventDBID, service.EventMergeInput{Version: "stale"}, admin); !errors.Is(err, service.ErrConflict) {
		t.Fatalf("stale review: %v", err)
	}
	if err = repo.MergeEvent(ctx, first.EventDBID, service.EventMergeInput{Version: review.Version}, admin); !errors.Is(err, service.ErrValidation) {
		t.Fatalf("unresolved conflict: %v", err)
	}
	resolutions := map[string]json.RawMessage{}
	for _, f := range review.Fields {
		if f.Conflict && !strings.HasSuffix(f.Path, "/recorders") {
			raw, _ := json.Marshal(f.Choices[len(f.Choices)-1].Value)
			resolutions[f.Path] = raw
		}
	}
	must(repo.MergeEvent(ctx, first.EventDBID, service.EventMergeInput{Version: review.Version, Resolutions: resolutions}, admin))
	review, err = repo.MergeReview(ctx, first.EventDBID)
	must(err)
	if review.Event.ReviewStatus != "merged" || review.Event.MergedBy == nil || *review.Event.MergedBy != admin.ID {
		t.Fatalf("merge not attributed: %+v", review.Event)
	}
	if err = repo.SetPublication(ctx, first.EventDBID, "published", admin.ID.String()); !errors.Is(err, service.ErrValidation) {
		t.Fatalf("unconfirmed publication: %v", err)
	}
	if err = repo.ConfirmEvent(ctx, first.EventDBID, review.Version, admin); !errors.Is(err, service.ErrValidation) {
		t.Fatalf("self confirmation: %v", err)
	}
	must(repo.ConfirmEvent(ctx, first.EventDBID, review.Version, other))
	review, err = repo.MergeReview(ctx, first.EventDBID)
	must(err)
	if review.Event.ReviewStatus != "confirmed" || review.Event.ConfirmedBy == nil || *review.Event.ConfirmedBy != other.ID {
		t.Fatal("confirmation not attributed")
	}
	must(repo.SetPublication(ctx, first.EventDBID, "published", admin.ID.String()))
	must(tx.QueryRow(ctx, `SELECT count(*) FROM event_merge_audit WHERE event_id=$1`, first.EventDBID).Scan(&count))
	if count != 2 {
		t.Fatalf("audit count=%d", count)
	}
	var originalTransect int
	must(tx.QueryRow(ctx, `SELECT id FROM transect WHERE event_id=$1 AND method='line'`, first.EventID).Scan(&originalTransect))
	_, err = tx.Exec(ctx, `INSERT INTO incidental_sighting(transect_id,observation_scope,count,raw_text,source_file,source_sheet,source_cell) VALUES($1,'event',1,'原附帶目擊紀錄','fixture.xlsx','sheet','A1')`, originalTransect)
	must(err)
	_, err = tx.Exec(ctx, `UPDATE substrate_point SET substrate_code='OT',raw_input_code='0' WHERE transect_id=$1 AND position_m=0`, originalTransect)
	must(err)
	_, err = tx.Exec(ctx, `UPDATE transect_participant p SET user_id=$2 FROM transect t WHERE p.transect_id=t.id AND t.event_id=$1`, first.EventID, other.ID)
	must(err)
	_, err = tx.Exec(ctx, `UPDATE transect SET water_temp_c=25 WHERE event_id=$1`, first.EventID)
	must(err)
	_, err = tx.Exec(ctx, `UPDATE event SET sea_temp_c=25,sea_temp_source='automatic',sea_temp_observed_at='2026-12-19T08:00:00+08:00',sea_temp_fetched_at='2026-12-19T08:05:00+08:00' WHERE id=$1`, first.EventDBID)
	must(err)

	// A published record remains byte-for-byte stable through edits, merge and confirmation.
	filter, _ := service.ParsePublicReefFilter(nil)
	publicSnapshot := func() string {
		t.Helper()
		series, e := repo.PublicSeries(ctx, site, filter)
		must(e)
		b, _ := json.Marshal(series)
		return string(b)
	}
	before := publicSnapshot()
	review, err = repo.MergeReview(ctx, first.EventDBID)
	must(err)
	sid, err := repo.StartEventEdit(ctx, first.EventDBID, review.Version, admin)
	must(err)
	if publicSnapshot() != before {
		t.Fatal("starting a draft changed the published version")
	}
	review, err = repo.MergeReview(ctx, first.EventDBID)
	must(err)
	var editPath string
	for _, f := range review.Fields {
		if strings.HasSuffix(f.Path, "/count") {
			editPath = f.Path
			break
		}
	}
	if editPath == "" {
		t.Fatal("published observations were not copied into the editable submission")
	}
	stale := review.Version
	must(repo.EditEventSubmission(ctx, first.EventDBID, sid, service.EventSubmissionEdit{Version: review.Version, Resolutions: map[string]json.RawMessage{editPath: json.RawMessage(`7`)}}, admin))
	if publicSnapshot() != before {
		t.Fatal("saving a draft changed the published version")
	}
	if err = repo.EditEventSubmission(ctx, first.EventDBID, sid, service.EventSubmissionEdit{Version: stale}, admin); !errors.Is(err, service.ErrConflict) {
		t.Fatalf("stale draft edit accepted: %v", err)
	}
	review, err = repo.MergeReview(ctx, first.EventDBID)
	must(err)
	if len(review.Submissions) != 1 || review.Submissions[0].ID == sid {
		t.Fatal("original submission was overwritten or superseded source remained active")
	}
	must(repo.MergeEvent(ctx, first.EventDBID, service.EventMergeInput{Version: review.Version}, admin))
	if publicSnapshot() != before {
		t.Fatal("merging changed the published version")
	}
	var mergedPayload []byte
	must(tx.QueryRow(ctx, `SELECT payload FROM event_working_result WHERE event_id=$1`, first.EventDBID).Scan(&mergedPayload))
	var mergedSubmission service.ReefCheckSurveySubmission
	must(json.Unmarshal(mergedPayload, &mergedSubmission))
	if mergedSubmission.Event.SiteNameZH != "Submission workflow fixture" || mergedSubmission.Event.SiteNameENLookup != "SubmissionWorkflow" {
		t.Fatalf("merged site names did not inherit event: %+v", mergedSubmission.Event)
	}
	review, err = repo.MergeReview(ctx, first.EventDBID)
	must(err)
	if err = repo.ConfirmEvent(ctx, first.EventDBID, review.Version, admin); !errors.Is(err, service.ErrValidation) {
		t.Fatal("editor/merger approved their own update")
	}
	if review.Event.ReviewStatus != "confirmed" || review.Event.MergedBy == nil || *review.Event.MergedBy != admin.ID || review.Event.ConfirmedBy == nil || *review.Event.ConfirmedBy != other.ID {
		t.Fatal("correction lost original reviewers")
	}
	if publicSnapshot() != before {
		t.Fatal("confirmation changed the published version before publication")
	}
	must(repo.SetPublication(ctx, first.EventDBID, "published", admin.ID.String()))
	must(tx.QueryRow(ctx, `SELECT count(*) FROM incidental_sighting x JOIN transect t ON t.id=x.transect_id WHERE t.event_id=$1 AND x.raw_text='原附帶目擊紀錄'`, first.EventID).Scan(&count))
	if count != 1 {
		t.Fatal("incidental sighting lost on republish")
	}
	var preserved bool
	must(tx.QueryRow(ctx, `SELECT sea_temp_source='automatic' AND sea_temp_observed_at='2026-12-19T08:00:00+08:00'::timestamptz FROM event WHERE id=$1`, first.EventDBID).Scan(&preserved))
	if !preserved {
		t.Fatal("unchanged automatic temperature lost its provenance")
	}
	must(tx.QueryRow(ctx, `SELECT bool_and(p.user_id=$2) FROM transect_participant p JOIN transect t ON t.id=p.transect_id WHERE t.event_id=$1`, first.EventID, other.ID).Scan(&preserved))
	if !preserved {
		t.Fatal("reviewer replaced original observer identity")
	}
	must(tx.QueryRow(ctx, `SELECT p.raw_input_code='0' FROM substrate_point p JOIN transect t ON t.id=p.transect_id WHERE t.event_id=$1 AND p.position_m=0`, first.EventID).Scan(&preserved))
	if !preserved {
		t.Fatal("original numeric token was rewritten")
	}

	if publicSnapshot() == before {
		t.Fatal("republishing did not switch to the confirmed data")
	}
	review, err = repo.MergeReview(ctx, first.EventDBID)
	must(err)
	if len(review.Submissions) != 0 || review.Event.SubmissionGeneration != 3 {
		t.Fatal("published sources leaked into the next review generation")
	}
	if err = repo.SetReviewedPublication(ctx, first.EventDBID, "published", admin.ID.String(), stale); !errors.Is(err, service.ErrConflict) {
		t.Fatalf("stale publication accepted: %v", err)
	}

	// Old direct-edit APIs cannot mutate a published observation.
	var officialTransect int
	must(tx.QueryRow(ctx, `SELECT id FROM transect WHERE event_id=$1 LIMIT 1`, first.EventID).Scan(&officialTransect))
	if _, e := repo.Update(ctx, officialTransect, service.ReefDataUpdate{}); !errors.Is(e, service.ErrConflict) {
		t.Fatalf("direct public edit allowed: %v", e)
	}

	// Official changes retain human review; normal API edits above are blocked.
	_, err = tx.Exec(ctx, `UPDATE transect SET comments='changed after approval' WHERE event_id=$1`, first.EventID)
	must(err)
	review, err = repo.MergeReview(ctx, first.EventDBID)
	must(err)
	if review.Event.ReviewStatus != "confirmed" || review.Event.ConfirmedBy == nil || review.Event.MergedBy == nil || review.Event.PublicationStatus != "published" {
		t.Fatal("official edit lost human review attribution")
	}
	// A new contributor also invalidates a previous merge and its optimistic version.
	third, err := repo.SubmitSurvey(ctx, sub, nil)
	must(err)
	if third.EventDBID != first.EventDBID {
		t.Fatal("new contributor created another event")
	}
	if err = repo.MergeEvent(ctx, first.EventDBID, service.EventMergeInput{Version: review.Version, Resolutions: resolutions}, admin); !errors.Is(err, service.ErrConflict) {
		t.Fatalf("new submission failed to invalidate review: %v", err)
	}
}

func TestConcurrentSubmissionsShareEvent(t *testing.T) {
	dsn := os.Getenv("REEF_DATA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set isolated test DB")
	}
	ctx := context.Background()
	pool, err := integrationPool(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	repo := NewReefDataRepository(pool)
	var site int
	if err = pool.QueryRow(ctx, `INSERT INTO site(name_zh,name_en,site_code,is_approved) VALUES('Concurrent submission fixture','ConcurrentSubmissionFixture','TEST-ConcurrentSubmissionFixture',true) RETURNING id`).Scan(&site); err != nil {
		t.Fatal(err)
	}
	defer func() {
		pool.Exec(ctx, `DELETE FROM survey WHERE site_id=$1`, site)
		pool.Exec(ctx, `DELETE FROM site WHERE id=$1`, site)
	}()
	type outcome struct {
		result service.ReefCheckSubmissionResult
		err    error
	}
	done := make(chan outcome, 2)
	for _, name := range []string{"甲", "乙"} {
		go func(name string) {
			sub := service.ReefCheckSurveySubmission{Event: service.ReefCheckEventInput{SiteID: site, SurveyDate: "2026-12-19", EventTime: "10:00", DepthM: 5}, Transects: []service.ReefCheckTransectInput{{Method: "line", TransectKey: "line", Recorders: []string{name}}}}
			for seg := 1; seg <= 4; seg++ {
				for i := 0; i < 40; i++ {
					sub.SubstratePoints = append(sub.SubstratePoints, service.ReefCheckSubstratePointInput{TransectKey: "line", Segment: seg, PositionM: float64((seg-1)*25) + float64(i)/2, SubstrateCode: "RC", SubstrateLayer: "surface"})
				}
			}
			res, e := repo.SubmitSurvey(ctx, sub, nil)
			done <- outcome{res, e}
		}(name)
	}
	a, b := <-done, <-done
	if a.err != nil || b.err != nil {
		t.Fatalf("concurrent saves: %v / %v", a.err, b.err)
	}
	if a.result.EventDBID != b.result.EventDBID || a.result.SubmissionID == b.result.SubmissionID {
		t.Fatal("simultaneous contributors did not share one event")
	}
	review, err := repo.MergeReview(ctx, a.result.EventDBID)
	if err != nil || len(review.Submissions) != 2 {
		t.Fatalf("concurrent sources lost: %d %v", len(review.Submissions), err)
	}
}
