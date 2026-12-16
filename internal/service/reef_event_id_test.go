package service

import (
	"errors"
	"math"
	"testing"
)

func TestReefEventID(t *testing.T) {
	for _, tc := range []struct {
		clock string
		depth float64
		want  string
	}{
		{"09:30", 5, "RC_20261028_HBG_0930_5"},
		{"09-30", 5, "RC_20261028_HBG_0930_5"},
		{"", 5, "RC_20261028_HBG_na_5"},
		{"na", 5, "RC_20261028_HBG_na_5"},
		{"00:00", 5.5, "RC_20261028_HBG_0000_5.5"},
		{"23:59", 100, "RC_20261028_HBG_2359_100"},
	} {
		got, err := ReefEventID("HBG", "2026-10-28", tc.clock, tc.depth)
		if err != nil || got != tc.want {
			t.Fatalf("%+v: %q %v", tc, got, err)
		}
	}
	for _, tc := range []struct {
		code, date, clock string
		depth             float64
	}{
		{"", "2026-10-28", "09:30", 5},
		{"後壁湖花園", "2026-10-28", "09:30", 5},
		{"HBG_bad", "2026-10-28", "09:30", 5},
		{"HBG", "2026-02-30", "09:30", 5},
		{"HBG", "2026-10-28", "24:00", 5},
		{"HBG", "2026-10-28", "09:", 5},
		{"HBG", "2026-10-28", "09:30", math.NaN()},
		{"HBG", "2026-10-28", "09:30", 0},
	} {
		if _, err := ReefEventID(tc.code, tc.date, tc.clock, tc.depth); !errors.Is(err, ErrValidation) {
			t.Fatalf("accepted invalid %+v: %v", tc, err)
		}
	}
}

func TestCreateEventAllowsUnrecordedTime(t *testing.T) {
	for _, clock := range []string{"", "na", "09-30"} {
		in := ReefDataCreateInput{SiteID: 1, SurveyDate: "2026-10-28", EventTime: clock, DepthM: 5, Methods: []string{"line"}}
		if err := in.Validate(nil); err != nil {
			t.Fatal(err)
		}
		want := "na"
		if clock == "09-30" {
			want = "09:30"
		}
		if in.EventTime != want {
			t.Fatal(in.EventTime)
		}
	}
}
