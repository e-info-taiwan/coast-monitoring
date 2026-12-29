package service

import (
	"encoding/json"
	"net/url"
	"testing"
)

func TestMasterMatchingRequiresAllIdentifiersAgree(t *testing.T) {
	sites := []ReefDataSite{{ID: 1, SiteCode: "HBG", NameZH: "花園", NameEN: "Garden", HistoricalAliases: []string{"OldGarden"}}, {ID: 2, SiteCode: "LD15", NameEN: "LongDong", HistoricalAliases: []string{"Ambiguous"}}, {ID: 3, HistoricalAliases: []string{"Ambiguous"}}}
	for _, tc := range []struct {
		in   SiteImportIdentity
		want int
	}{
		{SiteImportIdentity{SiteCode: "HBG", NameEN: "OldGarden"}, 1},
		{SiteImportIdentity{SiteCode: "LD15", NameEN: "OldGarden"}, 0},
		{SiteImportIdentity{SiteCode: "HBG", NameEN: "Unknown"}, 0},
		{SiteImportIdentity{NameEN: "Ambiguous"}, 0}, {SiteImportIdentity{NameEN: "NewSite"}, 0},
	} {
		got := MatchImportSite(tc.in, sites)
		id := 0
		if got.SiteID != nil {
			id = *got.SiteID
		}
		if id != tc.want {
			t.Fatalf("%+v => %+v", tc, got)
		}
	}
}
func TestNewBoardRetainsHistoricalRawValues(t *testing.T) {
	for _, tc := range []struct {
		raw, code, mode string
		valid           bool
	}{
		{"0", "OT", "general", true}, {"10", "OT", "general", false}, {"OT", "OT", "general", false},
		{"9a", "SI(HC-a)", "classified", true}, {"9a", "SI(HC-a)", "general", false},
		{"91", "SI(HC)", "general", true}, {"92", "SI(SC)", "general", true}, {"1", "HC", "classified", false},
		{"0", "NA", "general", false}, {"NA", "NA", "general", true},
	} {
		err := ValidatePointRawInput(&tc.raw, tc.code, tc.mode)
		if (err == nil) != tc.valid {
			t.Fatal(tc, err)
		}
	}
}
func TestComparisonIndependentDepthsAndDates(t *testing.T) {
	q := url.Values{"selections": {"102:5,151:10,102:10"}, "chart_keys": {"coral_morphology"}, "from_date": {"2024-01-01"}, "to_date": {"2025-12-31"}}
	f, err := ParsePublicReefFilter(q)
	if err != nil {
		t.Fatal(err)
	}
	selections, err := ParseReefComparison(q)
	if err != nil || len(selections) != 3 || *selections[1].Depth != 10 || f.FromDate != "2024-01-01" {
		t.Fatal(selections, f, err)
	}
	q.Set("from_date", "2027-01-01")
	if _, err = ParsePublicReefFilter(q); err == nil {
		t.Fatal("inverted dates accepted")
	}
}
func TestObservationInfoRequiresExplicitStormAndEndTime(t *testing.T) {
	var m ReefCheckEntryMetadata
	if err := m.ValidateObservationInfo(true); err == nil {
		t.Fatal("missing end accepted")
	}
	m.EndTime = "16:00"
	yes := true
	m.DestructiveStorm = &yes
	if err := m.ValidateObservationInfo(true); err == nil {
		t.Fatal("missing storm time accepted")
	}
	m.LastStorm = "2024 summer"
	if err := m.ValidateObservationInfo(true); err != nil {
		t.Fatal(err)
	}
	var snap SiteDefaults
	if err := json.Unmarshal([]byte(`{"country":"Taiwan","email":"private@example.invalid","distance_shore_m":1.5}`), &snap); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(snap)
	var fields map[string]any
	json.Unmarshal(raw, &fields)
	if fields["email"] != nil {
		t.Fatal("private field retained")
	}
}
