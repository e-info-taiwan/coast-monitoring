package repository

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"os"
	"strings"
	"testing"

	"coast-monitoring/internal/service"
)

func v5Pointer[T any](v T) *T { return &v }

func TestV5SubmissionScopeContinuationAndRoundTrip(t *testing.T) {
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
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	var site, activity, cid, otherSite int
	must(tx.QueryRow(ctx, `INSERT INTO site(name_zh,site_code) VALUES('V5 fixture','TEST-V5') RETURNING id`).Scan(&site))
	must(tx.QueryRow(ctx, `INSERT INTO site(name_zh,site_code) VALUES('V5 outside','TEST-V5-OUT') RETURNING id`).Scan(&otherSite))
	must(tx.QueryRow(ctx, `INSERT INTO public_content(kind,data) VALUES('activity','{"title":"V5 fixture"}') RETURNING id`).Scan(&cid))
	code := "RC-V5-TEST-ENTRY"
	must(tx.QueryRow(ctx, `INSERT INTO reef_check_activity(activity_content_id,name,code_hash,start_date,end_date) VALUES($1,'V5 fixture',$2,'2026-12-01','2026-12-31') RETURNING id`, cid, activityHash(code)).Scan(&activity))
	_, err = tx.Exec(ctx, `INSERT INTO reef_check_activity_site(activity_id,site_id) VALUES($1,$2)`, activity, site)
	must(err)
	repo := NewReefDataRepository(tx)
	cfg, err := repo.Config(ctx)
	must(err)
	board := cfg.EntryBoards["reefcheck-web-v5"]
	var img bytes.Buffer
	must(png.Encode(&img, image.NewRGBA(image.Rect(0, 0, 2, 2))))
	makeSub := func(method string) service.ReefCheckSurveySubmission {
		t.Helper()
		photo, e := repo.UploadHandboardPhoto(ctx, service.HandboardPhotoUpload{ActivityCode: code, SiteID: site, SurveyDate: "2026-12-29", Method: method, Bytes: img.Bytes(), OriginalFilename: "fixture.png"})
		must(e)
		sub := service.ReefCheckSurveySubmission{Format: "reefcheck-web-v5", ActivityCode: code, HandboardPhotos: []service.HandboardPhoto{photo}, Event: service.ReefCheckEventInput{SiteID: site, SurveyDate: "2026-12-29", EventTime: "09:30", DepthM: 5}, EntryMetadata: service.ReefCheckEntryMetadata{EndTime: "10:30", DestructiveStorm: v5Pointer(false), Weather: "Sunny"}, Transects: []service.ReefCheckTransectInput{{TransectKey: method, Method: method, Recorders: []string{"Recorder " + method}, TeamLeader: "Leader", TeamScientist: "Scientist", WaterTempC: v5Pointer(26.5), VisibilityMinM: v5Pointer(10.0), VisibilityMaxM: v5Pointer(10.0)}}}
		if method == "line" {
			sub.BleachingMode = "point_marks"
			sub.RKCNote = "Observed storm damage"
			sub.Transects[0].CoralMorphology = "classified"
			for seg := 1; seg <= 4; seg++ {
				for i := 0; i < 40; i++ {
					p := service.ReefCheckSubstratePointInput{TransectKey: method, Segment: seg, PositionM: float64((seg-1)*25) + float64(i)/2, SubstrateLayer: "surface", SubstrateCode: "RC", RawInputCode: v5Pointer("6")}
					if i < 5 {
						p.SubstrateCode = "RKC"
						p.RawInputCode = v5Pointer("3")
					}
					if i == 5 {
						p.SubstrateCode = "HC-a"
						p.RawInputCode = v5Pointer("a")
						p.HealthStatus = v5Pointer("bleached")
						p.DiseaseStatus = v5Pointer(false)
					}
					if i == 6 {
						p.SubstrateCode = "SI(HC-b)"
						p.RawInputCode = v5Pointer("9b")
						p.HealthStatus = v5Pointer("bleached")
						p.DiseaseStatus = v5Pointer(true)
					}
					if i == 7 {
						p.SubstrateCode = "SC"
						p.RawInputCode = v5Pointer("2")
						p.HealthStatus = v5Pointer("not_bleached")
					}
					if i == 8 || i == 9 {
						shape := "a"
						if i == 9 {
							shape = "c"
						}
						p.SubstrateCode = "SI(HC-" + shape + ")"
						p.RawInputCode = v5Pointer("9" + shape)
						p.HealthReviewed = v5Pointer(true)
						p.DiseaseStatus = v5Pointer(false)
						if i == 9 {
							p.HealthStatus = v5Pointer("not_bleached")
						}
					}
					sub.SubstratePoints = append(sub.SubstratePoints, p)
				}
			}
		} else {
			if method == "belt_fish" {
				sub.Transects[0].FishLengthMode = "split"
			} else {
				sub.OtherDamageNote = "Observed other damage"
			}
			for _, x := range board.Taxa {
				if (x.TaxonGroup == "fish") != (method == "belt_fish") || x.IsAggregate || ((x.NameEN == "Grouper" || x.NameEN == "Parrotfish") && x.SizeClass == "") {
					continue
				}
				for seg := 1; seg <= 4; seg++ {
					sub.BeltObservations = append(sub.BeltObservations, service.ReefCheckBeltObservationInput{TransectKey: method, TaxonGroup: x.TaxonGroup, TaxonNameENLookup: x.NameEN, TaxonSizeClassLookup: x.SizeClass, Segment: seg, Count: v5Pointer(0), RecordStatus: "recorded"})
				}
			}
			if method == "belt_invert" {
				for seg := 1; seg <= 4; seg++ {
					sub.BeltObservations = append(sub.BeltObservations, service.ReefCheckBeltObservationInput{TransectKey: method, TaxonGroup: "rare", TaxonNameENLookup: "Other: Fixture ray", TaxonLocalRowID: "local-rare-1", Segment: seg, Count: v5Pointer(2), RecordStatus: "recorded", ObservedSize: "50 cm", Notes: "Rare fixture observation"})
				}
				for _, x := range board.Impacts {
					if x.HasRawCount {
						x.ValueType = "count"
					}
					for seg := 1; seg <= 4; seg++ {
						sub.ImpactObservations = append(sub.ImpactObservations, service.ReefCheckImpactObservationInput{TransectKey: method, ImpactGroup: x.ImpactGroup, ImpactNameENLookup: x.NameEN, ImpactValueType: x.ValueType, Segment: seg, RawValue: v5Pointer(1.0), RecordStatus: "recorded"})
					}
				}
			}
		}
		return sub
	}
	line := makeSub("line")
	for _, tc := range []struct {
		name   string
		change func(*service.ReefCheckSurveySubmission)
	}{
		{"invalid code", func(s *service.ReefCheckSurveySubmission) { s.ActivityCode = "RC-INVALID-CODE" }},
		{"outside date", func(s *service.ReefCheckSurveySubmission) { s.Event.SurveyDate = "2027-01-01" }},
		{"outside site", func(s *service.ReefCheckSurveySubmission) { s.Event.SiteID = otherSite }},
		{"photo date", func(s *service.ReefCheckSurveySubmission) { s.Event.SurveyDate = "2026-12-28" }},
		{"missing photo", func(s *service.ReefCheckSurveySubmission) { s.HandboardPhotos = nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := line
			tc.change(&s)
			if _, e := repo.SubmitSurvey(ctx, s, nil); !errors.Is(e, service.ErrValidation) {
				t.Fatalf("scope accepted: %v", e)
			}
		})
	}
	state, err := repo.VerifyActivityEntry(ctx, code)
	must(err)
	if len(state.Events) != 0 {
		t.Fatal("failed submissions wrote events")
	}
	initial, err := repo.SubmitSurvey(ctx, line, nil)
	must(err)
	state, err = repo.VerifyActivityEntry(ctx, code)
	must(err)
	if len(state.Events) != 1 || state.Events[0].EventDBID != initial.EventDBID || !state.Events[0].Methods["line"].Submitted || len(state.Events[0].RemainingMethods) != 2 || state.Events[0].Methods["line"].TeamLeaders[0] != "Leader" {
		t.Fatalf("resume state: %+v", state.Events)
	}
	fish := makeSub("belt_fish")
	fish.EventDBID = &initial.EventDBID
	resumed, err := repo.SubmitSurvey(ctx, fish, nil)
	must(err)
	if resumed.EventDBID != initial.EventDBID {
		t.Fatal("second device created another tank")
	}
	invert := makeSub("belt_invert")
	invert.EventDBID = &initial.EventDBID
	_, err = repo.SubmitSurvey(ctx, invert, nil)
	must(err)
	state, err = repo.VerifyActivityEntry(ctx, code)
	must(err)
	if state.Events[0].CanContinue || len(state.Events[0].SubmittedMethods) != 3 || state.Events[0].HasConflicts {
		t.Fatalf("all-method status: %+v", state.Events[0])
	}
	safe, _ := json.Marshal(state)
	for _, secret := range []string{code, line.HandboardPhotos[0].ID, "Fixture ray", "substrate_points", "handboard_photos", "submitted_by"} {
		if strings.Contains(string(safe), secret) {
			t.Fatalf("resume response leaked %s", secret)
		}
	}
	mergeAndConfirmFixture(t, ctx, repo, initial.EventDBID)
	detail, err := repo.Event(ctx, initial.EventDBID)
	must(err)
	var lineID int
	for _, tr := range detail.Transects {
		if tr.Method == "line" {
			lineID = tr.ID
			if !tr.PointMarks || tr.CoralMorphology != "classified" || tr.RKCNote == nil || *tr.RKCNote != line.RKCNote || len(tr.DerivedBleaching) != 4 {
				t.Fatalf("line metadata lost: %+v", tr)
			}
			for _, p := range tr.Points {
				if p.Code == "SI(HC-a)" && (p.RawInputCode == nil || *p.RawInputCode != "9a" || !p.HealthReviewed || p.HealthStatus != nil || p.IsBleached != nil || p.DiseaseStatus == nil || *p.DiseaseStatus) {
					t.Fatalf("reviewed unknown changed: %+v", p)
				}
				if p.Code == "SI(HC-c)" && (p.RawInputCode == nil || *p.RawInputCode != "9c" || !p.HealthReviewed || p.HealthStatus == nil || *p.HealthStatus != "not_bleached") {
					t.Fatalf("9c changed: %+v", p)
				}

				if p.Code == "SI(HC-b)" && (p.RawInputCode == nil || *p.RawInputCode != "9b" || p.DiseaseStatus == nil || !*p.DiseaseStatus || p.HealthStatus == nil || *p.HealthStatus != "bleached") {
					t.Fatalf("mud point lost: %+v", p)
				}
			}
		}
		if tr.Method == "belt_invert" && tr.OtherDamageNote != invert.OtherDamageNote {
			t.Fatal("damage note lost")
		}
	}
	var total, rare int
	must(tx.QueryRow(ctx, `SELECT total FROM substrate_bleaching_summary WHERE transect_id=$1 AND code='HC'`, lineID).Scan(&total))
	if total != 4 {
		t.Fatalf("surface count included mud or lost v5: %d", total)
	}
	must(tx.QueryRow(ctx, `SELECT count(*) FROM belt_observation b JOIN transect t ON t.id=b.transect_id JOIN taxon x ON x.id=b.taxon_id WHERE t.event_id=$1 AND x.name_en='Other: Fixture ray' AND b.observed_size='50 cm' AND b.notes='Rare fixture observation'`, initial.EventID).Scan(&rare))
	if rare != 4 {
		t.Fatalf("named rare rows lost: %d", rare)
	}
	var snapshot service.ReefCheckSurveySubmission
	var raw []byte
	must(tx.QueryRow(ctx, `SELECT reef_submission_from_event($1)`, initial.EventDBID).Scan(&raw))
	must(json.Unmarshal(raw, &snapshot))
	if snapshot.Format != "reefcheck-web-v5" || len(snapshot.HandboardPhotos) != 3 {
		t.Fatalf("reopen lost format/photos: %s/%d", snapshot.Format, len(snapshot.HandboardPhotos))
	}
	for _, p := range snapshot.SubstratePoints {
		if p.SubstrateCode == "SI(HC-a)" && (p.HealthReviewed == nil || !*p.HealthReviewed || p.HealthStatus != nil || p.IsBleached != nil) {
			t.Fatalf("unknown lost in reopen: %+v", p)
		}

		if p.SubstrateLayer == "surface" && p.RawInputCode == nil {
			t.Fatal("reopen lost raw code")
		}
	}
	// Conflicting repeats stay as sources; another time remains an identity-review candidate.
	conflict := makeSub("line")
	conflict.EventDBID = &initial.EventDBID
	conflict.SubstratePoints[0].SubstrateCode = "RC"
	conflict.SubstratePoints[0].RawInputCode = v5Pointer("6")
	_, err = repo.SubmitSurvey(ctx, conflict, nil)
	must(err)
	state, err = repo.VerifyActivityEntry(ctx, code)
	must(err)
	if !state.Events[0].HasConflicts || state.Events[0].Methods["line"].SubmissionCount < 2 {
		t.Fatal("repeat/conflict hidden")
	}
	otherTime := makeSub("line")
	otherTime.Event.EventTime = "11:00"
	later, err := repo.SubmitSurvey(ctx, otherTime, nil)
	must(err)
	if later.Status != "identity_review" {
		t.Fatal("different time silently considered independent")
	}
	state, err = repo.VerifyActivityEntry(ctx, code)
	must(err)
	if len(state.Events) != 2 || !state.Events[0].IdentityPending || !state.Events[1].IdentityPending {
		t.Fatal("identity candidates missing")
	}
	// Scope and lifecycle changes apply on refresh and submission, not just initial verification.
	_, err = tx.Exec(ctx, `UPDATE event SET publication_status='archived' WHERE id=$1`, later.EventDBID)
	must(err)
	state, err = repo.VerifyActivityEntry(ctx, code)
	must(err)
	if len(state.Events) != 1 {
		t.Fatal("archived tank offered")
	}
	otherTime.EventDBID = &later.EventDBID
	if _, err = repo.SubmitSurvey(ctx, otherTime, nil); !errors.Is(err, service.ErrConflict) {
		t.Fatal("archived tank accepted", err)
	}

	// A v4 fish board can join v5 line/invert without imposing v5 rows on old methods.
	var mixedID int
	for _, method := range []string{"line", "belt_fish", "belt_invert"} {
		part := makeSub(method)
		part.Event.DepthM = 10
		part.Event.EventTime = "14:00"
		part.EntryMetadata.EndTime = "15:00"
		if method == "belt_fish" {
			part.Format = "reefcheck-web-v4"
			kept := part.BeltObservations[:0]
			for _, b := range part.BeltObservations {
				if b.TaxonNameENLookup != "Parrotfish" || b.TaxonSizeClassLookup != "<20cm" {
					kept = append(kept, b)
				}
			}
			part.BeltObservations = kept
		}
		if mixedID > 0 {
			part.EventDBID = &mixedID
		}
		saved, e := repo.SubmitSurvey(ctx, part, nil)
		must(e)
		mixedID = saved.EventDBID
	}
	mergeAndConfirmFixture(t, ctx, repo, mixedID)
	var formats []string
	must(tx.QueryRow(ctx, `SELECT array_agg(t.entry_format ORDER BY t.method) FROM transect t JOIN event e ON e.event_id=t.event_id WHERE e.id=$1`, mixedID).Scan(&formats))
	if strings.Join(formats, ",") != "reefcheck-web-v5,reefcheck-web-v4,reefcheck-web-v5" {
		t.Fatalf("mixed board versions lost: %v", formats)
	}
	mixed, err := repo.Event(ctx, mixedID)
	must(err)
	for _, tr := range mixed.Transects {
		if tr.Method == "line" && (!tr.PointMarks || len(tr.DerivedBleaching) != 4 || tr.CoralMorphology != "classified") {
			t.Fatal("mixed-version point mode lost")
		}
	}
	// A separate valid activity code cannot list or append this activity's tank.
	var otherCID, otherActivity int
	otherCode := "RC-V5-OTHER-ACTIVITY"
	must(tx.QueryRow(ctx, `INSERT INTO public_content(kind,data) VALUES('activity','{"title":"Other fixture"}') RETURNING id`).Scan(&otherCID))
	must(tx.QueryRow(ctx, `INSERT INTO reef_check_activity(activity_content_id,name,code_hash,start_date,end_date) VALUES($1,'Other',$2,'2026-12-01','2026-12-31') RETURNING id`, otherCID, activityHash(otherCode)).Scan(&otherActivity))
	_, err = tx.Exec(ctx, `INSERT INTO reef_check_activity_site(activity_id,site_id) VALUES($1,$2)`, otherActivity, site)
	must(err)
	outside, err := repo.VerifyActivityEntry(ctx, otherCode)
	must(err)
	if len(outside.Events) != 0 {
		t.Fatal("other activity disclosed tanks")
	}
	foreign := makeSub("line")
	foreign.ActivityCode = otherCode
	foreign.EventDBID = &initial.EventDBID
	if _, err = repo.SubmitSurvey(ctx, foreign, nil); !errors.Is(err, service.ErrValidation) {
		t.Fatal("foreign photo accepted", err)
	}
	photo, err := repo.UploadHandboardPhoto(ctx, service.HandboardPhotoUpload{ActivityCode: otherCode, SiteID: site, SurveyDate: "2026-12-29", Method: "line", Bytes: img.Bytes()})
	must(err)
	foreign.HandboardPhotos = []service.HandboardPhoto{photo}
	if _, err = repo.SubmitSurvey(ctx, foreign, nil); !errors.Is(err, service.ErrValidation) {
		t.Fatal("foreign event accepted", err)
	}
	_, err = tx.Exec(ctx, `DELETE FROM reef_check_activity_site WHERE activity_id=$1 AND site_id=$2`, activity, site)
	must(err)
	outside, err = repo.VerifyActivityEntry(ctx, code)
	must(err)
	if len(outside.Events) != 0 {
		t.Fatal("removed site disclosed")
	}
	_, err = tx.Exec(ctx, `INSERT INTO reef_check_activity_site(activity_id,site_id) VALUES($1,$2)`, activity, site)
	must(err)
	for _, q := range []string{`UPDATE reef_check_activity SET is_active=false WHERE id=$1`, `UPDATE reef_check_activity SET is_active=true,expires_at=now()-interval '1 minute' WHERE id=$1`, `UPDATE reef_check_activity SET expires_at=NULL,code_hash='rotated' WHERE id=$1`} {
		_, err = tx.Exec(ctx, q, activity)
		must(err)
		if _, err = repo.VerifyActivityEntry(ctx, code); !errors.Is(err, service.ErrValidation) {
			t.Fatal("invalid capability read", err)
		}
		if _, err = repo.SubmitSurvey(ctx, line, nil); !errors.Is(err, service.ErrValidation) {
			t.Fatal("invalid capability write", err)
		}
	}
}
