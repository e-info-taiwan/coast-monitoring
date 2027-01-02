package repository

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"strings"
	"testing"

	"coast-monitoring/internal/service"
)

// Exercise app.js, not a fixture that fills every active catalog row. Optional
// source drafts are read locally only; the outer transaction always rolls back.
func TestWebBoardPayloadCanSubmitAndPublish(t *testing.T) {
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
	var site, activity int
	if err = tx.QueryRow(ctx, `INSERT INTO site(name_zh,name_en,site_code) VALUES('Web board fixture','WebBoardFixture','TEST-WebBoardFixture') RETURNING id`).Scan(&site); err != nil {
		t.Fatal(err)
	}
	code := "RC-WEB-BOARD-FIXTURE"
	if err = tx.QueryRow(ctx, `WITH parent AS (INSERT INTO public_content(kind,data) VALUES('activity','{"title":"Fixture"}') RETURNING id) INSERT INTO reef_check_activity(activity_content_id,name,code_hash,start_date,end_date) SELECT id,'Fixture',$1,'2026-11-01','2026-11-30' FROM parent RETURNING id`, activityHash(code)).Scan(&activity); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO reef_check_activity_site(activity_id,site_id) VALUES($1,$2)`, activity, site); err != nil {
		t.Fatal(err)
	}
	// More historical/custom masters must not become hidden mandatory inputs.
	if _, err = tx.Exec(ctx, `INSERT INTO taxon(taxon_group,name_zh,name_en) VALUES('fish','額外歷史類群','Historical fixture'); INSERT INTO impact_type(impact_group,name_zh,name_en,value_type) VALUES('disease','額外歷史疾病','Historical fixture','percent')`); err != nil {
		t.Fatal(err)
	}
	repo := NewReefDataRepository(tx)
	cfg, err := repo.Config(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.EntryBoard == nil || len(cfg.EntryBoard.Taxa) != 31 || len(cfg.EntryBoard.Impacts) != 9 {
		t.Fatalf("wrong entry template: %+v", cfg.EntryBoard)
	}
	if board := cfg.EntryBoards["reefcheck-web-v5"]; len(board.Taxa) != 34 || len(board.Impacts) != 9 {
		t.Fatal("missing v5 entry template")
	}
	path := os.Getenv("REEF_ENTRY_DRAFT_FIXTURE")
	if path == "" {
		path = "testdata/volunteer_board_draft.json"
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var draft map[string]json.RawMessage
	if err = json.Unmarshal(raw, &draft); err != nil {
		t.Fatal(err)
	}
	if original, ok := draft["draft_state"]; ok {
		if err = json.Unmarshal(original, &draft); err != nil {
			t.Fatal(err)
		}
	}
	export := func(clock, only string, resume int) service.ReefCheckSurveySubmission {
		t.Helper()
		entry, err := repo.VerifyActivityEntry(ctx, code)
		if err != nil {
			t.Fatal(err)
		}
		var photoBytes bytes.Buffer
		if err := png.Encode(&photoBytes, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
			t.Fatal(err)
		}
		var photos []service.HandboardPhoto
		for _, method := range []string{"line", "belt_fish", "belt_invert"} {
			if only != "" && only != method {
				continue
			}
			photo, err := repo.UploadHandboardPhoto(ctx, service.HandboardPhotoUpload{ActivityCode: code, SiteID: site, SurveyDate: "2026-11-02", Method: method, Bytes: photoBytes.Bytes(), OriginalFilename: "board.png"})
			if err != nil {
				t.Fatal(err)
			}
			photos = append(photos, photo)
		}
		in, err := json.Marshal(map[string]any{
			"draft_state": draft, "config": cfg, "event_time": clock, "only": only, "resume": resume,
			"site":     map[string]any{"id": site, "name_zh": "Web board fixture", "name_en": "WebBoardFixture", "site_code": "TEST-WebBoardFixture"},
			"activity": entry, "code": code, "photos": photos, "default_board": os.Getenv("REEF_ENTRY_DRAFT_FIXTURE") == "",
		})
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("node", "../../scripts/prd-db/export-web-entry.mjs")
		cmd.Stdin = bytes.NewReader(in)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("browser export failed: %v %s", err, stderr.String())
		}
		var result struct {
			Issues  []string                          `json:"issues"`
			Payload service.ReefCheckSurveySubmission `json:"payload"`
		}
		if err = json.Unmarshal(out, &result); err != nil {
			t.Fatal(err)
		}
		if len(result.Issues) > 0 {
			t.Fatalf("browser validation: %v", result.Issues)
		}
		return result.Payload
	}
	sub := export("09:30", "", 0)
	if len(sub.SubstratePoints) != 160 || len(sub.BeltObservations) != 128 || len(sub.ImpactObservations) != 36 {
		t.Fatalf("actual board counts: %d/%d/%d", len(sub.SubstratePoints), len(sub.BeltObservations), len(sub.ImpactObservations))
	}
	res, err := repo.SubmitSurvey(ctx, sub, nil)
	if err != nil {
		t.Fatalf("complete browser board rejected: %v", err)
	}
	linked := sub
	linked.EventDBID = &res.EventDBID
	linked.Event.EventTime = "09:40"
	if _, err = repo.SubmitSurvey(ctx, linked, nil); err == nil {
		t.Fatal("explicit id bypassed tank identity")
	}
	linked.Event.EventTime = sub.Event.EventTime
	linkedResult, linkErr := repo.SubmitSurvey(ctx, linked, nil)
	if linkErr != nil || linkedResult.EventDBID != res.EventDBID {
		t.Fatalf("same tank: %+v %v", linkedResult, linkErr)
	}
	review, reviewErr := repo.MergeReview(ctx, res.EventDBID)
	if reviewErr != nil {
		t.Fatal(reviewErr)
	}
	if len(review.Candidate) == 0 || review.Event.ReviewStatus != "pending" {
		t.Fatal("compatible submissions were not automatically merged for staff review")
	}
	mergeAndConfirmFixture(t, ctx, repo, res.EventDBID)
	var belts, impacts, extra int
	if err = tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM belt_observation b JOIN transect t ON t.id=b.transect_id WHERE t.event_id=$1),(SELECT count(*) FROM impact_observation o JOIN transect t ON t.id=o.transect_id WHERE t.event_id=$1),(SELECT count(*) FROM belt_observation b JOIN transect t ON t.id=b.transect_id WHERE t.event_id=$1 AND NOT EXISTS(SELECT 1 FROM reef_entry_required_taxon r WHERE r.taxon_id=b.taxon_id))`, res.EventID).Scan(&belts, &impacts, &extra); err != nil {
		t.Fatal(err)
	}
	if belts != 128 || impacts != 36 || extra != 0 {
		t.Fatalf("unexpected synthesized rows: %d/%d/%d", belts, impacts, extra)
	}
	if os.Getenv("REEF_ENTRY_DRAFT_FIXTURE") == "" {
		var reviewed int
		err = tx.QueryRow(ctx, `SELECT count(*) FROM substrate_point p JOIN transect t ON t.id=p.transect_id WHERE t.event_id=$1 AND p.health_reviewed AND (
			(p.raw_input_code='9a' AND p.health_status IS NULL AND p.is_bleached IS NULL AND p.disease_status IS FALSE) OR
			(p.raw_input_code='9b' AND p.health_status='bleached' AND p.disease_status IS TRUE) OR
			(p.raw_input_code='9c' AND p.health_status='not_bleached' AND p.disease_status IS NULL))`, res.EventID).Scan(&reviewed)
		if err != nil || reviewed != 3 {
			t.Fatalf("reviewed mud points: %d %v", reviewed, err)
		}
	}
	for _, p := range sub.SubstratePoints {
		var code string
		var health *string
		if err = tx.QueryRow(ctx, `SELECT p.substrate_code,p.health_status FROM substrate_point p JOIN transect t ON t.id=p.transect_id WHERE t.event_id=$1 AND p.segment=$2 AND p.position_m=$3 AND p.substrate_layer='surface'`, res.EventID, p.Segment, p.PositionM).Scan(&code, &health); err != nil {
			t.Fatal(err)
		}
		if code != p.SubstrateCode || (health == nil) != (p.HealthStatus == nil) || health != nil && *health != *p.HealthStatus {
			t.Fatalf("substrate/health changed at %g", p.PositionM)
		}
	}
	for _, b := range sub.BeltObservations {
		var value *int
		if err = tx.QueryRow(ctx, `SELECT o.count FROM belt_observation o JOIN transect t ON t.id=o.transect_id JOIN taxon x ON x.id=o.taxon_id WHERE t.event_id=$1 AND x.taxon_group::text=$2 AND x.name_en=$3 AND COALESCE(x.size_class,'')=$4 AND o.segment=$5`, res.EventID, b.TaxonGroup, b.TaxonNameENLookup, b.TaxonSizeClassLookup, b.Segment).Scan(&value); err != nil {
			t.Fatal(err)
		}
		if (value == nil) != (b.Count == nil) || value != nil && *value != *b.Count {
			t.Fatalf("Belt value changed: %s/%d", b.TaxonNameENLookup, b.Segment)
		}
	}
	for _, i := range sub.ImpactObservations {
		var value *float64
		if err = tx.QueryRow(ctx, `SELECT o.raw_value::float8 FROM impact_observation o JOIN transect t ON t.id=o.transect_id JOIN impact_type x ON x.id=o.impact_type_id WHERE t.event_id=$1 AND x.impact_group::text=$2 AND x.name_en=$3 AND o.segment=$4`, res.EventID, i.ImpactGroup, i.ImpactNameENLookup, i.Segment).Scan(&value); err != nil {
			t.Fatal(err)
		}
		if (value == nil) != (i.RawValue == nil) || value != nil && *value != *i.RawValue {
			t.Fatalf("impact value changed: %s/%d", i.ImpactNameENLookup, i.Segment)
		}
	}
	var actor string
	if err = tx.QueryRow(ctx, `INSERT INTO users(email,name,role) VALUES('web-board@example.invalid','Fixture','admin') RETURNING id::text`).Scan(&actor); err != nil {
		t.Fatal(err)
	}
	if err = repo.SetPublication(ctx, res.EventDBID, "published", actor); err != nil {
		t.Fatalf("complete web board cannot publish: %v", err)
	}
	// Removing real required rows still fails with an actionable name and no save.
	bad := export("10:30", "", 0)
	badBelts := bad.BeltObservations
	bad.BeltObservations = nil
	for _, b := range badBelts {
		if b.TaxonNameENLookup != "Butterflyfish" {
			bad.BeltObservations = append(bad.BeltObservations, b)
		}
	}
	if _, err = repo.materializeSurvey(ctx, bad, nil, 0); !errors.Is(err, service.ErrValidation) || !strings.Contains(err.Error(), "蝴蝶魚") {
		t.Fatalf("missing required row accepted or unlocatable: %v", err)
	}
	var count int
	if err = tx.QueryRow(ctx, `SELECT count(*) FROM event e JOIN survey s ON s.id=e.survey_id WHERE s.site_id=$1`, site).Scan(&count); err != nil || count != 1 {
		t.Fatalf("failed entry was not rolled back: %d %v", count, err)
	}
	bad = export("11:30", "", 0)
	badImpacts := bad.ImpactObservations
	bad.ImpactObservations = nil
	for _, i := range badImpacts {
		if i.ImpactNameENLookup != "Black Band (% colonies)" {
			bad.ImpactObservations = append(bad.ImpactObservations, i)
		}
	}
	if _, err = repo.materializeSurvey(ctx, bad, nil, 0); !errors.Is(err, service.ErrValidation) || !strings.Contains(err.Error(), "黑帶病") {
		t.Fatalf("missing impact row accepted: %v", err)
	}
	// Three separate browser contexts. Only the verify response connects their entries.
	var tank int
	for _, method := range []string{"line", "belt_fish", "belt_invert"} {
		next := export("08:00", method, tank)
		if len(next.Transects) != 1 || next.Transects[0].Method != method || len(next.HandboardPhotos) != 1 ||
			next.HandboardPhotos[0].Method != method || next.Transects[0].TeamLeader != "Fixture leader" ||
			next.Transects[0].TeamScientist != "Fixture scientist" ||
			(tank != 0 && (next.EventDBID == nil || *next.EventDBID != tank)) {
			t.Fatalf("wrong continuation payload for %s", method)
		}
		saved, err := repo.SubmitSurvey(ctx, next, nil)
		if err != nil || saved.EventDBID == 0 || tank != 0 && saved.EventDBID != tank {
			t.Fatalf("continue %s: %+v %v", method, saved, err)
		}
		tank = saved.EventDBID
	}
	activityState, err := repo.VerifyActivityEntry(ctx, code)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, event := range activityState.Events {
		if event.EventDBID == tank {
			found = !event.CanContinue && len(event.SubmittedMethods) == 3 && len(event.RemainingMethods) == 0
		}
	}
	if !found {
		t.Fatal("missing completed browser event")
	}

	draft["fishLengthMode"] = json.RawMessage(`"combined"`)
	var fish map[string]any
	if err = json.Unmarshal(draft["fish"], &fish); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"grouper-combined:1", "grouper-combined:2", "grouper-combined:3", "grouper-combined:4"} {
		fish[key] = "0"
	}
	// Independent total observations, not sums of the split fixture.
	for _, key := range []string{"15:1", "15:2", "15:3", "15:4"} {
		fish[key] = "7"
	}
	draft["fish"], _ = json.Marshal(fish)
	combined := export("12:30", "", 0)
	if len(combined.BeltObservations) != 108 {
		t.Fatalf("combined board has %d observations", len(combined.BeltObservations))
	}
	for _, row := range combined.BeltObservations {
		if row.TaxonGroup == "fish" && row.TaxonSizeClassLookup != "" {
			t.Fatalf("combined board leaked a size class: %+v", row)
		}
	}
	combinedRes, err := repo.SubmitSurvey(ctx, combined, nil)
	if err != nil {
		t.Fatalf("combined submission: %v", err)
	}
	mergeAndConfirmFixture(t, ctx, repo, combinedRes.EventDBID)
	if err = repo.SetPublication(ctx, combinedRes.EventDBID, "published", actor); err != nil {
		t.Fatalf("combined publication: %v", err)
	}
	var fishCount, classified, total int
	if err = tx.QueryRow(ctx, `SELECT count(*),count(*) FILTER (WHERE COALESCE(x.size_class,'')<>''),sum(b.count) FILTER (WHERE x.name_en='Parrotfish') FROM belt_observation b JOIN transect t ON t.id=b.transect_id JOIN taxon x ON x.id=b.taxon_id WHERE t.event_id=$1 AND t.method='belt_fish'`, combinedRes.EventID).Scan(&fishCount, &classified, &total); err != nil || fishCount != 36 || classified != 0 || total != 28 {
		t.Fatalf("combined persisted values: rows=%d classified=%d parrot=%d: %v", fishCount, classified, total, err)
	}
	if err = tx.QueryRow(ctx, `SELECT count(*) FROM belt_observation b JOIN transect t ON t.id=b.transect_id WHERE t.event_id=$1 AND t.method='belt_fish'`, res.EventID).Scan(&fishCount); err != nil || fishCount != 56 {
		t.Fatalf("split persisted rows=%d: %v", fishCount, err)
	}
	// Read through the staff API and the edit/export source, checking every value.
	detail, err := repo.Event(ctx, combinedRes.EventDBID)
	if err != nil {
		t.Fatal(err)
	}
	read := map[string]int{}
	for _, tr := range detail.Transects {
		for _, b := range tr.Belt {
			if b.Group == "fish" {
				if b.Size != "" {
					t.Fatal("staff readback invented a size")
				}
				read[fmt.Sprintf("%s:%d", b.NameEN, b.Segment)] = b.Count
			}
		}
	}
	for _, b := range combined.BeltObservations {
		if b.TaxonGroup == "fish" && (b.Count == nil || read[fmt.Sprintf("%s:%d", b.TaxonNameENLookup, b.Segment)] != *b.Count) {
			t.Fatalf("staff readback changed %s/%d", b.TaxonNameENLookup, b.Segment)
		}
	}
	var reopened []byte
	if err = tx.QueryRow(ctx, `SELECT reef_submission_from_event($1)`, combinedRes.EventDBID).Scan(&reopened); err != nil {
		t.Fatal(err)
	}
	var editable service.ReefCheckSurveySubmission
	if err = json.Unmarshal(reopened, &editable); err != nil {
		t.Fatal(err)
	}
	if err = validateSubmissionFishBoard(ctx, tx, editable); err != nil {
		t.Fatalf("reopened combined board invalid: %v", err)
	}
	var classifiedValues int
	if err = tx.QueryRow(ctx, `SELECT count(*) FROM transect t CROSS JOIN LATERAL reef_location_chart_samples(t.id,ARRAY['fish_size','grouper_size']) a WHERE t.event_id=$1 AND a.key<>'sweetlips' AND a.value IS NOT NULL`, combinedRes.EventID).Scan(&classifiedValues); err != nil || classifiedValues != 0 {
		t.Fatalf("combined totals leaked to size charts: %d %v", classifiedValues, err)
	}
	// No success receipt or source may be created for an unresolved catalog row.
	badCatalog := combined
	badCatalog.BeltObservations = append([]service.ReefCheckBeltObservationInput(nil), combined.BeltObservations...)
	for i := range badCatalog.BeltObservations {
		if badCatalog.BeltObservations[i].TaxonNameENLookup == "Parrotfish" {
			badCatalog.BeltObservations[i].TaxonNameENLookup = "Unknown catalog fish"
		}
	}
	if _, err = repo.SubmitSurvey(ctx, badCatalog, nil); !errors.Is(err, service.ErrValidation) || !strings.Contains(err.Error(), "Unknown catalog fish") {
		t.Fatalf("unknown taxon receipt: %v", err)
	}
	wrongMode := combined
	wrongMode.Transects = append([]service.ReefCheckTransectInput(nil), combined.Transects...)
	for i := range wrongMode.Transects {
		if wrongMode.Transects[i].Method == "belt_fish" {
			wrongMode.Transects[i].FishSizeMode = "split"
			wrongMode.Transects[i].FishLengthMode = "split"
		}
	}
	if _, err = repo.SubmitSurvey(ctx, wrongMode, nil); !errors.Is(err, service.ErrValidation) {
		t.Fatalf("mode mismatch received a receipt: %v", err)
	}
	draft["fishLengthMode"] = json.RawMessage(`"split"`)
	// Only unassessed scientific percentages may be NA in a new v5 entry.
	var impactsByCell map[string]string
	if err = json.Unmarshal(draft["impact"], &impactsByCell); err != nil {
		t.Fatal(err)
	}
	impactsByCell["5:2"] = "NA"
	draft["impact"], _ = json.Marshal(impactsByCell)
	draft["missingReason"] = json.RawMessage(`"Fixture: not recorded"`)
	unknown := export("13:30", "", 0)
	unknownRes, err := repo.SubmitSurvey(ctx, unknown, nil)
	if err != nil {
		t.Fatalf("explicit NA rejected: %v", err)
	}
	mergeAndConfirmFixture(t, ctx, repo, unknownRes.EventDBID)
	var value *float64
	var status string
	if err = tx.QueryRow(ctx, `SELECT b.raw_value::float8,b.record_status FROM impact_observation b JOIN transect t ON t.id=b.transect_id JOIN impact_type x ON x.id=b.impact_type_id WHERE t.event_id=$1 AND x.name_en='Bleaching (% of population)' AND b.segment=2`, unknownRes.EventID).Scan(&value, &status); err != nil || value != nil || status != "not_recorded" {
		t.Fatalf("NA was converted: %v/%s/%v", value, status, err)
	}
	for _, mode := range []string{"split", "combined"} {
		clock := "06:00"
		want := 56
		if mode == "combined" {
			clock = "07:00"
			want = 36
		}
		created, e := repo.CreateEvent(ctx, service.ReefDataCreateInput{SiteID: site, StartDate: "2026-11-03", EndDate: "2026-11-03", SurveyDate: "2026-11-03", EventTime: clock, DepthM: 5, Methods: []string{"belt_fish"}, FishSizeMode: mode})
		if e != nil {
			t.Fatal(e)
		}
		if len(created.Transects) != 1 || len(created.Transects[0].Belt) != want {
			t.Fatalf("staff %s board not %d rows", mode, want)
		}
		tr := created.Transects[0]
		for _, b := range tr.Belt {
			if mode == "combined" && b.Size != "" {
				t.Fatal("staff total board contains a size bin")
			}
		}
		// Editing a stored total keeps its taxon identity and does not add bins.
		updated, e := repo.Update(ctx, tr.ID, service.ReefDataUpdate{Changes: []service.ReefDataChange{{Kind: "belt", ID: tr.Belt[0].ID, Value: v5Pointer(11.0)}}})
		if e != nil || len(updated.Belt) != want {
			t.Fatalf("staff board edit: %v", e)
		}
	}

}
