package repository

import (
	"context"
	"os"
	"testing"
)

func TestActivityEntryUsesCurrentUnsupersededSources(t *testing.T) {
	dsn := os.Getenv("REEF_DATA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("isolated DB required")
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
	var site, cid, aid, survey, event, old int
	must(tx.QueryRow(ctx, `INSERT INTO site(name_zh,site_code) VALUES('Resume revision','TEST-RESUME') RETURNING id`).Scan(&site))
	must(tx.QueryRow(ctx, `INSERT INTO public_content(kind,data) VALUES('activity','{"title":"Resume revision"}') RETURNING id`).Scan(&cid))
	code := "RC-RESUME-REVISION"
	must(tx.QueryRow(ctx, `INSERT INTO reef_check_activity(activity_content_id,name,code_hash,start_date,end_date) VALUES($1,'Resume revision',$2,'2026-12-01','2026-12-31') RETURNING id`, cid, activityHash(code)).Scan(&aid))
	_, err = tx.Exec(ctx, `INSERT INTO reef_check_activity_site(activity_id,site_id) VALUES($1,$2)`, aid, site)
	must(err)
	must(tx.QueryRow(ctx, `INSERT INTO survey(site_id,start_date,end_date) VALUES($1,'2026-12-29','2026-12-29') RETURNING id`, site).Scan(&survey))
	must(tx.QueryRow(ctx, `INSERT INTO event(survey_id,event_id,survey_date,event_time,depth_m,activity_id,submission_generation) VALUES($1,'RC_20261229_TEST-RESUME_0930_5','2026-12-29','09:30',5,$2,2) RETURNING id`, survey, cid).Scan(&event))
	_, err = tx.Exec(ctx, `INSERT INTO event_submission(event_id,generation,payload) VALUES($1,1,'{"transects":[{"method":"belt_invert","recorders":["Old generation"]}]}')`, event)
	must(err)
	must(tx.QueryRow(ctx, `INSERT INTO event_submission(event_id,generation,payload) VALUES($1,2,'{"transects":[{"method":"line","recorders":["Superseded name"]}]}') RETURNING id`, event).Scan(&old))
	_, err = tx.Exec(ctx, `INSERT INTO event_submission(event_id,generation,supersedes_id,payload) VALUES($1,2,$2,'{"transects":[{"method":"belt_fish","recorders":["Current name"]}]}')`, event, old)
	must(err)
	repo := NewReefDataRepository(tx)
	state, err := repo.VerifyActivityEntry(ctx, code)
	must(err)
	if len(state.Events) != 1 {
		t.Fatalf("events: %+v", state.Events)
	}
	got := state.Events[0]
	if len(got.SubmittedMethods) != 1 || got.SubmittedMethods[0] != "belt_fish" || got.Methods["belt_fish"].SubmissionCount != 1 || len(got.Methods["belt_fish"].Recorders) != 1 || got.Methods["belt_fish"].Recorders[0] != "Current name" {
		t.Fatalf("stale sources included: %+v", got)
	}
	_, err = tx.Exec(ctx, `UPDATE reef_check_activity SET end_date='2026-12-28' WHERE id=$1`, aid)
	must(err)
	state, err = repo.VerifyActivityEntry(ctx, code)
	must(err)
	if len(state.Events) != 0 {
		t.Fatal("out-of-date-scope event leaked")
	}
}
