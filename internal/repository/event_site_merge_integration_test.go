package repository

import (
	"context"
	"encoding/json"
	"os"
	"testing"
)

func TestMergeReviewInheritsEventSiteNamesPostgres(t *testing.T) {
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
	for _, names := range []string{``, `,"site_name_zh":"","site_name_en__lookup":""`, `,"site_name_zh":null,"site_name_en__lookup":null`, `,"site_name_zh":"過期名稱","site_name_en__lookup":"OldSite"`} {
		t.Run(names, func(t *testing.T) {
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(ctx)
			var site, survey, event int
			must := func(e error) {
				t.Helper()
				if e != nil {
					t.Fatal(e)
				}
			}
			must(tx.QueryRow(ctx, `INSERT INTO site(name_zh,name_en) VALUES('正式樣點','CanonicalSite') RETURNING id`).Scan(&site))
			must(tx.QueryRow(ctx, `INSERT INTO survey(site_id,start_date,end_date) VALUES($1,'2026-12-12','2026-12-12') RETURNING id`, site).Scan(&survey))
			must(tx.QueryRow(ctx, `INSERT INTO event(survey_id,event_id,survey_date,event_time,depth_m) VALUES($1,'site-inheritance-fixture','2026-12-12','09:00',5) RETURNING id`, survey).Scan(&event))
			original := `{"event":{"site_name_zh":"正式樣點","site_name_en__lookup":"CanonicalSite"},"belt_observations":[{"taxon_group":"fish","taxon_name_en__lookup":"Snapper","taxon_size_class__lookup":"","segment":1,"count":2}]}`
			draft := `{"event":{` + `"depth_m":5` + names + `},"belt_observations":[{"taxon_group":"fish","taxon_name_en__lookup":"Snapper","taxon_size_class__lookup":"","segment":1,"count":7}]}`
			for _, payload := range []string{original, draft} {
				_, err = tx.Exec(ctx, `INSERT INTO event_submission(event_id,payload) VALUES($1,$2::jsonb)`, event, payload)
				must(err)
			}
			review, err := NewReefDataRepository(tx).MergeReview(ctx, event)
			must(err)
			found := 0
			conflicts := 0
			for _, f := range review.Fields {
				expected := ""
				switch f.Path {
				case "/event/site_name_zh":
					expected = "正式樣點"
				case "/event/site_name_en__lookup":
					expected = "CanonicalSite"
				}
				if expected != "" {
					found++
					if f.Conflict {
						t.Fatalf("derived site name conflicts: %+v", f)
					}
					for _, c := range f.Choices {
						if c.Value != expected {
							t.Fatalf("expected event site %s, got %+v", expected, c)
						}
					}
				}
				if f.Conflict {
					conflicts++
					if f.Path != `/belt_observations/["fish","Snapper","",1]/count` {
						t.Fatalf("unexpected conflict: %+v", f)
					}
				}
			}
			if found != 2 || conflicts != 1 {
				t.Fatalf("site fields=%d, measurement conflicts=%d", found, conflicts)
			}
			// The review normalizes its fields, never rewrites original evidence.
			var stored json.RawMessage
			must(tx.QueryRow(ctx, `SELECT payload FROM event_submission WHERE event_id=$1 ORDER BY id DESC LIMIT 1`, event).Scan(&stored))
			var before, after any
			must(json.Unmarshal([]byte(draft), &before))
			must(json.Unmarshal(stored, &after))
			b, _ := json.Marshal(before)
			a, _ := json.Marshal(after)
			if string(a) != string(b) {
				t.Fatal("source payload was modified")
			}
		})
	}
}
