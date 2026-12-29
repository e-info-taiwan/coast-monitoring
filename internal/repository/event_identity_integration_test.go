package repository

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"

	"coast-monitoring/internal/service"
)

func TestEventIdentityPreservesEvidenceAndRejectsChangedTarget(t *testing.T) {
	dsn := os.Getenv("REEF_DATA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("isolated database required")
	}
	ctx := context.Background()
	pool, err := integrationPool(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(sql string, args ...any) { t.Helper(); _, err := tx.Exec(ctx, sql, args...); must(err) }
	scan := func(sql string, dst any, args ...any) { t.Helper(); must(tx.QueryRow(ctx, sql, args...).Scan(dst)) }
	var site, survey, source, target, original, activity int
	var actor, photo string
	scan(`INSERT INTO users(email,name,role) VALUES('identity@example.invalid','Identity reviewer','admin') RETURNING id::text`, &actor)
	scan(`INSERT INTO site(name_zh,site_code,is_approved) VALUES('氣瓶歸屬測試','IDENTITY',true) RETURNING id`, &site)
	scan(`WITH parent AS (INSERT INTO public_content(kind,data) VALUES('activity','{"title":"Identity fixture"}') RETURNING id)
 INSERT INTO reef_check_activity(activity_content_id,name,code_hash,start_date,end_date)
 SELECT id,'Identity fixture','identity-fixture','2026-12-29','2026-12-29' FROM parent RETURNING id`, &activity)
	scan(`INSERT INTO survey(site_id,start_date,end_date) VALUES($1,'2026-12-29','2026-12-29') RETURNING id`, &survey, site)
	scan(`INSERT INTO event(survey_id,event_id,survey_date,event_time,depth_m,submission_generation) VALUES($1,'identity-source','2026-12-29','10:00',5,2) RETURNING id`, &source, survey)
	scan(`INSERT INTO event(survey_id,event_id,survey_date,event_time,depth_m,submission_generation) VALUES($1,'identity-target','2026-12-29','09:00',5,3) RETURNING id`, &target, survey)
	exec(`INSERT INTO reef_event_identity_review(event_id,candidate_event_id) VALUES($1,$2)`, source, target)
	scan(`INSERT INTO reef_handboard_photo(id,site_id,entry_config_id,survey_date,method,content_type,image_bytes,original_filename) VALUES(gen_random_uuid(),$1,$2,'2026-12-29','line','image/png','photo','手板.png') RETURNING id::text`, &photo, site, activity)
	sub := service.ReefCheckSurveySubmission{Event: service.ReefCheckEventInput{SiteID: site, SurveyDate: "2026-12-29", EventTime: "10:00", DepthM: 5}, HandboardPhotos: []service.HandboardPhoto{{ID: photo, Method: "line"}}}
	raw, err := json.Marshal(sub)
	must(err)
	var active, historical int
	scan(`INSERT INTO event_submission(event_id,generation,payload) VALUES($1,2,$2) RETURNING id`, &active, source, raw)
	scan(`INSERT INTO event_submission(event_id,generation,payload) VALUES($1,1,'{}') RETURNING id`, &historical, source)
	scan(`INSERT INTO reef_original_file(original_filename,content_type,source_sha256,file_bytes) VALUES('原始.xlsx','application/vnd.openxmlformats-officedocument.spreadsheetml.sheet','fixture','original') RETURNING id`, &original)
	exec(`INSERT INTO reef_original_file_event(file_id,event_id,method) VALUES($1,$2,'line')`, original, source)
	repo := NewReefDataRepository(tx)
	review, err := repo.MergeReview(ctx, source)
	must(err)
	for _, invalid := range []int{-1, source} {
		if err := repo.ResolveEventIdentity(ctx, source, invalid, review.Version, actor); !errors.Is(err, service.ErrValidation) {
			t.Fatalf("invalid target accepted: %v", err)
		}
	}
	if err := repo.ResolveEventIdentity(ctx, source, target, "stale", actor); !errors.Is(err, service.ErrConflict) {
		t.Fatalf("stale review accepted: %v", err)
	}
	exec(`UPDATE event SET publication_status='archived' WHERE id=$1`, target)
	if err := repo.ResolveEventIdentity(ctx, source, target, review.Version, actor); !errors.Is(err, service.ErrConflict) {
		t.Fatalf("archived target accepted: %v", err)
	}
	exec(`UPDATE event SET publication_status='draft',depth_m=10 WHERE id=$1`, target)
	if err := repo.ResolveEventIdentity(ctx, source, target, review.Version, actor); !errors.Is(err, service.ErrConflict) {
		t.Fatalf("changed depth accepted: %v", err)
	}
	exec(`UPDATE event SET depth_m=5 WHERE id=$1`, target)
	must(repo.ResolveEventIdentity(ctx, source, target, review.Version, actor))
	var count int
	scan(`SELECT count(*) FROM event_submission WHERE supersedes_id=$1 AND event_id=$2 AND generation=3 AND payload=$3::jsonb`, &count, active, target, raw)
	if count != 1 {
		t.Fatal("current submission/photo evidence lost during transfer")
	}
	scan(`SELECT count(*) FROM event_submission WHERE id=$1 AND event_id=$2 AND generation=2 AND payload=$3::jsonb`, &count, active, source, raw)
	if count != 1 {
		t.Fatal("original submission was rewritten")
	}
	scan(`SELECT count(*) FROM event_submission WHERE id=$1 AND event_id=$2 AND generation=1`, &count, historical, source)
	if count != 1 {
		t.Fatal("historical generation became an active target submission")
	}
	scan(`SELECT count(*) FROM reef_original_file_event WHERE file_id=$1 AND event_id=ANY($2::int[])`, &count, original, []int{source, target})
	if count != 2 {
		t.Fatal("original file missing from source archive or resolved cylinder")
	}
	scan(`SELECT count(*) FROM event WHERE id=$1 AND publication_status='archived'`, &count, source)
	if count != 1 {
		t.Fatal("source cylinder was not archived")
	}
	manifest, err := repo.AnnualBackupManifest(ctx, 2026)
	must(err)
	if len(manifest.Files) != 2 {
		t.Fatal("annual backup lost photo or original", len(manifest.Files))
	}
	for _, f := range manifest.Files {
		var events []struct {
			ID int `json:"id"`
		}
		must(json.Unmarshal(f.Events, &events))
		found := false
		for _, event := range events {
			found = found || event.ID == target
		}
		if !found {
			t.Fatalf("backup file %s not linked to resolved cylinder", f.Name)
		}
	}
}
