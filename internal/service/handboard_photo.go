package service

import (
	"bytes"
	"fmt"
	"github.com/google/uuid"
	"image"
	_ "image/jpeg"
	_ "image/png"
)

const MaxHandboardPhotoBytes = 5 << 20

type HandboardPhoto struct {
	ID     string `json:"id"`
	Method string `json:"method"`
}
type HandboardPhotoUpload struct {
	OriginalFilename string
	ActivityCode     string
	SiteID           int
	SurveyDate       string
	Method           string
	Bytes            []byte
}

func ValidateHandboardImage(data []byte) (string, error) {
	if len(data) == 0 || len(data) > MaxHandboardPhotoBytes {
		return "", fmt.Errorf("%w: 每張手板照片上限 5 MB", ErrValidation)
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "jpeg" && format != "png") {
		return "", fmt.Errorf("%w: 請上傳 JPEG 或 PNG 圖片", ErrValidation)
	}
	if config.Width <= 0 || config.Height <= 0 || int64(config.Width)*int64(config.Height) > 20000000 {
		return "", fmt.Errorf("%w: 照片上限 2,000 萬像素", ErrValidation)
	}
	if _, _, err = image.Decode(bytes.NewReader(data)); err != nil {
		return "", fmt.Errorf("%w: 圖片內容不完整", ErrValidation)
	}
	return "image/" + format, nil
}
func ValidateHandboardPhotos(photos []HandboardPhoto, transects []ReefCheckTransectInput) error {
	if len(photos) > 64 {
		return fmt.Errorf("%w: 合併後最多 64 張手板照片", ErrValidation)
	}
	seen := map[string]bool{}
	methods := map[string]bool{}
	for _, t := range transects {
		methods[t.Method] = true
	}
	for _, p := range photos {
		if _, err := uuid.Parse(p.ID); err != nil || seen[p.ID] || !methods[p.Method] {
			return fmt.Errorf("%w: 手板照片識別或調查類別無效", ErrValidation)
		}
		seen[p.ID] = true
	}
	return nil
}
