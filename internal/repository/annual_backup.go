package repository

import (
	"archive/zip"
	"coast-monitoring/internal/service"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func (r ReefDataRepository) AnnualBackupManifest(ctx context.Context, year int) (service.AnnualBackupManifest, error) {
	out := service.AnnualBackupManifest{Year: year, Files: []service.BackupFile{}, MissingOriginals: []json.RawMessage{}}
	if year < 1900 || year > 2100 {
		return out, service.ErrValidation
	}
	if err := r.db.QueryRow(ctx, `SELECT count(*) FROM event WHERE extract(year FROM survey_date)=$1`, year).Scan(&out.EventCount); err != nil {
		return out, err
	}
	files, err := jsonRows[service.BackupFile](ctx, r.db, `WITH selected AS (SELECT * FROM event WHERE extract(year FROM survey_date)=$1),
 photos AS (SELECT DISTINCT e.id,e.event_id,p->>'id' photo_id,p->>'method' method FROM selected e
 JOIN event_submission s ON s.event_id=e.id CROSS JOIN LATERAL jsonb_array_elements(COALESCE(s.payload->'handboard_photos','[]')) p
 UNION SELECT e.id,e.event_id,p->>'id',p->>'method' FROM selected e CROSS JOIN LATERAL jsonb_array_elements(COALESCE(e.submission_snapshot->'handboard_photos','[]')) p)
 SELECT jsonb_build_object('key','photo:'||p.id,'original_filename',p.original_filename,'content_type',p.content_type,'bytes',octet_length(p.image_bytes),
 'events',(SELECT jsonb_agg(jsonb_build_object('id',x.id,'event_id',x.event_id,'method',x.method) ORDER BY x.id) FROM photos x WHERE x.photo_id=p.id::text))
 FROM reef_handboard_photo p WHERE EXISTS(SELECT 1 FROM photos x WHERE x.photo_id=p.id::text)
 UNION ALL SELECT jsonb_build_object('key','original:'||f.id,'original_filename',f.original_filename,'content_type',f.content_type,'bytes',octet_length(f.file_bytes),
 'events',(SELECT jsonb_agg(jsonb_build_object('id',e.id,'event_id',e.event_id,'method',m.method) ORDER BY e.id) FROM reef_original_file_event m JOIN selected e ON e.id=m.event_id WHERE m.file_id=f.id))
 FROM reef_original_file f WHERE EXISTS(SELECT 1 FROM reef_original_file_event m JOIN selected e ON e.id=m.event_id WHERE m.file_id=f.id)`, year)
	if err != nil {
		return out, err
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Key < files[j].Key })
	out.Files = files
	// A historical file which was never retained cannot be fabricated. List the
	// gap explicitly in the downloadable manifest for the data team's follow-up.
	out.MissingOriginals, err = jsonRows[json.RawMessage](ctx, r.db, `SELECT jsonb_build_object('id',e.id,'event_id',e.event_id,'method',t.method,'reason','尚未保存原始 Excel')
 FROM event e JOIN transect t ON t.event_id=e.event_id WHERE extract(year FROM e.survey_date)=$1
 AND NOT EXISTS(SELECT 1 FROM reef_original_file_event f WHERE f.event_id=e.id AND f.method=t.method::text)
 ORDER BY e.id,t.method`, year)
	if err != nil {
		return out, err
	}
	for _, f := range files {
		out.TotalBytes += f.Bytes
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return out, err
	}
	out.Version = fmt.Sprintf("%x", sha256.Sum256(raw))
	return out, nil
}
func (r ReefDataRepository) WriteAnnualBackup(ctx context.Context, w io.Writer, year, offset, limit int, version string) error {
	if offset < 0 || limit < 1 || limit > 25 {
		return service.ErrValidation
	}
	manifest, err := r.AnnualBackupManifest(ctx, year)
	if err != nil {
		return err
	}
	if manifest.Version != version {
		return service.ErrConflict
	}
	if offset > len(manifest.Files) {
		return service.ErrValidation
	}
	end := offset + limit
	if end > len(manifest.Files) {
		end = len(manifest.Files)
	}
	z := zip.NewWriter(w)
	write := func(name string, body []byte) error {
		f, e := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: time.Now().UTC()})
		if e != nil {
			return e
		}
		_, e = f.Write(body)
		return e
	}
	raw, _ := json.MarshalIndent(manifest, "", "  ")
	if err = write("manifest.json", raw); err != nil {
		return err
	}
	for _, f := range manifest.Files[offset:end] {
		if err = ctx.Err(); err != nil {
			return err
		}
		kind, id, _ := strings.Cut(f.Key, ":")
		var bytes []byte
		if kind == "photo" {
			err = r.db.QueryRow(ctx, `SELECT image_bytes FROM reef_handboard_photo WHERE id=$1::uuid`, id).Scan(&bytes)
		} else {
			err = r.db.QueryRow(ctx, `SELECT file_bytes FROM reef_original_file WHERE id=$1::bigint`, id).Scan(&bytes)
		}
		if err != nil {
			return err
		}
		if int64(len(bytes)) != f.Bytes {
			return service.ErrConflict
		}
		name := filepath.Base(strings.ReplaceAll(f.Name, "\\", "/"))
		if name == "" || name == "." {
			name = "original"
			if f.ContentType == "image/jpeg" {
				name += ".jpg"
			}
			if f.ContentType == "image/png" {
				name += ".png"
			}
		}
		if err = write(kind+"/"+id+"/"+name, bytes); err != nil {
			return err
		}
	}
	return z.Close()
}
