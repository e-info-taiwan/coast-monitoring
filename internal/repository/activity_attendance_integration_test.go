package repository

import (
	"coast-monitoring/internal/service"
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"
)

func TestActivityAttendanceImportReviewAndWithdrawal(t *testing.T) {
	dsn := os.Getenv("REEF_DATA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("isolated PostgreSQL required")
	}
	ctx := context.Background()
	pool, e := integrationPool(ctx, dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer pool.Close()
	tx, e := pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	var actor string
	var p1, p2, activity int
	must(tx.QueryRow(ctx, `INSERT INTO users(email,name,role) VALUES('attendance-test@example.org','test','admin') RETURNING id::text`).Scan(&actor))
	must(tx.QueryRow(ctx, `INSERT INTO diver(name_zh,reef_check_code) VALUES('同名志工','Taiwan-90001') RETURNING id`).Scan(&p1))
	must(tx.QueryRow(ctx, `INSERT INTO diver(name_zh,reef_check_code) VALUES('同名志工','Taiwan-90002') RETURNING id`).Scan(&p2))
	must(tx.QueryRow(ctx, `INSERT INTO public_content(kind,publication_status,data) VALUES('activity','published','{"title":"潮境-1","start_at":"2025-07-05T00:00:00+08:00","end_at":"2025-07-06T23:59:00+08:00","recruitment_type":"reef_check"}') RETURNING id`).Scan(&activity))
	repo := NewReefDataRepository(tx)
	in := service.AttendanceImport{Batch: "test-v1", SourceURL: "https://example.org/source", Rows: []service.AttendanceSource{
		{Key: "1", NameZH: "同名志工", Certificate: "Taiwan-90001", ActivityName: "2025_潮境", Date: "2025-07-06"},
		{Key: "2", NameZH: "同名志工", ActivityName: "2025_潮境", Date: "2025-07-06"},
		{Key: "3", NameZH: "同名志工", Certificate: "Taiwan-90002", ActivityName: "2025_潮境取消", Date: "2025-07-06"},
	}}
	preview, e := repo.PreviewAttendance(ctx, in)
	must(e)
	if preview.Linked != 1 || preview.Pending != 2 {
		t.Fatalf("preview %+v", preview)
	}
	w, e := repo.AttendanceWorkspace(ctx)
	must(e)
	if len(w.Attendance) != 0 {
		t.Fatal("preview wrote data")
	}
	result, e := repo.ImportAttendance(ctx, in, actor)
	must(e)
	if result.Imported != 3 || result.Linked != 1 || result.Pending != 2 {
		t.Fatalf("import %+v", result)
	}
	repeat, e := repo.ImportAttendance(ctx, in, actor)
	must(e)
	if repeat.Unchanged != 3 || repeat.Linked != 0 {
		t.Fatalf("not idempotent %+v", repeat)
	}
	w, e = repo.AttendanceWorkspace(ctx)
	must(e)
	if len(w.Attendance) != 1 || len(w.Reviews) != 3 {
		t.Fatal("wrong counts")
	}
	var first struct {
		ID      int    `json:"id"`
		Diver   int    `json:"diver_id"`
		Version string `json:"version"`
	}
	must(json.Unmarshal(w.Attendance[0], &first))
	if first.Diver != p1 {
		t.Fatal("same names merged")
	}
	// One administrator can retain a source for review. Automatic reconciliation
	// must not override that decision even after its matching evidence improves.
	pending := w.Reviews[1]
	must(repo.ReviewAttendance(ctx, pending.ID, service.AttendanceDecision{Version: pending.Version, Decision: "pending", Reason: "需要核對簽到表"}, actor))
	stale := service.AttendanceDecision{Version: pending.Version, Decision: "link", ActivityID: activity, DiverID: p2, Reason: "signed attendance confirmed"}
	if e = repo.ReviewAttendance(ctx, pending.ID, stale, actor); !errors.Is(e, service.ErrConflict) {
		t.Fatalf("stale review %v", e)
	}
	w, e = repo.AttendanceWorkspace(ctx)
	must(e)
	pending = w.Reviews[1]
	stale.Version = pending.Version
	must(repo.ReviewAttendance(ctx, pending.ID, stale, actor))
	w, e = repo.AttendanceWorkspace(ctx)
	must(e)
	if len(w.Attendance) != 2 {
		t.Fatal("second person was merged")
	}
	var linked int
	must(tx.QueryRow(ctx, `SELECT count(*) FROM activity_attendance WHERE diver_id IN ($1,$2) AND activity_id=$3`, p1, p2, activity).Scan(&linked))
	if linked != 2 {
		t.Fatal("stable IDs lost")
	}
	must(repo.RevokeAttendance(ctx, first.ID, service.AttendanceDecision{Version: first.Version, Reason: "簽到登錄誤植"}, actor))
	result, e = repo.ReconcileAttendance(ctx, actor)
	must(e)
	if result.Linked != 0 {
		t.Fatal("reconcile restored withdrawn/cancelled attendance")
	}
	w, e = repo.AttendanceWorkspace(ctx)
	must(e)
	if w.Reviews[0].Status != "dismissed" || w.Reviews[0].AttendanceID != nil {
		t.Fatal("withdrawal source not retained")
	}
	// A second source cannot resurrect a withdrawn relationship.
	again := in
	again.Batch = "second-source"
	again.Rows = in.Rows[:1]
	result, e = repo.ImportAttendance(ctx, again, actor)
	must(e)
	if result.Linked != 0 || result.Pending != 1 {
		t.Fatal("import restored revoked link")
	}
	// Entire import rolls back on a changed original source row.
	bad := in
	bad.Rows = append([]service.AttendanceSource{{Key: "new", NameZH: "同名志工", ActivityName: "other", Date: "2025-07-06"}}, in.Rows[0])
	bad.Rows[1].NameZH = "changed"
	_, e = repo.ImportAttendance(ctx, bad, actor)
	if !errors.Is(e, service.ErrConflict) {
		t.Fatalf("changed evidence %v", e)
	}
	var count int
	must(tx.QueryRow(ctx, `SELECT count(*) FROM activity_attendance_source WHERE batch='test-v1' AND source_key='new'`).Scan(&count))
	if count != 0 {
		t.Fatal("partial import committed")
	}
	_, e = repo.SaveAttendance(ctx, service.AttendanceDecision{ActivityID: activity, DiverID: p1, Date: "2025-07-07", Reason: "outside date"}, actor)
	if !errors.Is(e, service.ErrValidation) {
		t.Fatal("out of range date accepted", e)
	}
	must(tx.QueryRow(ctx, `SELECT count(*) FROM transect_participant`).Scan(&count))
	if count != 0 {
		t.Fatal("attendance changed transect roles")
	}
	must(tx.QueryRow(ctx, `SELECT count(*) FROM diver WHERE id IN($1,$2) AND name_zh='同名志工'`, p1, p2).Scan(&count))
	if count != 2 {
		t.Fatal("diver records mutated")
	}
	if len(w.Audit) == 0 {
		t.Fatal("missing audit")
	}
}
