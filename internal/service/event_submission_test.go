package service

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSubmissionMergeIdentityAndConflicts(t *testing.T) {
	a := EventSubmission{ID: 1, Payload: json.RawMessage(`{"format":"fixture","event":{"site_id":1,"survey_date":"2026-12-19","event_time":"09:00","depth_m":5},"transects":[{"method":"belt_fish","transect_key":"a","recorders":["甲"]}],"belt_observations":[{"transect_key":"a","taxon_group":"fish","taxon_name_en__lookup":"Snapper","segment":1,"count":0},{"transect_key":"a","taxon_group":"fish","taxon_name_en__lookup":"Snapper","segment":2,"count":null}]}`)}
	b := EventSubmission{ID: 2, Payload: json.RawMessage(`{"format":"fixture","event":{"site_id":1,"survey_date":"2026-12-19","event_time":"09:00","depth_m":5},"transects":[{"method":"belt_fish","transect_key":"different","recorders":["乙"]}],"belt_observations":[{"transect_key":"different","taxon_group":"fish","taxon_name_en__lookup":"Snapper","segment":2,"count":3},{"transect_key":"different","taxon_group":"fish","taxon_name_en__lookup":"Snapper","segment":1,"count":0}]}`)}
	fields, err := MergeFields([]EventSubmission{a, b})
	if err != nil {
		t.Fatal(err)
	}
	resolutions := map[string]json.RawMessage{}
	n := 0
	for _, f := range fields {
		if f.Conflict && !strings.HasSuffix(f.Path, "/recorders") {
			n++
			resolutions[f.Path] = json.RawMessage(`3`)
		}
	}
	if n != 1 {
		t.Fatalf("expected one measurement conflict, got %d: %+v", n, fields)
	}
	if _, err = ResolveMerge(fields, nil); err == nil {
		t.Fatal("unresolved conflict accepted")
	}
	sub, err := ResolveMerge(fields, resolutions)
	if err != nil {
		t.Fatal(err)
	}
	if len(sub.BeltObservations) != 2 || len(sub.Transects) != 1 || len(sub.Transects[0].Recorders) != 2 {
		t.Fatalf("merge lost rows/contributors: %+v", sub)
	}
	for _, o := range sub.BeltObservations {
		if o.TransectKey != "belt_fish" {
			t.Fatal("source-local reference leaked")
		}
		if o.Segment == 2 && (o.Count == nil || *o.Count != 3) {
			t.Fatal("resolution lost")
		}
	}
	resolutions["/unknown"] = json.RawMessage(`0`)
	if _, err = ResolveMerge(fields, resolutions); err == nil {
		t.Fatal("unknown resolution accepted")
	}
}
func TestMergeDoesNotStoreActivitySecret(t *testing.T) {
	fields, err := MergeFields([]EventSubmission{{ID: 1, Payload: json.RawMessage(`{"activity_code":"SECRET","event":{"depth_m":5}}`)}})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range fields {
		if strings.Contains(f.Path, "activity_code") {
			t.Fatal("activity secret leaked")
		}
	}
}

func TestMergeDifferentSurveyMethodsDoesNotConflictOnUnusedMetadata(t *testing.T) {
	line := EventSubmission{ID: 1, Payload: json.RawMessage(`{"format":"reefcheck-web-v4","bleaching_mode":"point_marks","rkc_bleaching_note":"現場記錄","other_damage_note":"","transects":[{"method":"line","recorders":["甲"]}],"handboard_photos":[{"id":"00000000-0000-4000-8000-000000000001","method":"line"}]}`)}
	fish := EventSubmission{ID: 2, Payload: json.RawMessage(`{"format":"reefcheck-web-v4","bleaching_mode":"","rkc_bleaching_note":"","other_damage_note":"","transects":[{"method":"belt_fish","recorders":["乙"]}],"handboard_photos":[{"id":"00000000-0000-4000-8000-000000000002","method":"belt_fish"}]}`)}
	fields, err := MergeFields([]EventSubmission{line, fish})
	if err != nil {
		t.Fatal(err)
	}
	result, err := ResolveMerge(fields, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Transects) != 2 || len(result.HandboardPhotos) != 2 || result.BleachingMode != "point_marks" || result.RKCNote != "現場記錄" {
		t.Fatalf("union lost method-specific data: %+v", result)
	}
}
