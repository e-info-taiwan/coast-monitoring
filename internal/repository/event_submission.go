package repository

import (
	"coast-monitoring/internal/policy"
	"coast-monitoring/internal/service"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Hide transaction creation from the existing materializer: the merge owns the transaction.
type mergeDB struct{ DBTX }

func (r ReefDataRepository) SubmitSurvey(ctx context.Context, sub service.ReefCheckSurveySubmission, actor *policy.User) (result service.ReefCheckSubmissionResult, err error) {
	if err = sub.Validate(); err != nil {
		return
	}
	err = reefTransaction(ctx, r.db, func(db DBTX) error {
		a, e := (ReefDataRepository{db: db}).checkActivityScope(ctx, sub)
		if e != nil {
			return e
		}
		var survey, id int
		var name, english, eventID string
		if e = db.QueryRow(ctx, `SELECT name_zh,COALESCE(name_en,'') FROM site WHERE id=$1 AND is_active`, sub.Event.SiteID).Scan(&name, &english); e != nil {
			return translateError(e)
		}
		if e = db.QueryRow(ctx, `INSERT INTO survey(site_id,start_date,end_date) VALUES($1,$2,$2) ON CONFLICT(site_id,start_date) DO UPDATE SET end_date=GREATEST(survey.end_date,EXCLUDED.end_date) RETURNING id`, sub.Event.SiteID, sub.Event.SurveyDate).Scan(&survey); e != nil {
			return e
		}
		tm := strings.ReplaceAll(strings.TrimSpace(sub.Event.EventTime), "-", ":")
		if tm == "" {
			tm = "na"
		}
		sub.Event.EventTime = tm
		if _, e = db.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, fmt.Sprintf("%d:%s:%s:%g", sub.Event.SiteID, sub.Event.SurveyDate, tm, sub.Event.DepthM)); e != nil {
			return e
		}
		eventID = fmt.Sprintf("%s_%s_%s_%gm", english, strings.ReplaceAll(sub.Event.SurveyDate, "-", "_"), strings.ReplaceAll(tm, ":", "-"), sub.Event.DepthM)

		if sub.EventDBID != nil {
			if a == nil {
				return fmt.Errorf("%w: 加入既有場次需驗證活動代碼", service.ErrValidation)
			}
			var existingSite int
			var existingActivity *int
			if e = db.QueryRow(ctx, `SELECT e.id,e.event_id,s.site_id,e.activity_id,e.survey_id FROM event e JOIN survey s ON s.id=e.survey_id WHERE e.id=$1 FOR UPDATE`, *sub.EventDBID).Scan(&id, &eventID, &existingSite, &existingActivity, &survey); e != nil {
				return translateError(e)
			}
			if existingSite != sub.Event.SiteID || existingActivity == nil || *existingActivity != a.ActivityID {
				return fmt.Errorf("%w: 場次不屬於此活動或樣點", service.ErrValidation)
			}
		} else {
			e = db.QueryRow(ctx, `SELECT id,event_id FROM event WHERE survey_id=$1 AND survey_date=$2 AND replace(event_time,'-',':')=$3 AND depth_m=$4 FOR UPDATE`, survey, sub.Event.SurveyDate, tm, sub.Event.DepthM).Scan(&id, &eventID)
			if e != nil && translateError(e) != service.ErrNotFound {
				return e
			}
			if id == 0 {
				if e = db.QueryRow(ctx, `INSERT INTO event(survey_id,event_id,survey_date,event_time,depth_m,cwa_station_id) VALUES($1,$2,$3,$4,$5,COALESCE($6,(SELECT cwa_station_id FROM site WHERE id=$7))) RETURNING id,event_id`, survey, eventID, sub.Event.SurveyDate, tm, sub.Event.DepthM, sub.Event.CWAStationID, sub.Event.SiteID).Scan(&id, &eventID); e != nil {
					return translateError(e)
				}
			}
		}

		if a != nil {
			var activity *int
			if e = db.QueryRow(ctx, `SELECT activity_id FROM event WHERE id=$1 FOR UPDATE`, id).Scan(&activity); e != nil {
				return e
			}
			if activity != nil && *activity != a.ActivityID {
				return fmt.Errorf("%w: 場次屬於不同活動", service.ErrConflict)
			}
			if _, e = db.Exec(ctx, `UPDATE event SET activity_id=$2 WHERE id=$1`, id, a.ActivityID); e != nil {
				return e
			}
			if _, e = db.Exec(ctx, `INSERT INTO reef_check_entry_metadata(event_id,entry_config_id) VALUES($1,$2) ON CONFLICT(event_id) DO NOTHING`, id, a.ID); e != nil {
				return e
			}
		}
		// Never store the shared activity access code in a submission or audit snapshot.
		sub.ActivityCode = ""
		raw, e := json.Marshal(sub)
		if e != nil {
			return e
		}
		names := []string{}
		for _, t := range sub.Transects {
			names = append(names, t.Recorders...)
		}
		var actorID any
		if actor != nil {
			actorID = actor.ID
		}
		var sid int64
		if e = db.QueryRow(ctx, `INSERT INTO event_submission(event_id,submitted_by,recorder_names,payload) VALUES($1,$2,$3,$4) RETURNING id`, id, actorID, names, raw).Scan(&sid); e != nil {
			return e
		}
		if _, e = db.Exec(ctx, `UPDATE event SET review_status='pending',merged_by=NULL,merged_at=NULL,confirmed_by=NULL,confirmed_at=NULL,publication_status='draft',updated_at=clock_timestamp() WHERE id=$1`, id); e != nil {
			return e
		}
		result = service.ReefCheckSubmissionResult{SubmissionID: sid, EventDBID: id, EventID: eventID, SurveyDBID: survey, Status: "saved", ReviewStatus: "pending", PublicationStatus: "draft", ReceiptID: fmt.Sprintf("RC-S-%d", sid), SiteNameZH: name, SiteNameEN: english, SurveyDate: sub.Event.SurveyDate, EventTime: tm, DepthM: sub.Event.DepthM, SavedAt: time.Now().UTC().Format(time.RFC3339)}
		for _, t := range sub.Transects {
			result.Methods = append(result.Methods, t.Method)
		}
		return nil
	})
	return
}
func (r ReefDataRepository) MergeReview(ctx context.Context, id int) (out service.EventMergeReview, err error) {
	var raw []byte
	if err = r.db.QueryRow(ctx, reefEventSelect+` WHERE e.id=$1`, id).Scan(&raw); err != nil {
		return out, translateError(err)
	}
	if err = json.Unmarshal(raw, &out.Event); err != nil {
		return
	}
	out.Submissions, err = jsonRows[service.EventSubmission](ctx, r.db, `SELECT to_jsonb(s)||jsonb_build_object('created_at',s.created_at::text) FROM event_submission s WHERE event_id=$1 ORDER BY id`, id)
	if err != nil {
		return
	}
	if out.Event.MergedBy != nil {
		if err = r.db.QueryRow(ctx, `SELECT name FROM users WHERE id=$1`, *out.Event.MergedBy).Scan(&out.MergerName); err != nil {
			return
		}
	}
	if out.Event.ConfirmedBy != nil {
		if err = r.db.QueryRow(ctx, `SELECT name FROM users WHERE id=$1`, *out.Event.ConfirmedBy).Scan(&out.ConfirmerName); err != nil {
			return
		}
	}
	out.Fields, err = service.MergeFields(out.Submissions)
	if err != nil {
		return
	}
	for i := range out.Fields {
		f := &out.Fields[i]
		var baseline any
		switch f.Path {
		case "/event/event_time":
			baseline = out.Event.EventTime
		case "/event/depth_m":
			baseline = out.Event.DepthM
		default:
			continue
		}
		b, _ := json.Marshal(baseline)
		different := false
		for _, c := range f.Choices {
			v, _ := json.Marshal(c.Value)
			if string(v) != string(b) {
				different = true
			}
		}
		if different {
			f.Conflict = true
			f.Choices = append([]service.MergeChoice{{SubmissionID: 0, Value: baseline}}, f.Choices...)
		}
	}
	out.History, err = jsonRows[json.RawMessage](ctx, r.db, `SELECT jsonb_build_object('id',a.id,'action',a.action,'actor_name',u.name,'created_at',a.created_at,'submission_ids',a.submission_ids,'resolutions',a.resolutions) FROM event_merge_audit a JOIN users u ON u.id=a.actor_id WHERE event_id=$1 ORDER BY a.id DESC`, id)
	if err != nil {
		return
	}
	var version string
	err = r.db.QueryRow(ctx, `SELECT updated_at::text FROM event WHERE id=$1`, id).Scan(&version)
	b, _ := json.Marshal(out.Submissions)
	out.Version = fmt.Sprintf("%x", sha256.Sum256(append([]byte(version), b...)))
	return
}
func (r ReefDataRepository) MergeEvent(ctx context.Context, id int, in service.EventMergeInput, actor policy.User) error {
	if !policy.CanUseAdminAPI(actor) {
		return service.ErrForbidden
	}
	return reefTransaction(ctx, r.db, func(db DBTX) error {
		var locked int
		if err := db.QueryRow(ctx, `SELECT id FROM event WHERE id=$1 FOR UPDATE`, id).Scan(&locked); err != nil {
			return translateError(err)
		}
		repo := ReefDataRepository{db: mergeDB{db}}
		review, err := repo.MergeReview(ctx, id)
		if err != nil {
			return err
		}
		if in.Version != review.Version {
			return service.ErrConflict
		}
		if len(review.Submissions) == 0 {
			return fmt.Errorf("%w: 尚無提交紀錄", service.ErrValidation)
		}
		sub, err := service.ResolveMerge(review.Fields, in.Resolutions)
		if err != nil {
			return err
		}
		// A merge may resolve metadata, but cannot silently move a submission to another survey.
		if sub.Event.SiteID != review.Event.SiteID || sub.Event.SurveyDate != review.Event.SurveyDate {
			return fmt.Errorf("%w: 場次識別不同，請先核對是否屬於同一場次", service.ErrValidation)
		}
		if err = sub.Validate(); err != nil {
			return err
		}
		if _, err = db.Exec(ctx, `UPDATE event SET event_time=$2,depth_m=$3 WHERE id=$1`, id, sub.Event.EventTime, sub.Event.DepthM); err != nil {
			return translateError(err)
		}
		if _, err = db.Exec(ctx, `DELETE FROM transect WHERE event_id=$1`, review.Event.EventID); err != nil {
			return err
		}
		if _, err = repo.materializeSurvey(ctx, sub, &actor, id); err != nil {
			return err
		}
		m := sub.EntryMetadata
		if _, err = db.Exec(ctx, `UPDATE reef_check_entry_metadata SET weather=NULLIF($2,''),air_temperature_c=$3,latitude=$4,longitude=$5 WHERE event_id=$1`, id, m.Weather, m.AirTemperature, m.Latitude, m.Longitude); err != nil {
			return err
		}
		sub.ActivityCode = ""
		raw, _ := json.Marshal(sub)
		if _, err = db.Exec(ctx, `UPDATE event SET submission_snapshot=$2 WHERE id=$1`, id, raw); err != nil {
			return err
		}
		res, _ := json.Marshal(in.Resolutions)
		ids := []int64{}
		for _, s := range review.Submissions {
			ids = append(ids, s.ID)
		}
		if _, err = db.Exec(ctx, `UPDATE event SET review_status='merged',merged_by=$2,merged_at=clock_timestamp(),confirmed_by=NULL,confirmed_at=NULL,publication_status='draft' WHERE id=$1`, id, actor.ID); err != nil {
			return err
		}
		_, err = db.Exec(ctx, `INSERT INTO event_merge_audit(event_id,actor_id,action,submission_ids,resolutions,result) VALUES($1,$2,'merge',$3,$4,$5)`, id, actor.ID, ids, res, raw)
		return err
	})
}
func (r ReefDataRepository) ConfirmEvent(ctx context.Context, id int, version string, actor policy.User) error {
	if !policy.CanUseAdminAPI(actor) {
		return service.ErrForbidden
	}
	return reefTransaction(ctx, r.db, func(db DBTX) error {
		var locked int
		if err := db.QueryRow(ctx, `SELECT id FROM event WHERE id=$1 FOR UPDATE`, id).Scan(&locked); err != nil {
			return translateError(err)
		}
		review, err := (ReefDataRepository{db: mergeDB{db}}).MergeReview(ctx, id)
		if err != nil {
			return err
		}
		if version != review.Version {
			return service.ErrConflict
		}
		if review.Event.ReviewStatus != "merged" || review.Event.MergedBy == nil || *review.Event.MergedBy == actor.ID {
			return fmt.Errorf("%w: 必須由非合併者的另一位管理員確認", service.ErrValidation)
		}
		if err = validateStoredEvent(ctx, db, review.Event.EventID); err != nil {
			return err
		}
		if _, err = db.Exec(ctx, `UPDATE event SET review_status='confirmed',confirmed_by=$2,confirmed_at=clock_timestamp() WHERE id=$1`, id, actor.ID); err != nil {
			return err
		}
		_, err = db.Exec(ctx, `INSERT INTO event_merge_audit(event_id,actor_id,action,submission_ids,result) SELECT $1,$2,'confirm',submission_ids,result FROM event_merge_audit WHERE event_id=$1 AND action='merge' ORDER BY id DESC LIMIT 1`, id, actor.ID)
		return err
	})
}
