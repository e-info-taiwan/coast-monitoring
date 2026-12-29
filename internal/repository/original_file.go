package repository

import (
	"archive/zip"
	"bytes"
	"coast-monitoring/internal/service"
	"context"
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"strings"
)

func (r ReefDataRepository) SaveOriginalExcel(ctx context.Context, name string, data []byte, events []int, actor string) (int64, error) {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	extension := strings.ToLower(filepath.Ext(name))
	kind := ""
	if len(data) == 0 || len(data) > 50<<20 || len(events) == 0 {
		return 0, service.ErrValidation
	}
	switch extension {
	case ".xlsx":
		z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return 0, service.ErrValidation
		}
		valid := false
		for _, f := range z.File {
			valid = valid || f.Name == "xl/workbook.xml"
		}
		if !valid {
			return 0, service.ErrValidation
		}
		kind = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	case ".xls":
		if !bytes.HasPrefix(data, []byte{0xd0, 0xcf, 0x11, 0xe0, 0xa1, 0xb1, 0x1a, 0xe1}) {
			return 0, service.ErrValidation
		}
		kind = "application/vnd.ms-excel"
	default:
		return 0, service.ErrValidation
	}
	var id int64
	err := reefTransaction(ctx, r.db, func(db DBTX) error {
		hash := fmt.Sprintf("%x", sha256.Sum256(data))
		if err := db.QueryRow(ctx, `INSERT INTO reef_original_file(original_filename,content_type,source_sha256,file_bytes,uploaded_by) VALUES($1,$2,$3,$4,NULLIF($5,'')::uuid)
 ON CONFLICT(source_sha256,original_filename) DO UPDATE SET source_sha256=EXCLUDED.source_sha256 RETURNING id`, name, kind, hash, data, actor).Scan(&id); err != nil {
			return err
		}
		for _, event := range events {
			tag, err := db.Exec(ctx, `INSERT INTO reef_original_file_event(file_id,event_id,method) SELECT $1,e.id,t.method::text FROM event e JOIN transect t ON t.event_id=e.event_id WHERE e.id=$2 ON CONFLICT DO NOTHING`, id, event)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				var exists bool
				if err = db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM reef_original_file_event WHERE file_id=$1 AND event_id=$2)`, id, event).Scan(&exists); err != nil {
					return err
				}
				if !exists {
					return service.ErrInvalidReference
				}
			}
		}
		return nil
	})
	return id, err
}
