package service

import (
	"encoding/json"
	"fmt"
	"net/url"
	"time"
	"unicode/utf8"
)

type PublicContentInput struct {
	Kind    string      `json:"kind"`
	Status  string      `json:"publication_status"`
	SiteID  *int        `json:"site_id"`
	Data    ContentData `json:"data"`
	Version string      `json:"version"`
	Confirm bool        `json:"confirm"`
}
type ContentData struct {
	Developer               string            `json:"developer,omitempty"`
	FundraisingRegistration *string           `json:"fundraising_registration,omitempty"`
	EventType               string            `json:"event_type,omitempty"`
	EndDate                 string            `json:"end_date,omitempty"`
	LocationIDs             []int             `json:"location_ids,omitempty"`
	SurveyDate              string            `json:"survey_date,omitempty"`
	IntroPopup              *IntroPopup       `json:"intro_popup,omitempty"`
	Category                string            `json:"category,omitempty"`
	EntryEnabled            bool              `json:"entry_enabled,omitempty"`
	ExpiresAt               *time.Time        `json:"expires_at,omitempty"`
	ArticleLimit            *int              `json:"article_limit,omitempty"`
	Title                   string            `json:"title"`
	Summary                 string            `json:"summary,omitempty"`
	ImageURL                string            `json:"image_url,omitempty"`
	ExternalURL             string            `json:"external_url,omitempty"`
	Date                    string            `json:"date,omitempty"`
	SortOrder               int               `json:"sort_order"`
	StartAt                 string            `json:"start_at,omitempty"`
	EndAt                   string            `json:"end_at,omitempty"`
	Location                string            `json:"location,omitempty"`
	ReefLocationID          *int              `json:"reef_location_id,omitempty"`
	RegistrationDeadline    *time.Time        `json:"registration_deadline,omitempty"`
	Recruitment             string            `json:"recruitment_type,omitempty"`
	RegistrationURL         string            `json:"registration_url,omitempty"`
	Status                  string            `json:"status,omitempty"`
	County                  string            `json:"county,omitempty"`
	Authority               string            `json:"authority,omitempty"`
	Area                    *float64          `json:"area_m2,omitempty"`
	Investment              *float64          `json:"investment_ntd,omitempty"`
	SourceURL               string            `json:"source_url,omitempty"`
	Geometry                json.RawMessage   `json:"geometry,omitempty"`
	Timeline                []ContentTimeline `json:"timeline,omitempty"`
	Media                   []ContentMedia    `json:"media,omitempty"`
	ReportURL               string            `json:"report_url,omitempty"`
	Chart                   string            `json:"chart,omitempty"`
	SiteIDs                 []int             `json:"site_ids,omitempty"`
	Depths                  []float64         `json:"depths_m,omitempty"`
	Categories              []string          `json:"category_keys,omitempty"`
	YearFrom                *int              `json:"year_from,omitempty"`
	YearTo                  *int              `json:"year_to,omitempty"`
	Visible                 bool              `json:"is_visible"`
}
type IntroPopup struct {
	Kicker      string   `json:"kicker"`
	Title       string   `json:"title"`
	Body        string   `json:"body"`
	Steps       []string `json:"steps"`
	ButtonLabel string   `json:"button_label"`
}
type ContentTimeline struct {
	Date        string `json:"date"`
	Precision   string `json:"date_precision"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Status      string `json:"status"`
	SourceURL   string `json:"source_url"`
	Published   bool   `json:"is_published"`
	SortOrder   int    `json:"sort_order"`
}
type ContentMedia struct {
	URL       string `json:"url"`
	Alt       string `json:"alt"`
	Published bool   `json:"is_published"`
	Valid     bool   `json:"is_valid"`
	Licensed  bool   `json:"license_confirmed"`
}

func safePublicURL(s string) bool {
	if s == "" {
		return true
	}
	u, e := url.Parse(s)
	return e == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" && u.User == nil
}
func (c *PublicContentInput) Validate() error {
	bad := func(s string) error { return fmt.Errorf("%w: %s", ErrValidation, s) }
	if c.Status == "" {
		c.Status = "draft"
	}
	if c.Status != "draft" && c.Status != "published" && c.Status != "archived" {
		return bad("無效發布狀態")
	}
	if c.Status == "archived" && !c.Confirm {
		return bad("封存需二次確認")
	}
	if c.Data.Title == "" {
		return bad("請填標題")
	}
	for _, s := range []string{c.Data.ImageURL, c.Data.ExternalURL, c.Data.RegistrationURL, c.Data.SourceURL, c.Data.ReportURL} {
		if !safePublicURL(s) {
			return bad("網址需為 HTTP 或 HTTPS")
		}
	}
	switch c.Kind {
	case "settings":
		if c.Data.FundraisingRegistration != nil && utf8.RuneCountInString(*c.Data.FundraisingRegistration) > 300 {
			return bad("公益勸募字號最多 300 字")
		}
		if c.SiteID != nil {
			return bad("首頁設定為全站設定，不可指定樣點")
		}
		if c.Data.ArticleLimit == nil || *c.Data.ArticleLimit < 1 || *c.Data.ArticleLimit > 50 {
			return bad("首頁文章數量需介於 1–50")
		}
	case "article":
		if utf8.RuneCountInString(c.Data.Summary) > 64 {
			return bad("摘要最多 64 字（含空白與標點），請縮短後再儲存")
		}
		if _, err := time.Parse("2006-01-02", c.Data.SurveyDate); c.Data.SurveyDate != "" && err != nil {
			return bad("調查日期格式錯誤，請使用 YYYY-MM-DD")
		}
		// Old news clients may omit category; new reports must be explicit.
		if c.Data.Category == "" {
			c.Data.Category = "news"
		}
		if c.Data.Category != "news" && c.Data.Category != "observation_report" {
			return bad("無效文章分類")
		}
		if c.Data.ExternalURL == "" {
			return bad("文章需有外部網址")
		}
		if _, err := time.Parse("2006-01-02", c.Data.Date); c.Data.Date != "" && err != nil {
			return bad("文章發布日期格式錯誤")
		}
	case "activity":
		legacy := c.Data.Recruitment == "public" || c.Data.Recruitment == "internal"
		if legacy {
			c.Data.Recruitment = "reef_check"
		}
		switch c.Data.Recruitment {
		case "reef_check":
			if !legacy && (c.Data.ReefLocationID == nil || *c.Data.ReefLocationID <= 0) {
				return bad("請選擇活動地點")
			}
		case "ocean_lecture", "ecodiver":
			if c.Data.EntryEnabled || len(c.Data.SiteIDs) > 0 || c.Data.ReefLocationID != nil {
				return bad("此活動類型不開放調查填報與樣點設定")
			}
			c.Data.ExpiresAt = nil
		default:
			return bad("需指定活動類型")
		}
		if c.Data.EntryEnabled && len(c.Data.SiteIDs) == 0 {
			return bad("啟用填報需選擇樣點")
		}
		seen := map[int]bool{}
		for _, id := range c.Data.SiteIDs {
			if id <= 0 || seen[id] {
				return bad("活動樣點無效或重複")
			}
			seen[id] = true
		}
		a, e := time.Parse(time.RFC3339, c.Data.StartAt)
		b, e2 := time.Parse(time.RFC3339, c.Data.EndAt)
		if e != nil || e2 != nil || b.Before(a) {
			return bad("活動起訖時間無效")
		}

		if c.Data.EntryEnabled && c.Data.ExpiresAt == nil {
			local := b.In(time.FixedZone("Asia/Taipei", 8*3600))
			expiry := time.Date(local.Year(), local.Month(), local.Day(), 22, 0, 0, 0, local.Location())
			c.Data.ExpiresAt = &expiry
		}
		c.Data.Status = ""
		c.Data.SortOrder = 0

	case "development":
		if err := validateGeometry(c.Data.Geometry); err != nil {
			return err
		}
		for _, v := range []*float64{c.Data.Area, c.Data.Investment} {
			if v != nil && (!finite(*v) || *v < 0) {
				return bad("面積／金額需為非負數")
			}
		}
		for _, t := range c.Data.Timeline {
			if !safePublicURL(t.SourceURL) || t.Title == "" {
				return bad("時間軸標題或來源無效")
			}
			layout := map[string]string{"day": "2006-01-02", "month": "2006-01", "year": "2006"}[t.Precision]
			if t.Precision != "unknown" {
				if layout == "" {
					return bad("時間軸日期精度無效")
				}
				if _, err := time.Parse(layout, t.Date); err != nil {
					return bad("時間軸日期無效")
				}
			}
			if t.Published && t.SourceURL == "" {
				return bad("已發布時間軸需有查證來源")
			}
		}
		for _, m := range c.Data.Media {
			if !safePublicURL(m.URL) || m.URL == "" || m.Alt == "" {
				return bad("圖片需有有效網址與替代文字")
			}
			if m.Published && (!m.Valid || !m.Licensed) {
				return bad("圖片需確認有效性與授權才可發布")
			}
		}
	case "annotation":
		if (c.SiteID == nil && len(c.Data.SiteIDs) == 0 && len(c.Data.LocationIDs) == 0) || c.Data.SourceURL == "" {
			return bad("樣點事件需有樣點與來源")
		}
		if _, err := time.Parse("2006-01-02", c.Data.Date); err != nil {
			return bad("事件日期無效")
		}
		if c.Data.EndDate == "" {
			c.Data.EndDate = c.Data.Date
		}
		end, err := time.Parse("2006-01-02", c.Data.EndDate)
		start, _ := time.Parse("2006-01-02", c.Data.Date)
		if err != nil || end.Before(start) {
			return bad("事件結束日期不得早於起始日期")
		}
		if c.Data.EventType == "" {
			c.Data.EventType = "unconfirmed_bleaching"
		}
		switch c.Data.EventType {
		case "typhoon", "heat_bleaching", "cold", "unconfirmed_bleaching":
		default:
			return bad("無效環境事件類型")
		}
		for _, ids := range [][]int{c.Data.SiteIDs, c.Data.LocationIDs} {
			seen := map[int]bool{}
			for _, id := range ids {
				if id <= 0 || seen[id] {
					return bad("影響範圍無效或重複")
				}
				seen[id] = true
			}
		}
	case "profile":
		if c.SiteID == nil {
			return bad("需選擇樣點")
		}
	case "chart":
		if c.Data.Chart != "substrate" && c.Data.Chart != "taxa" && c.Data.Chart != "live_coral" && c.Data.Chart != "impact" && c.Data.Chart != "bleaching" {
			return bad("無效圖表類型")
		}
		if c.SiteID == nil && len(c.Data.SiteIDs) == 0 {
			return bad("需指定樣點或共用樣點群組")
		}
		if c.Data.YearFrom != nil && (*c.Data.YearFrom < 1900 || *c.Data.YearFrom > 2100) {
			return bad("年份無效")
		}
		if c.Data.YearTo != nil && (*c.Data.YearTo < 1900 || *c.Data.YearTo > 2100) {
			return bad("年份無效")
		}
		if c.Data.YearFrom != nil && c.Data.YearTo != nil && *c.Data.YearFrom > *c.Data.YearTo {
			return bad("年份順序無效")
		}
		for _, d := range c.Data.Depths {
			if !finite(d) || d <= 0 || d > 100 {
				return bad("深度無效")
			}
		}
	default:
		return bad("無效內容類型")
	}
	return nil
}
func validateGeometry(raw json.RawMessage) error {
	bad := func() error {
		return fmt.Errorf("%w: 幾何需為有效 Point／Polygon／MultiPolygon", ErrValidation)
	}
	var g struct {
		Type        string          `json:"type"`
		Coordinates json.RawMessage `json:"coordinates"`
	}
	if json.Unmarshal(raw, &g) != nil {
		return bad()
	}
	point := func(p []float64) bool {
		return len(p) == 2 && finite(p[0]) && finite(p[1]) && p[0] >= -180 && p[0] <= 180 && p[1] >= -90 && p[1] <= 90
	}
	polygon := func(p [][][]float64) bool {
		if len(p) == 0 {
			return false
		}
		for _, ring := range p {
			if len(ring) < 4 {
				return false
			}
			for _, v := range ring {
				if !point(v) {
					return false
				}
			}
			a, b := ring[0], ring[len(ring)-1]
			if a[0] != b[0] || a[1] != b[1] {
				return false
			}
		}
		return true
	}
	switch g.Type {
	case "Point":
		var p []float64
		if json.Unmarshal(g.Coordinates, &p) != nil || !point(p) {
			return bad()
		}
	case "Polygon":
		var p [][][]float64
		if json.Unmarshal(g.Coordinates, &p) != nil || !polygon(p) {
			return bad()
		}
	case "MultiPolygon":
		var p [][][][]float64
		if json.Unmarshal(g.Coordinates, &p) != nil || len(p) == 0 {
			return bad()
		}
		for _, v := range p {
			if !polygon(v) {
				return bad()
			}
		}
	default:
		return bad()
	}
	return nil
}
