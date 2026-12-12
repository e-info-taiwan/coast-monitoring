package repository

import (
	"coast-monitoring/internal/service"
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestLegacyDraftSubmissionMigrationPreservesSources(t *testing.T) {
	dsn := os.Getenv("REEF_DATA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set isolated test DB")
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
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	scan := func(q string, out any, args ...any) { t.Helper(); must(tx.QueryRow(ctx, q, args...).Scan(out)) }
	var site, survey, draft, published, fish, line, taxon, diver int
	scan(`INSERT INTO site(name_zh,name_en) VALUES('Migration fixture','MigrationFixture') RETURNING id`, &site)
	scan(`INSERT INTO survey(site_id,start_date,end_date) VALUES($1,'2026-12-19','2026-12-19') RETURNING id`, &survey, site)
	scan(`INSERT INTO event(survey_id,event_id,survey_date,event_time,depth_m,submission_snapshot,missing_reason) VALUES($1,'migration-draft','2026-12-19','09:00',5,'{"activity_code":"DO-NOT-COPY-SECRET","missing_reason":"stale snapshot"}','實際未記錄原因') RETURNING id`, &draft, survey)
	scan(`INSERT INTO event(survey_id,event_id,survey_date,event_time,depth_m,publication_status) VALUES($1,'migration-published','2026-12-19','10:00',5,'published') RETURNING id`, &published, survey)
	scan(`INSERT INTO transect(event_id,method,fish_size_mode,start_time,comments) VALUES('migration-draft','belt_fish','split','09:00','目前明細的備註') RETURNING id`, &fish)
	scan(`INSERT INTO transect(event_id,method,start_time) VALUES('migration-draft','line','09:00') RETURNING id`, &line)
	scan(`INSERT INTO diver(name_zh) VALUES('原記錄者') RETURNING id`, &diver)
	_, err = tx.Exec(ctx, `INSERT INTO transect_participant(transect_id,diver_id,role) VALUES($1,$2,'member')`, fish, diver)
	must(err)
	scan(`SELECT id FROM taxon WHERE taxon_group='fish' AND NOT is_aggregate ORDER BY id LIMIT 1`, &taxon)
	_, err = tx.Exec(ctx, `INSERT INTO belt_observation(transect_id,taxon_id,segment,count,record_status) VALUES($1,$2,1,0,'recorded'),($1,$2,2,NULL,'not_recorded')`, fish, taxon)
	must(err)
	_, err = tx.Exec(ctx, `INSERT INTO substrate_point(transect_id,segment,position_m,substrate_code,raw_input_code) VALUES($1,1,0,'OT','0')`, line)
	must(err)
	raw, err := os.ReadFile("../../migrations/000025_submission_revisions.sql")
	must(err)
	sql := string(raw)
	start := strings.Index(sql, "INSERT INTO event_submission(event_id,generation,source_kind,migration_key")
	end := strings.Index(sql[start:], "-- Preserve active") + start
	if start < 0 || end < start {
		t.Fatal("migration backfill missing")
	}
	for i := 0; i < 2; i++ {
		_, err = tx.Exec(ctx, sql[start:end])
		must(err)
	}
	var count int
	scan(`SELECT count(*) FROM event_submission WHERE event_id=$1`, &count, draft)
	if count != 1 {
		t.Fatalf("migration duplicated draft: %d", count)
	}
	scan(`SELECT count(*) FROM event_submission WHERE event_id=$1`, &count, published)
	if count != 0 {
		t.Fatal("published event converted into an editable draft without request")
	}
	var sourceKind string
	var author *string
	var payload, snapshot []byte
	must(tx.QueryRow(ctx, `SELECT source_kind,submitted_by::text,payload,source_snapshot FROM event_submission WHERE event_id=$1`, draft).Scan(&sourceKind, &author, &payload, &snapshot))
	if sourceKind != "migrated_draft" || author != nil {
		t.Fatal("migration fabricated author")
	}
	if strings.Contains(string(snapshot), "DO-NOT-COPY-SECRET") {
		t.Fatal("activity secret copied")
	}
	var sub service.ReefCheckSurveySubmission
	must(json.Unmarshal(payload, &sub))
	if sub.MissingReason != "實際未記錄原因" || len(sub.BeltObservations) != 2 || sub.BeltObservations[0].Count == nil || *sub.BeltObservations[0].Count != 0 || sub.BeltObservations[1].Count != nil || sub.BeltObservations[1].RecordStatus != "not_recorded" {
		t.Fatalf("raw zero/NA or owning fields lost: %s", payload)
	}
	if len(sub.SubstratePoints) != 1 || sub.SubstratePoints[0].RawInputCode == nil || *sub.SubstratePoints[0].RawInputCode != "0" {
		t.Fatal("original handboard token changed")
	}
	scan(`SELECT count(*) FROM transect WHERE event_id='migration-draft'`, &count)
	if count != 2 {
		t.Fatal("source records deleted")
	}
	if !strings.Contains(string(snapshot), "目前明細的備註") || !strings.Contains(string(snapshot), "participants") {
		t.Fatal("source evidence not preserved")
	}
}
