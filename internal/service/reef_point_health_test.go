package service

import "testing"

func TestPointHealthStatusValidationAndLegacyCompatibility(t *testing.T) {
	for _, tc := range []struct {
		name, code string
		status     *string
		flag       *bool
		valid      bool
	}{
		{"new positive", "HC", dataPtr("bleached"), nil, true},
		{"new confirmed negative", "SC", dataPtr("not_bleached"), nil, true},
		{"legacy positive", "HC", nil, dataPtr(true), true},
		{"legacy negative", "HC", nil, dataPtr(false), true},
		{"matching old and new", "HC", dataPtr("bleached"), dataPtr(true), true},
		{"conflicting fields", "HC", dataPtr("bleached"), dataPtr(false), false},
		{"not a health diagnosis", "HC", dataPtr("healthy"), nil, false},
		{"empty is not negative", "HC", dataPtr(""), nil, false},
		{"unknown coral", "HC", nil, nil, false},
		{"not applicable", "RC", nil, nil, true},
		{"noncoral cannot mark", "RC", dataPtr("not_bleached"), nil, false},
		{"mud composite supported", "SI(HC)", dataPtr("bleached"), nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := tabletFixture()
			p := &s.SubstratePoints[0]
			p.SubstrateCode = tc.code
			p.HealthStatus = tc.status
			p.IsBleached = tc.flag
			err := s.Validate()
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v: %v", tc.valid, err)
			}
			if err == nil && p.HealthStatus != nil {
				if p.IsBleached == nil || *p.IsBleached != (*p.HealthStatus == HealthStatusBleached) {
					t.Fatal("health and legacy flag diverged")
				}
			}
		})
	}
}

func TestReviewedUnknownBleachingIsIndependentOfDisease(t *testing.T) {
	for _, disease := range []*bool{nil, dataPtr(false), dataPtr(true)} {
		for _, reviewed := range []*bool{nil, dataPtr(false), dataPtr(true)} {
			s := tabletFixture()
			s.Format = "reefcheck-web-v5"
			s.EntryMetadata = ReefCheckEntryMetadata{EndTime: "10:30", DestructiveStorm: dataPtr(false), Weather: "Sunny"}
			s.Transects[0].WaterTempC = dataPtr(26.0)
			s.Transects[0].VisibilityM = dataPtr(10.0)
			for i := range s.SubstratePoints {
				s.SubstratePoints[i].RawInputCode = dataPtr("1")
				s.SubstratePoints[i].HealthStatus = dataPtr("not_bleached")
			}
			p := &s.SubstratePoints[0]
			p.IsBleached = nil
			p.HealthStatus = nil
			p.HealthReviewed = reviewed
			p.DiseaseStatus = disease
			// Exercise point review after the normal HTTP/photo metadata validation.
			err := s.validateTabletEntry()
			if (err == nil) != (reviewed != nil && *reviewed) {
				t.Fatalf("reviewed=%v disease=%v err=%v", reviewed, disease, err)
			}
			if p.HealthStatus != nil || p.IsBleached != nil {
				t.Fatal("unknown became negative")
			}
		}
	}
}
