package service

import (
	"testing"
	"time"
)

func TestActivityEditorTypesAndExpiry(t *testing.T) {
	location := 1
	base := PublicContentInput{Kind: "activity", Data: ContentData{Title: "Test", Recruitment: "reef_check", ReefLocationID: &location, StartAt: "2030-01-01T23:00:00Z", EndAt: "2030-01-02T16:30:00Z", EntryEnabled: true, SiteIDs: []int{1}}}
	in := base
	if err := in.Validate(); err != nil {
		t.Fatal(err)
	}
	if in.Status != "draft" || in.Data.ExpiresAt == nil || in.Data.ExpiresAt.Format(time.RFC3339) != "2030-01-03T22:00:00+08:00" {
		t.Fatalf("defaults: %+v", in)
	}
	custom, _ := time.Parse(time.RFC3339, "2030-01-05T10:15:00+08:00")
	in = base
	in.Data.ExpiresAt = &custom
	in.Data.RegistrationDeadline = &custom
	if err := in.Validate(); err != nil || !in.Data.ExpiresAt.Equal(custom) || !in.Data.RegistrationDeadline.Equal(custom) {
		t.Fatal("custom dates lost", err)
	}
	in = base
	in.Data.ReefLocationID = nil
	if in.Validate() == nil {
		t.Fatal("missing location accepted")
	}
	for _, kind := range []string{"ocean_lecture", "ecodiver"} {
		in = base
		in.Data.Recruitment = kind
		if in.Validate() == nil {
			t.Fatal("non-survey activity accepted entry scope")
		}
		in.Data.EntryEnabled = false
		in.Data.SiteIDs = nil
		in.Data.ReefLocationID = nil
		in.Data.Location = "自由文字地點"
		if err := in.Validate(); err != nil {
			t.Fatal(err)
		}
	}
	in = base
	in.Data.Recruitment = "unknown"
	if in.Validate() == nil {
		t.Fatal("unknown type accepted")
	}
}
