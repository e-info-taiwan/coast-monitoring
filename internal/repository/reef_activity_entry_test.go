package repository

import (
	"encoding/json"
	"testing"

	"coast-monitoring/internal/service"
)

func TestResumeSharedConditionsKeepUnknownAndConflicts(t *testing.T) {
	source := func(id int64, method string, water, visibility *float64) service.EventSubmission {
		raw, err := json.Marshal(service.ReefCheckSurveySubmission{Transects: []service.ReefCheckTransectInput{{TransectKey: method, Method: method, WaterTempC: water, VisibilityM: visibility}}})
		if err != nil {
			t.Fatal(err)
		}
		return service.EventSubmission{ID: id, Payload: raw}
	}
	a := source(1, "line", v5Pointer(26.5), v5Pointer(10.0))
	b := source(2, "belt_fish", nil, nil)
	var state service.ReefActivityEntryEvent
	if err := summarizeEntrySources(&state, []service.EventSubmission{a, b}); err != nil {
		t.Fatal(err)
	}
	if state.WaterTempC == nil || *state.WaterTempC != 26.5 || state.VisibilityMinM == nil || *state.VisibilityMinM != 10 || state.VisibilityMaxM == nil || *state.VisibilityMaxM != 10 {
		t.Fatalf("missing common conditions: %+v", state)
	}
	c := source(3, "belt_invert", v5Pointer(27.0), v5Pointer(8.0))
	state = service.ReefActivityEntryEvent{}
	if err := summarizeEntrySources(&state, []service.EventSubmission{a, c, a}); err != nil {
		t.Fatal(err)
	}
	if !state.HasConflicts || state.WaterTempC != nil || state.VisibilityMinM != nil || state.VisibilityMaxM != nil {
		t.Fatalf("conflicting values reused: %+v", state)
	}
}
