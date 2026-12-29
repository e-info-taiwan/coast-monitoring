package repository

import (
	"coast-monitoring/internal/service"
	"context"
	"fmt"
	"github.com/google/uuid"
	"path/filepath"
	"strings"
	"time"
)

func (r ReefDataRepository) UploadHandboardPhoto(ctx context.Context, in service.HandboardPhotoUpload) (service.HandboardPhoto, error) {
	out := service.HandboardPhoto{Method: in.Method}
	a, err := r.VerifyActivity(ctx, in.ActivityCode)
	if err != nil {
		return out, err
	}
	if !a.Allows(in.SiteID, in.SurveyDate, time.Now()) {
		return out, fmt.Errorf("%w: 照片樣點或日期不在活動範圍", service.ErrValidation)
	}
	if in.Method != "line" && in.Method != "belt_fish" && in.Method != "belt_invert" {
		return out, service.ErrValidation
	}
	kind, err := service.ValidateHandboardImage(in.Bytes)
	if err != nil {
		return out, err
	}
	out.ID = uuid.NewString()
	_, err = r.db.Exec(ctx, `INSERT INTO reef_handboard_photo(id,entry_config_id,site_id,survey_date,method,content_type,image_bytes,original_filename) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, out.ID, a.ID, in.SiteID, in.SurveyDate, in.Method, kind, in.Bytes, filepath.Base(strings.ReplaceAll(in.OriginalFilename, "\\", "/")))
	return out, err
}
func (r ReefDataRepository) HandboardPhoto(ctx context.Context, id string) ([]byte, string, error) {
	if _, err := uuid.Parse(id); err != nil {
		return nil, "", service.ErrValidation
	}
	var data []byte
	var kind string
	err := r.db.QueryRow(ctx, `SELECT image_bytes,content_type FROM reef_handboard_photo WHERE id=$1`, id).Scan(&data, &kind)
	return data, kind, translateError(err)
}
func validatePhotoScope(ctx context.Context, db DBTX, sub service.ReefCheckSurveySubmission, activity *service.ReefCheckActivity) error {
	for _, photo := range sub.HandboardPhotos {
		if activity == nil {
			return fmt.Errorf("%w: 手板照片需要有效活動", service.ErrValidation)
		}
		var valid bool
		if err := db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM reef_handboard_photo WHERE id=$1 AND entry_config_id=$2 AND site_id=$3 AND survey_date=$4 AND method=$5)`, photo.ID, activity.ID, sub.Event.SiteID, sub.Event.SurveyDate, photo.Method).Scan(&valid); err != nil {
			return err
		}
		if !valid {
			return fmt.Errorf("%w: 手板照片不屬於此活動、樣點、日期或調查類別", service.ErrValidation)
		}
	}
	return nil
}
