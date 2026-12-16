package repository

import (
	"context"
	"encoding/json"
	"os"
	"testing"
)

func TestActivityListDateDescending(t *testing.T) {
	dsn := os.Getenv("REEF_DATA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("isolated PostgreSQL required")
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
	if _, err = tx.Exec(ctx, `DELETE FROM public_content WHERE kind='activity'`); err != nil {
		t.Fatal(err)
	}
	// Insert out of date order, including different UTC offsets and sort_order.
	for _, row := range []struct {
		title, date, status string
		sort                int
	}{
		{"newest", "2027-01-01T01:00:00+08:00", "published", 99},
		{"oldest", "2025-01-01T09:00:00+08:00", "published", -99},
		{"middle", "2026-12-31T16:30:00Z", "published", 0},
		{"same-time-later-id", "2026-12-31T16:30:00Z", "draft", 0},
	} {
		raw, _ := json.Marshal(map[string]any{"title": row.title, "start_at": row.date, "sort_order": row.sort})
		if _, err = tx.Exec(ctx, `INSERT INTO public_content(kind,publication_status,data) VALUES('activity',$1,$2::jsonb)`, row.status, raw); err != nil {
			t.Fatal(err)
		}
	}
	repo := NewReefDataRepository(tx)
	for _, public := range []bool{false, true} {
		rows, err := repo.listContentRows(ctx, "activity", public)
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"newest", "same-time-later-id", "middle", "oldest"}
		if public {
			want = []string{"newest", "middle", "oldest"}
		}
		if len(rows) != len(want) {
			t.Fatalf("public=%v count=%d", public, len(rows))
		}
		for i, row := range rows {
			var data struct {
				Title string `json:"title"`
			}
			if err = json.Unmarshal(row.Data, &data); err != nil {
				t.Fatal(err)
			}
			if data.Title != want[i] {
				t.Fatalf("public=%v row %d = %q, want %q", public, i, data.Title, want[i])
			}
		}
	}
}
