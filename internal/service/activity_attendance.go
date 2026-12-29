package service

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

type AttendanceSource struct {
	Key          string `json:"key"`
	NameZH       string `json:"name_zh"`
	Certificate  string `json:"certificate"`
	ActivityName string `json:"activity_name"`
	Date         string `json:"date"`
	Operation    string `json:"operation"`
}
type AttendanceImport struct {
	Batch     string             `json:"batch"`
	SourceURL string             `json:"source_url"`
	Rows      []AttendanceSource `json:"rows"`
}
type AttendanceActivity struct {
	ID        int    `json:"id"`
	Title     string `json:"title"`
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
	Status    string `json:"status"`
	Category  string `json:"category"`
	Version   string `json:"version"`
}
type AttendancePerson struct {
	ID          int    `json:"id"`
	NameZH      string `json:"name_zh"`
	NameEN      string `json:"name_en"`
	Certificate string `json:"certificate"`
	Active      bool   `json:"is_active"`
}
type AttendanceMatch struct {
	DiverID            int    `json:"diver_id"`
	ActivityID         int    `json:"activity_id"`
	DiverCandidates    []int  `json:"diver_candidates"`
	ActivityCandidates []int  `json:"activity_candidates"`
	Reason             string `json:"reason"`
}
type AttendanceDecision struct {
	ActivityID int    `json:"activity_id"`
	DiverID    int    `json:"diver_id"`
	Date       string `json:"date"`
	Version    string `json:"version"`
	Reason     string `json:"reason"`
	Decision   string `json:"decision"`
}

func (in AttendanceImport) Validate() error {
	if strings.TrimSpace(in.Batch) == "" || len(in.Batch) > 200 || len(in.Rows) == 0 || len(in.Rows) > 1000 {
		return fmt.Errorf("%w: 請提供批次名稱及 1–1000 筆來源", ErrValidation)
	}
	u, e := url.Parse(in.SourceURL)
	if e != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || len(in.SourceURL) > 2000 {
		return fmt.Errorf("%w: 來源需為 HTTPS 文件網址", ErrValidation)
	}
	keys := map[string]bool{}
	for _, s := range in.Rows {
		if strings.TrimSpace(s.Key) == "" || len(s.Key) > 200 || keys[s.Key] || strings.TrimSpace(s.NameZH) == "" || strings.TrimSpace(s.ActivityName) == "" || len(s.NameZH) > 200 || len(s.ActivityName) > 500 || len(s.Certificate) > 100 || len(s.Operation) > 200 {
			return fmt.Errorf("%w: 來源列號需唯一，姓名、場次與欄位長度需有效", ErrValidation)
		}
		if _, e := time.Parse("2006-01-02", s.Date); e != nil {
			return fmt.Errorf("%w: 出席日期需為 YYYY-MM-DD", ErrValidation)
		}
		keys[s.Key] = true
	}
	return nil
}
func attendanceNorm(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return unicode.ToLower(r)
	}, norm.NFKC.String(s))
}

var attendanceCertificate = regexp.MustCompile(`(?i)^(Taiwan|Malaysia)-[0-9]+$`)

