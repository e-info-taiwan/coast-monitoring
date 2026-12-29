package repository

import (
	"coast-monitoring/internal/service"
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

type attendanceReview struct {
	ID           int                      `json:"id"`
	Batch        string                   `json:"batch"`
	SourceURL    string                   `json:"source_url"`
	Source       service.AttendanceSource `json:"source"`
	Status       string                   `json:"status"`
	AttendanceID *int                     `json:"attendance_id"`
	Reason       string                   `json:"reason"`
	Version      string                   `json:"version"`
	Match        service.AttendanceMatch  `json:"match"`
}
type AttendanceWorkspace struct {
	Activities []service.AttendanceActivity `json:"activities"`
	People     []service.AttendancePerson   `json:"people"`
	Attendance []json.RawMessage            `json:"attendance"`
	Reviews    []attendanceReview           `json:"reviews"`
	Audit      []json.RawMessage            `json:"audit"`
}
type AttendanceImportResult struct {
	Imported  int                `json:"imported"`
	Linked    int                `json:"linked"`
	Pending   int                `json:"pending"`
	Unchanged int                `json:"unchanged"`
	Rows      []attendanceReview `json:"rows,omitempty"`
}

func attendanceCatalog(ctx context.Context, db DBTX) ([]service.AttendancePerson, []service.AttendanceActivity, error) {
	people := []service.AttendancePerson{}
	activities := []service.AttendanceActivity{}
	rows, e := db.Query(ctx, `SELECT id,COALESCE(name_zh,''),COALESCE(name_en,''),COALESCE(reef_check_code,''),is_active FROM diver ORDER BY id`)
	if e != nil {
		return nil, nil, e
	}
	for rows.Next() {
		var p service.AttendancePerson
		if e = rows.Scan(&p.ID, &p.NameZH, &p.NameEN, &p.Certificate, &p.Active); e != nil {
			rows.Close()
			return nil, nil, e
		}
		people = append(people, p)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, nil, e
	}
	rows, e = db.Query(ctx, `SELECT id,COALESCE(data->>'title',''),COALESCE((NULLIF(data->>'start_at','')::timestamptz AT TIME ZONE 'Asia/Taipei')::date::text,''),COALESCE((NULLIF(data->>'end_at','')::timestamptz AT TIME ZONE 'Asia/Taipei')::date::text,''),publication_status,COALESCE(data->>'recruitment_type',''),updated_at::text FROM public_content WHERE kind='activity' ORDER BY id`)
	if e != nil {
		return nil, nil, e
	}
	defer rows.Close()
	for rows.Next() {
		var a service.AttendanceActivity
		if e = rows.Scan(&a.ID, &a.Title, &a.StartDate, &a.EndDate, &a.Status, &a.Category, &a.Version); e != nil {
			return nil, nil, e
		}
		activities = append(activities, a)
	}
	return people, activities, rows.Err()
}
func attendanceJSON(ctx context.Context, db DBTX, sql string, args ...any) ([]json.RawMessage, error) {
	rows, e := db.Query(ctx, sql, args...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []json.RawMessage{}
	for rows.Next() {
		var b json.RawMessage
		if e = rows.Scan(&b); e != nil {
			return nil, e
		}
		out = append(out, b)
	}
	return out, rows.Err()
}
func (r ReefDataRepository) AttendanceWorkspace(ctx context.Context) (AttendanceWorkspace, error) {
	var w AttendanceWorkspace
	var e error
	w.People, w.Activities, e = attendanceCatalog(ctx, r.db)
	if e != nil {
		return w, e
	}
	w.Attendance, e = attendanceJSON(ctx, r.db, `SELECT to_jsonb(a)||jsonb_build_object('version',a.updated_at::text,'date',a.attendance_date::text,'name_zh',COALESCE(d.name_zh,''),'name_en',COALESCE(d.name_en,''),'certificate',COALESCE(d.reef_check_code,''),'activity_name',c.data->>'title') FROM activity_attendance a JOIN diver d ON d.id=a.diver_id JOIN public_content c ON c.id=a.activity_id ORDER BY a.attendance_date DESC,a.id`)
	if e != nil {
		return w, e
	}
	rows, e := r.db.Query(ctx, `SELECT id,batch,source_url,source_data,status,attendance_id,reason,updated_at::text FROM activity_attendance_source ORDER BY id`)
	if e != nil {
		return w, e
	}
	w.Reviews = []attendanceReview{}
	for rows.Next() {
		var x attendanceReview
		var raw []byte
		if e = rows.Scan(&x.ID, &x.Batch, &x.SourceURL, &raw, &x.Status, &x.AttendanceID, &x.Reason, &x.Version); e != nil {
			rows.Close()
			return w, e
		}
		if e = json.Unmarshal(raw, &x.Source); e != nil {
			rows.Close()
			return w, e
		}
		x.Match = service.MatchAttendance(x.Source, w.People, w.Activities)
		w.Reviews = append(w.Reviews, x)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return w, e
	}
	w.Audit, e = attendanceJSON(ctx, r.db, `SELECT to_jsonb(a) FROM activity_attendance_audit a ORDER BY id DESC LIMIT 200`)
	return w, e
}
func lockAttendance(ctx context.Context, db DBTX) error {
	// All attendance writers share one transaction lock; catalog locks keep
	// identity/date checks valid until the relationship has been committed.
	for _, q := range []string{`SELECT pg_advisory_xact_lock(76129,40)`, `SELECT id FROM public_content WHERE kind='activity' ORDER BY id FOR SHARE`, `SELECT id FROM diver ORDER BY id FOR SHARE`} {
		if _, e := db.Exec(ctx, q); e != nil {
			return e
		}
	}
	return nil
}
func attendanceAudit(ctx context.Context, db DBTX, actor, action string, aid, sid *int, before, after []byte) error {
	_, e := db.Exec(ctx, `INSERT INTO activity_attendance_audit(actor_id,action,attendance_id,source_id,before_data,after_data) VALUES($1::uuid,$2,$3,$4,$5::jsonb,$6::jsonb)`, actor, action, aid, sid, before, after)
	return e
}
func attendanceSnapshot(ctx context.Context, db DBTX, table string, id int) ([]byte, error) {
	// table is chosen by internal callers, never from an HTTP parameter.
	var b []byte
	e := db.QueryRow(ctx, `SELECT to_jsonb(x) FROM `+table+` x WHERE id=$1`, id).Scan(&b)
	return b, e
}
func validateAttendanceSelection(in service.AttendanceDecision, people []service.AttendancePerson, activities []service.AttendanceActivity) error {
	if strings.TrimSpace(in.Reason) == "" || len(in.Reason) > 2000 {
		return fmt.Errorf("%w: 請填核實依據", service.ErrValidation)
	}
	validPerson, validActivity := false, false
	for _, p := range people {
		if p.ID == in.DiverID && p.Active {
			validPerson = true
		}
	}
	for _, a := range activities {
		if a.ID == in.ActivityID && a.Status != "archived" && service.AttendanceDateWithin(in.Date, a) {
			validActivity = true
		}
	}
	if !validPerson || !validActivity {
		return fmt.Errorf("%w: 人員需啟用，日期需在所選活動範圍內，活動不可封存", service.ErrValidation)
	}
	return nil
}
func ensureAttendance(ctx context.Context, db DBTX, in service.AttendanceDecision, actor string, reactivate bool) (int, bool, error) {
	var id int
	var active bool
	if e := db.QueryRow(ctx, `INSERT INTO activity_attendance(activity_id,diver_id,attendance_date,evidence,created_by,updated_by) VALUES($1,$2,$3::date,$4,$5::uuid,$5::uuid) ON CONFLICT(activity_id,diver_id,attendance_date) DO NOTHING RETURNING id`, in.ActivityID, in.DiverID, in.Date, in.Reason, actor).Scan(&id); e == nil {
		after, e := attendanceSnapshot(ctx, db, "activity_attendance", id)
		if e != nil {
			return 0, false, e
		}
		return id, true, attendanceAudit(ctx, db, actor, "create", &id, nil, nil, after)
	} else if translateError(e) != service.ErrNotFound {
		return 0, false, translateError(e)
	}
	if e := db.QueryRow(ctx, `SELECT id,is_active FROM activity_attendance WHERE activity_id=$1 AND diver_id=$2 AND attendance_date=$3::date FOR UPDATE`, in.ActivityID, in.DiverID, in.Date).Scan(&id, &active); e != nil {
		return 0, false, e
	}
	if active {
		return id, true, nil
	}
	if !reactivate {
		return id, false, nil
	}
	before, e := attendanceSnapshot(ctx, db, "activity_attendance", id)
	if e != nil {
		return 0, false, e
	}
	if _, e = db.Exec(ctx, `UPDATE activity_attendance SET is_active=true,evidence=$2,updated_by=$3::uuid,updated_at=clock_timestamp() WHERE id=$1`, id, in.Reason, actor); e != nil {
		return 0, false, e
	}
	after, e := attendanceSnapshot(ctx, db, "activity_attendance", id)
	if e != nil {
		return 0, false, e
	}
	return id, true, attendanceAudit(ctx, db, actor, "restore", &id, nil, before, after)
}
func linkAttendanceSource(ctx context.Context, db DBTX, id int, in service.AttendanceDecision, actor string, automatic bool) (bool, error) {
	before, e := attendanceSnapshot(ctx, db, "activity_attendance_source", id)
	if e != nil {
		return false, e
	}
	aid, active, e := ensureAttendance(ctx, db, in, actor, !automatic)
	if e != nil {
		return false, e
	}
	if !active {
		_, e = db.Exec(ctx, `UPDATE activity_attendance_source SET reason='既有出席已撤回；需人工確認是否恢復',updated_at=clock_timestamp() WHERE id=$1`, id)
		return false, e
	}
	_, e = db.Exec(ctx, `UPDATE activity_attendance_source SET status='linked',attendance_id=$2,reason=$3,reviewed_by=$4::uuid,updated_at=clock_timestamp() WHERE id=$1`, id, aid, in.Reason, actor)
	if e != nil {
		return false, e
	}
	after, e := attendanceSnapshot(ctx, db, "activity_attendance_source", id)
	if e != nil {
		return false, e
	}
	return true, attendanceAudit(ctx, db, actor, "link_source", &aid, &id, before, after)
}
func (r ReefDataRepository) PreviewAttendance(ctx context.Context, in service.AttendanceImport) (AttendanceImportResult, error) {
	out := AttendanceImportResult{Rows: []attendanceReview{}}
	if e := in.Validate(); e != nil {
		return out, e
	}
	people, activities, e := attendanceCatalog(ctx, r.db)
	if e != nil {
		return out, e
	}
	for _, s := range in.Rows {
		m := service.MatchAttendance(s, people, activities)
		out.Rows = append(out.Rows, attendanceReview{Source: s, Match: m})
		if m.DiverID > 0 && m.ActivityID > 0 {
			out.Linked++
		} else {
			out.Pending++
		}
	}
	return out, nil
}
func (r ReefDataRepository) ImportAttendance(ctx context.Context, in service.AttendanceImport, actor string) (AttendanceImportResult, error) {
	out := AttendanceImportResult{}
	if e := in.Validate(); e != nil {
		return out, e
	}
	e := reefTransaction(ctx, r.db, func(db DBTX) error {
		if e := lockAttendance(ctx, db); e != nil {
			return e
		}
		people, activities, e := attendanceCatalog(ctx, db)
		if e != nil {
			return e
		}
		for _, s := range in.Rows {
			raw, _ := json.Marshal(s)
			var id int
			e = db.QueryRow(ctx, `INSERT INTO activity_attendance_source(batch,source_key,source_url,source_data) VALUES($1,$2,$3,$4::jsonb) ON CONFLICT(batch,source_key) DO NOTHING RETURNING id`, in.Batch, s.Key, in.SourceURL, raw).Scan(&id)
			if e != nil {
				if translateError(e) != service.ErrNotFound {
					return e
				}
				var same bool
				if e = db.QueryRow(ctx, `SELECT source_data=$3::jsonb AND source_url=$4 FROM activity_attendance_source WHERE batch=$1 AND source_key=$2`, in.Batch, s.Key, raw, in.SourceURL).Scan(&same); e != nil {
					return e
				}
				if !same {
					return fmt.Errorf("%w: 批次 %s 的來源列 %s 內容已改變；請另建批次並核對", service.ErrConflict, in.Batch, s.Key)
				}
				out.Unchanged++
				continue
			}
			out.Imported++
			m := service.MatchAttendance(s, people, activities)
			if m.DiverID > 0 && m.ActivityID > 0 {
				linked, e := linkAttendanceSource(ctx, db, id, service.AttendanceDecision{ActivityID: m.ActivityID, DiverID: m.DiverID, Date: s.Date, Reason: m.Reason}, actor, true)
				if e != nil {
					return e
				}
				if linked {
					out.Linked++
				} else {
					out.Pending++
				}
			} else {
				if _, e = db.Exec(ctx, `UPDATE activity_attendance_source SET reason=$2 WHERE id=$1`, id, m.Reason); e != nil {
					return e
				}
				out.Pending++
			}
			after, e := attendanceSnapshot(ctx, db, "activity_attendance_source", id)
			if e != nil {
				return e
			}
			if e = attendanceAudit(ctx, db, actor, "import_source", nil, &id, nil, after); e != nil {
				return e
			}
		}
		return nil
	})
	if e != nil {
		return AttendanceImportResult{}, translateError(e)
	}
	return out, nil
}
func (r ReefDataRepository) ReconcileAttendance(ctx context.Context, actor string) (AttendanceImportResult, error) {
	out := AttendanceImportResult{}
	e := reefTransaction(ctx, r.db, func(db DBTX) error {
		if e := lockAttendance(ctx, db); e != nil {
			return e
		}
		people, activities, e := attendanceCatalog(ctx, db)
		if e != nil {
			return e
		}
		rows, e := db.Query(ctx, `SELECT id,source_data FROM activity_attendance_source WHERE status='pending' AND reviewed_by IS NULL ORDER BY id FOR UPDATE`)
		if e != nil {
			return e
		}
		pending := []attendanceReview{}
		for rows.Next() {
			var x attendanceReview
			var raw []byte
			if e = rows.Scan(&x.ID, &raw); e != nil {
				rows.Close()
				return e
			}
			if e = json.Unmarshal(raw, &x.Source); e != nil {
				rows.Close()
				return e
			}
			pending = append(pending, x)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
		for _, x := range pending {
			m := service.MatchAttendance(x.Source, people, activities)
			if m.DiverID > 0 && m.ActivityID > 0 {
				linked, e := linkAttendanceSource(ctx, db, x.ID, service.AttendanceDecision{ActivityID: m.ActivityID, DiverID: m.DiverID, Date: x.Source.Date, Reason: m.Reason}, actor, true)
				if e != nil {
					return e
				}
				if linked {
					out.Linked++
				} else {
					out.Pending++
				}
			} else {
				out.Pending++
				if _, e = db.Exec(ctx, `UPDATE activity_attendance_source SET reason=$2,updated_at=CASE WHEN reason<>$2 THEN clock_timestamp() ELSE updated_at END WHERE id=$1`, x.ID, m.Reason); e != nil {
					return e
				}
			}
		}
		return nil
	})
	if e != nil {
		return AttendanceImportResult{}, translateError(e)
	}
	return out, nil
}
func (r ReefDataRepository) SaveAttendance(ctx context.Context, in service.AttendanceDecision, actor string) (int, error) {
	var id int
	e := reefTransaction(ctx, r.db, func(db DBTX) error {
		if e := lockAttendance(ctx, db); e != nil {
			return e
		}
		p, a, e := attendanceCatalog(ctx, db)
		if e != nil {
			return e
		}
		if e = validateAttendanceSelection(in, p, a); e != nil {
			return e
		}
		id, _, e = ensureAttendance(ctx, db, in, actor, true)
		return e
	})
	return id, translateError(e)
}
func (r ReefDataRepository) ReviewAttendance(ctx context.Context, id int, in service.AttendanceDecision, actor string) error {
	if id <= 0 || in.Version == "" || strings.TrimSpace(in.Reason) == "" || len(in.Reason) > 2000 || (in.Decision != "link" && in.Decision != "dismiss" && in.Decision != "pending") {
		return service.ErrValidation
	}
	return translateError(reefTransaction(ctx, r.db, func(db DBTX) error {
		if e := lockAttendance(ctx, db); e != nil {
			return e
		}
		var version, status string
		var raw []byte
		if e := db.QueryRow(ctx, `SELECT updated_at::text,status,source_data FROM activity_attendance_source WHERE id=$1 FOR UPDATE`, id).Scan(&version, &status, &raw); e != nil {
			return e
		}
		if version != in.Version || status == "linked" {
			return service.ErrConflict
		}
		var s service.AttendanceSource
		if e := json.Unmarshal(raw, &s); e != nil {
			return e
		}
		if in.Decision == "link" {
			in.Date = s.Date
			p, a, e := attendanceCatalog(ctx, db)
			if e != nil {
				return e
			}
			if e = validateAttendanceSelection(in, p, a); e != nil {
				return e
			}
			_, e = linkAttendanceSource(ctx, db, id, in, actor, false)
			return e
		}
		before, e := attendanceSnapshot(ctx, db, "activity_attendance_source", id)
		if e != nil {
			return e
		}
		status = "pending"
		if in.Decision == "dismiss" {
			status = "dismissed"
		}
		if _, e = db.Exec(ctx, `UPDATE activity_attendance_source SET status=$2,reason=$3,reviewed_by=$4::uuid,updated_at=clock_timestamp() WHERE id=$1`, id, status, in.Reason, actor); e != nil {
			return e
		}
		after, e := attendanceSnapshot(ctx, db, "activity_attendance_source", id)
		if e != nil {
			return e
		}
		return attendanceAudit(ctx, db, actor, "review_source", nil, &id, before, after)
	}))
}
func (r ReefDataRepository) RevokeAttendance(ctx context.Context, id int, in service.AttendanceDecision, actor string) error {
	if id <= 0 || in.Version == "" || strings.TrimSpace(in.Reason) == "" || len(in.Reason) > 2000 {
		return service.ErrValidation
	}
	return translateError(reefTransaction(ctx, r.db, func(db DBTX) error {
		if e := lockAttendance(ctx, db); e != nil {
			return e
		}
		var version string
		if e := db.QueryRow(ctx, `SELECT updated_at::text FROM activity_attendance WHERE id=$1 FOR UPDATE`, id).Scan(&version); e != nil {
			return e
		}
		if version != in.Version {
			return service.ErrConflict
		}
		before, e := attendanceSnapshot(ctx, db, "activity_attendance", id)
		if e != nil {
			return e
		}
		if _, e = db.Exec(ctx, `UPDATE activity_attendance SET is_active=false,evidence=$2,updated_by=$3::uuid,updated_at=clock_timestamp() WHERE id=$1`, id, in.Reason, actor); e != nil {
			return e
		}
		// Keep original evidence, but dismiss linked source rows so a later automatic
		// reconciliation cannot undo an administrator's withdrawal.
		if _, e = db.Exec(ctx, `WITH old AS(SELECT * FROM activity_attendance_source WHERE attendance_id=$1), changed AS(UPDATE activity_attendance_source SET status='dismissed',attendance_id=NULL,reason=$2,reviewed_by=$3::uuid,updated_at=clock_timestamp() WHERE attendance_id=$1 RETURNING *) INSERT INTO activity_attendance_audit(attendance_id,source_id,actor_id,action,before_data,after_data) SELECT $1,old.id,$3::uuid,'revoke_source',to_jsonb(old),to_jsonb(changed) FROM old JOIN changed USING(id)`, id, in.Reason, actor); e != nil {
			return e
		}
		after, e := attendanceSnapshot(ctx, db, "activity_attendance", id)
		if e != nil {
			return e
		}
		return attendanceAudit(ctx, db, actor, "revoke", &id, nil, before, after)
	}))
}
