package repository

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"coast-monitoring/internal/policy"
	"coast-monitoring/internal/service"
	"github.com/google/uuid"
)

func TestActivityEditorPersistenceAndScope(t *testing.T) {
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
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var actor string
	var place, site, other int
	must(tx.QueryRow(ctx, `INSERT INTO users(email,name,role) VALUES('activity-editor@example.invalid','Test','admin') RETURNING id::text`).Scan(&actor))
	must(tx.QueryRow(ctx, `INSERT INTO reef_location(name) VALUES('活動測試地點') RETURNING id`).Scan(&place))
	must(tx.QueryRow(ctx, `INSERT INTO site(name_zh,reef_location_id) VALUES('活動樣點',$1) RETURNING id`, place).Scan(&site))
	must(tx.QueryRow(ctx, `INSERT INTO site(name_zh) VALUES('其他樣點') RETURNING id`).Scan(&other))
	repo := NewReefDataRepository(tx)
	start := time.Now().Add(24 * time.Hour)
	end := start.Add(3 * time.Hour)
	deadline := start.Add(-time.Hour)
	data := service.ContentData{Title: "Activity", Recruitment: "reef_check", ReefLocationID: &place, Location: "untrusted name", StartAt: start.Format(time.RFC3339), EndAt: end.Format(time.RFC3339), RegistrationDeadline: &deadline, EntryEnabled: true, SiteIDs: []int{site}}
	save := func(id int, version, status string, d service.ContentData) service.PublicContent {
		t.Helper()
		c, err := repo.SaveContent(ctx, id, service.PublicContentInput{Kind: "activity", Status: status, Version: version, Data: d}, actor)
		must(err)
		return c
	}
	created := save(0, "", "published", data)
	if created.Status != "draft" || !regexp.MustCompile(`^RC-[A-Z2-7]{10}$`).MatchString(created.EntryCode) {
		t.Fatalf("draft/short code: %+v", created)
	}
	var saved service.ContentData
	must(json.Unmarshal(created.Data, &saved))
	if saved.Location != "活動測試地點" || saved.ExpiresAt == nil || saved.ExpiresAt.In(time.FixedZone("Taipei", 28800)).Hour() != 22 || !saved.RegistrationDeadline.Equal(deadline) {
		t.Fatalf("saved fields: %+v", saved)
	}
	code := created.EntryCode
	_, err = repo.VerifyActivity(ctx, strings.ToLower(code))
	must(err)
	rows, err := repo.ListContent(ctx, "activity", false)
	must(err)
	found := false
	for _, c := range rows {
		if c.ID == created.ID {
			found = true
			if c.EntryCode != code {
				t.Fatal("code not retrievable")
			}
		}
	}
	if !found {
		t.Fatal("activity not listed")
	}
	updated := save(created.ID, created.UpdatedAt, "published", saved)
	if updated.EntryCode != code {
		t.Fatal("ordinary save rotated code")
	}
	public, err := repo.ListContent(ctx, "activity", true)
	must(err)
	raw, _ := json.Marshal(public)
	if strings.Contains(string(raw), code) || strings.Contains(string(raw), "entry_code") || strings.Contains(string(raw), "code_value") {
		t.Fatal("public code leak")
	}
	// Rejected cross-place scope must preserve the original activity/code.
	bad := saved
	bad.SiteIDs = []int{other}
	_, err = repo.SaveContent(ctx, updated.ID, service.PublicContentInput{Kind: "activity", Version: updated.UpdatedAt, Data: bad}, actor)
	if !errors.Is(err, service.ErrValidation) {
		t.Fatal("cross-place scope accepted", err)
	}

	// Historical hash-only codes remain valid but cannot be recovered before rotation.
	_, err = tx.Exec(ctx, `UPDATE reef_check_activity SET code_value=NULL WHERE id=$1`, *updated.EntryConfigID)
	must(err)
	rows, err = repo.ListContent(ctx, "activity", false)
	must(err)
	for _, c := range rows {
		if c.ID == updated.ID && c.EntryCode != "" {
			t.Fatal("invented legacy code")
		}
	}
	_, err = repo.VerifyActivity(ctx, code)
	must(err)
	_, err = tx.Exec(ctx, `UPDATE reef_check_activity SET expires_at=now()-interval '1 second' WHERE id=$1`, *updated.EntryConfigID)
	must(err)
	if _, err = repo.VerifyActivity(ctx, code); err == nil {
		t.Fatal("expired code accepted")
	}
	_, err = tx.Exec(ctx, `UPDATE reef_check_activity SET expires_at=$2 WHERE id=$1`, *updated.EntryConfigID, saved.ExpiresAt)
	must(err)
	rotated, err := repo.ChangeActivity(ctx, *updated.EntryConfigID, "rotate", policy.User{ID: uuid.MustParse(actor)})
	must(err)
	if rotated.Code == code {
		t.Fatal("rotation reused code")
	}
	if _, err = repo.VerifyActivity(ctx, code); err == nil {
		t.Fatal("old code still accepted")
	}
	_, err = repo.VerifyActivity(ctx, rotated.Code)
	must(err)
	rows, err = repo.ListContent(ctx, "activity", false)
	must(err)
	for _, c := range rows {
		if c.ID == updated.ID {
			updated = c
			if c.EntryCode != rotated.Code {
				t.Fatal("rotated code not persisted")
			}
		}
	}
	lecture := saved
	lecture.Recruitment = "ocean_lecture"
	lecture.EntryEnabled = false
	lecture.SiteIDs = nil
	lecture.ReefLocationID = nil
	lecture.Location = "講堂"
	updated = save(updated.ID, updated.UpdatedAt, "published", lecture)
	if updated.EntryCode != "" {
		t.Fatal("disabled code returned")
	}
	if _, err = repo.VerifyActivity(ctx, rotated.Code); err == nil {
		t.Fatal("lecture code still active")
	}
	if _, err = repo.ChangeActivity(ctx, *updated.EntryConfigID, "rotate", policy.User{ID: uuid.MustParse(actor)}); !errors.Is(err, service.ErrValidation) {
		t.Fatal("lecture entry reactivated", err)
	}
	audit, err := repo.PublicAudit(ctx)
	must(err)
	raw, _ = json.Marshal(audit)
	for _, secret := range []string{code, rotated.Code, "code_value", "code_hash"} {
		if strings.Contains(string(raw), secret) {
			t.Fatal("audit leaked", secret)
		}
	}
}
