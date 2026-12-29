package service

import "testing"

func TestAttendanceRequiresIdentityAndUniqueActivity(t *testing.T) {
	source := AttendanceSource{Key: "3", NameZH: "同名志工", Certificate: "Taiwan-73", ActivityName: "2025_潮境", Date: "2025-07-05"}
	people := []AttendancePerson{{ID: 1, NameZH: "同名志工", Certificate: "Taiwan-73", Active: true}, {ID: 2, NameZH: "同名志工", Certificate: "Taiwan-74", Active: true}}
	activities := []AttendanceActivity{{ID: 11, Title: "潮境-1", StartDate: "2025-07-05", EndDate: "2025-07-05", Status: "published", Category: "reef_check"}, {ID: 12, Title: "番仔澳", StartDate: "2025-07-05", EndDate: "2025-07-05", Status: "published", Category: "reef_check"}}
	match := MatchAttendance(source, people, activities)
	if match.DiverID != 1 || match.ActivityID != 11 || len(match.DiverCandidates) != 2 {
		t.Fatalf("exact certificate and place: %+v", match)
	}
	for _, tc := range []struct {
		name                     string
		change                   func(*AttendanceSource, []AttendancePerson, []AttendanceActivity)
		wantPerson, wantActivity int
	}{
		{"no certificate", func(s *AttendanceSource, p []AttendancePerson, a []AttendanceActivity) { s.Certificate = "" }, 0, 11},
		{"certificate mismatch", func(s *AttendanceSource, p []AttendancePerson, a []AttendanceActivity) { s.NameZH = "另一個人" }, 0, 11},
		{"disabled", func(s *AttendanceSource, p []AttendancePerson, a []AttendanceActivity) { p[0].Active = false }, 0, 11},
		{"duplicate certificate", func(s *AttendanceSource, p []AttendancePerson, a []AttendanceActivity) {
			p[1].Certificate = "Taiwan-73"
		}, 0, 11},
		{"ambiguous activity", func(s *AttendanceSource, p []AttendancePerson, a []AttendanceActivity) { a[1].Title = "潮境-2" }, 1, 0},
		{"cancelled source", func(s *AttendanceSource, p []AttendancePerson, a []AttendanceActivity) {
			s.ActivityName += "浪大取消"
		}, 1, 0},
		{"postponed activity", func(s *AttendanceSource, p []AttendancePerson, a []AttendanceActivity) { a[0].Title += "延期" }, 1, 0},
		{"archived activity", func(s *AttendanceSource, p []AttendancePerson, a []AttendanceActivity) { a[0].Status = "archived" }, 1, 0},
		{"training is distinct", func(s *AttendanceSource, p []AttendancePerson, a []AttendanceActivity) { s.ActivityName += "ED實作" }, 1, 0},
		{"multiple places", func(s *AttendanceSource, p []AttendancePerson, a []AttendanceActivity) {
			s.ActivityName = "潮境與番仔澳"
		}, 1, 0},
		{"training activity", func(s *AttendanceSource, p []AttendancePerson, a []AttendanceActivity) { a[0].Title += "增能" }, 1, 0},
		{"outside range", func(s *AttendanceSource, p []AttendancePerson, a []AttendanceActivity) { s.Date = "2025-07-06" }, 1, 0},
		{"multi day", func(s *AttendanceSource, p []AttendancePerson, a []AttendanceActivity) {
			s.Date = "2025-07-06"
			a[0].EndDate = "2025-07-07"
		}, 1, 11},
		{"broad geography", func(s *AttendanceSource, p []AttendancePerson, a []AttendanceActivity) {
			s.ActivityName = "2025南方四島"
			a[0].Title = "東西嶼坪"
		}, 1, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := source
			p := append([]AttendancePerson(nil), people...)
			a := append([]AttendanceActivity(nil), activities...)
			tc.change(&s, p, a)
			m := MatchAttendance(s, p, a)
			if m.DiverID != tc.wantPerson || m.ActivityID != tc.wantActivity {
				t.Fatalf("got %+v", m)
			}
		})
	}
}
func TestAttendanceImportValidation(t *testing.T) {
	good := AttendanceImport{Batch: "source-v1", SourceURL: "https://drive.google.com/file/d/source/view", Rows: []AttendanceSource{{Key: "3", NameZH: "志工", ActivityName: "潮境", Date: "2026-06-14"}}}
	if e := good.Validate(); e != nil {
		t.Fatal(e)
	}
	bad := good
	bad.Rows = append(append([]AttendanceSource{}, good.Rows...), good.Rows[0])
	if bad.Validate() == nil {
		t.Fatal("duplicate row accepted")
	}
	bad = good
	bad.SourceURL = "javascript:alert(1)"
	if bad.Validate() == nil {
		t.Fatal("unsafe source URL accepted")
	}
	bad = good
	bad.Rows = append([]AttendanceSource{}, good.Rows...)
	bad.Rows[0].Date = "2026-02-30"
	if bad.Validate() == nil {
		t.Fatal("invalid date accepted")
	}
}
