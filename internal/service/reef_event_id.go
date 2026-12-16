package service

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var siteCodePattern = regexp.MustCompile(`^[A-Za-z0-9]+(?:-[A-Za-z0-9]+)*$`)

// ValidateSiteCode accepts an optional, explicitly assigned master-data code.
// Never derive one from a site's display name.
func ValidateSiteCode(code string) error {
	if code != "" && !siteCodePattern.MatchString(code) {
		return fmt.Errorf("%w: siteCode 僅能使用英文字母、數字及連字號", ErrValidation)
	}
	return nil
}

func NormalizeReefEventTime(value string) (string, error) {
	value = strings.ReplaceAll(strings.TrimSpace(value), "-", ":")
	if value == "" || value == "na" {
		return "na", nil
	}
	t, err := time.Parse("15:04", value)
	if err != nil || len(value) != 5 {
		return "", fmt.Errorf("%w: 開始時間須為 HH:MM，未記錄可留白", ErrValidation)
	}
	return t.Format("15:04"), nil
}

// ReefEventID is the canonical ID for newly created events. Existing IDs remain stable.
func ReefEventID(siteCode, date, eventTime string, depth float64) (string, error) {
	siteCode = strings.TrimSpace(siteCode)
	if siteCode == "" {
		return "", fmt.Errorf("%w: 樣點尚未設定 siteCode，請管理員補齊正式樣點代碼", ErrValidation)
	}
	if err := ValidateSiteCode(siteCode); err != nil {
		return "", err
	}
	day, err := time.Parse("2006-01-02", date)
	if err != nil {
		return "", fmt.Errorf("%w: 調查日期格式錯誤", ErrValidation)
	}
	tm, err := NormalizeReefEventTime(eventTime)
	if err != nil {
		return "", err
	}
	if !finite(depth) || depth <= 0 || depth > 100 {
		return "", fmt.Errorf("%w: 水深必須介於 0–100 公尺", ErrValidation)
	}
	return "RC_" + day.Format("20060102") + "_" + siteCode + "_" + strings.ReplaceAll(tm, ":", "") + "_" + strconv.FormatFloat(depth, 'f', -1, 64), nil
}
