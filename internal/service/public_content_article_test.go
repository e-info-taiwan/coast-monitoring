package service

import (
	"errors"
	"strings"
	"testing"
)

func TestArticleSummaryAndSurveyDate(t *testing.T) {
	for _, category := range []string{"news", "observation_report"} {
		for _, token := range []string{"字", "a", "🐠"} {
			for _, length := range []int{0, 64, 65} {
				in := PublicContentInput{Kind: "article", Data: ContentData{Title: "調查報告", Category: category, ExternalURL: "https://example.org/report", Summary: strings.Repeat(token, length), Date: "2026-12-15", SurveyDate: "2026-10-28"}}
				err := in.Validate()
				if length <= 64 && err != nil {
					t.Fatal(err)
				}
				if length > 64 && (!errors.Is(err, ErrValidation) || !strings.Contains(err.Error(), "64")) {
					t.Fatalf("length %d: %v", length, err)
				}
				if in.Data.Date != "2026-12-15" || in.Data.SurveyDate != "2026-10-28" {
					t.Fatal("dates must remain independent")
				}
			}
		}
	}
	for _, date := range []string{"", "2024-02-29", "2026-02-29", "2026-13-01", "2026/10/28"} {
		in := PublicContentInput{Kind: "article", Data: ContentData{Title: "報告", ExternalURL: "https://example.org/report", SurveyDate: date}}
		err := in.Validate()
		if date == "" || date == "2024-02-29" {
			if err != nil {
				t.Fatal(err)
			}
		} else if !errors.Is(err, ErrValidation) {
			t.Fatalf("invalid date accepted: %s", date)
		}
	}
}