func attendanceUncertain(s string) bool {
	for _, v := range []string{"取消", "延期", "待定", "測試"} {
		if strings.Contains(s, v) {
			return true
		}
	}
	return false
}
func attendanceTraining(s string) bool {
	s = attendanceNorm(s)
	for _, v := range []string{"ed實", "培訓", "增能", "術科", "學科", "講座"} {
		if strings.Contains(s, v) {
			return true
		}
	}
	return false
}
func attendancePlace(s string) string {
	s = attendanceNorm(s)
	// Only explicit locations with established spelling variants. Broad areas
	// (南方四島 / 澎湖馬公) are intentionally not aliases for a specific activity.
	place := ""
	for _, g := range [][]string{{"龍洞1.5", "龍洞1.5", "龍1.5"}, {"龍洞4", "龍洞4", "龍4", "龍四"}, {"後壁湖", "後壁湖"}, {"合界", "合界"}, {"和平島", "和平島"}, {"小琉球", "小琉球"}, {"東西嶼坪", "東西嶼坪"}, {"潮境", "潮境"}, {"澎南", "澎南"}, {"番仔澳", "番仔澳"}, {"綠島", "綠島"}, {"花東", "花東"}, {"蘭嶼", "蘭嶼"}, {"野柳", "野柳"}, {"鼻頭", "鼻頭"}} {
		for _, alias := range g[1:] {
			if strings.Contains(s, alias) {
				if place != "" && place != g[0] {
					return ""
				}
				place = g[0]
				break
			}
		}
	}
	return place
}
func AttendanceDateWithin(date string, a AttendanceActivity) bool {
	d, e := time.Parse("2006-01-02", date)
	if e != nil {
		return false
	}
	start, e := time.Parse("2006-01-02", a.StartDate)
	if e != nil {
		return false
	}
	end := start
	if a.EndDate != "" {
		end, e = time.Parse("2006-01-02", a.EndDate)
		if e != nil {
			return false
		}
	}
	return !d.Before(start) && !d.After(end) && !end.Before(start)
}

// MatchAttendance never chooses a person by name alone and never merges people.
func MatchAttendance(s AttendanceSource, people []AttendancePerson, activities []AttendanceActivity) AttendanceMatch {
	m := AttendanceMatch{DiverCandidates: []int{}, ActivityCandidates: []int{}}
	reasons := []string{}
	certs := []AttendancePerson{}
	for _, p := range people {
		if attendanceNorm(p.NameZH) == attendanceNorm(s.NameZH) {
			m.DiverCandidates = append(m.DiverCandidates, p.ID)
		}
		if attendanceCertificate.MatchString(strings.TrimSpace(s.Certificate)) && attendanceNorm(p.Certificate) == attendanceNorm(s.Certificate) {
			certs = append(certs, p)
		}
	}
	if len(certs) == 1 && certs[0].Active && attendanceNorm(certs[0].NameZH) == attendanceNorm(s.NameZH) {
		m.DiverID = certs[0].ID
	} else {
		reasons = append(reasons, "人員需完整證號與中文姓名一致且啟用；同名僅列候選")
	}
	for _, a := range activities {
		if !AttendanceDateWithin(s.Date, a) {
			continue
		}
		m.ActivityCandidates = append(m.ActivityCandidates, a.ID)
	}
	matched := []int{}
	if !attendanceUncertain(s.ActivityName) {
		for _, a := range activities {
			if !AttendanceDateWithin(s.Date, a) || a.Status != "published" || attendanceUncertain(a.Title) {
				continue
			}
			// Long-running calendars, training and vague places need explicit review.
			start, _ := time.Parse("2006-01-02", a.StartDate)
			end, _ := time.Parse("2006-01-02", a.EndDate)
			if !end.IsZero() && end.Sub(start) > 14*24*time.Hour {
				continue
			}
			exact := attendanceNorm(s.ActivityName) == attendanceNorm(a.Title)
			place := attendancePlace(s.ActivityName)
			samePlace := place != "" && place == attendancePlace(a.Title)
			wrongSeason := (strings.Contains(s.ActivityName, "春") && strings.Contains(a.Title, "秋")) || (strings.Contains(s.ActivityName, "秋") && strings.Contains(a.Title, "春"))
			if exact || (samePlace && !wrongSeason && !attendanceTraining(s.ActivityName) && !attendanceTraining(a.Title) && (a.Category == "reef_check" || a.Category == "internal" || a.Category == "public" || a.Category == "")) {
				matched = append(matched, a.ID)
			}
		}
	}
	if len(matched) == 1 {
		m.ActivityID = matched[0]
	} else {
		reasons = append(reasons, "場次需日期範圍與明確地點唯一對應；取消、延期及多候選保留待確認")
	}
	if len(reasons) == 0 {
		m.Reason = "完整證號與中文姓名一致；日期在活動範圍內且場次唯一對應"
	} else {
		m.Reason = strings.Join(reasons, "；")
	}
	return m
}
