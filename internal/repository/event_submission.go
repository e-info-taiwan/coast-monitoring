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
	if len(sub.HandboardPhotos) > 8 {
		return result, fmt.Errorf("%w: 每份填報最多 8 張手板照片", service.ErrValidation)
	}
	if err = sub.Validate(); err != nil {
		return
	}
	err = reefTransaction(ctx, r.db, func(db DBTX) error {
		a, e := (ReefDataRepository{db: db}).checkActivityScope(ctx, sub)
		if e != nil {
			return e
		}
		if e = validatePhotoScope(ctx, db, sub, a); e != nil {
			return e
		}
		if e = validateSubmissionFishBoard(ctx, db, sub); e != nil {
			return e
		}
		if e = resolveAirSource(ctx, db, &sub.EntryMetadata, sub.Event.SiteID, sub.Event.SurveyDate, sub.Event.EventTime); e != nil {
			return e
		}
		var survey, id int
		createdEvent := false
		var name, english, eventID, siteCode string
		var siteLatitude, siteLongitude *float64
		var defaults []byte
		if e = db.QueryRow(ctx, `SELECT name_zh,COALESCE(name_en,''),COALESCE(site_code,''),latitude,longitude,site_defaults FROM site WHERE id=$1 AND is_active`, sub.Event.SiteID).Scan(&name, &english, &siteCode, &siteLatitude, &siteLongitude, &defaults); e != nil {
			return translateError(e)
		}
		if sub.EntryMetadata.Latitude == nil && sub.EntryMetadata.Longitude == nil && siteLatitude != nil && siteLongitude != nil {
			sub.EntryMetadata.Latitude, sub.EntryMetadata.Longitude = siteLatitude, siteLongitude
		}
		if e = db.QueryRow(ctx, `INSERT INTO survey(site_id,start_date,end_date) VALUES($1,$2,$2) ON CONFLICT(site_id,start_date) DO UPDATE SET end_date=GREATEST(survey.end_date,EXCLUDED.end_date) RETURNING id`, sub.Event.SiteID, sub.Event.SurveyDate).Scan(&survey); e != nil {
			return e
		}
		tm := strings.ReplaceAll(strings.TrimSpace(sub.Event.EventTime), "-", ":")
		if tm == "" {
			tm = "na"
		}
		sub.Event.EventTime = tm
		if _, e = db.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, fmt.Sprintf("%d:%s:%g", sub.Event.SiteID, sub.Event.SurveyDate, sub.Event.DepthM)); e != nil {
			return e
		}

		if sub.EventDBID != nil {
			if a == nil {
				return fmt.Errorf("%w: 加入既有場次需驗證活動代碼", service.ErrValidation)
			}
			var existingSite int
			var existingActivity *int
			var sameTank bool
			if e = db.QueryRow(ctx, `SELECT e.id,e.event_id,s.site_id,e.activity_id,e.survey_id,(e.survey_date=$2::date AND COALESCE(NULLIF(replace(btrim(e.event_time),'-',':'),''),'na')=$3 AND e.depth_m=$4) FROM event e JOIN survey s ON s.id=e.survey_id WHERE e.id=$1 FOR UPDATE OF e`, *sub.EventDBID, sub.Event.SurveyDate, tm, sub.Event.DepthM).Scan(&id, &eventID, &existingSite, &existingActivity, &survey, &sameTank); e != nil {
				return translateError(e)
			}
			if !sameTank || existingSite != sub.Event.SiteID || existingActivity == nil || *existingActivity != a.ActivityID {
				return fmt.Errorf("%w: 場次不屬於此活動或樣點", service.ErrValidation)
			}
		} else {
			var matches int
			if e = db.QueryRow(ctx, `SELECT count(*) FROM event e JOIN survey s ON s.id=e.survey_id WHERE s.site_id=$1 AND e.survey_date=$2 AND COALESCE(NULLIF(replace(btrim(e.event_time),'-',':'),''),'na')=$3 AND e.depth_m=$4`, sub.Event.SiteID, sub.Event.SurveyDate, tm, sub.Event.DepthM).Scan(&matches); e != nil {
				return e
			}
			if matches > 1 {
				return fmt.Errorf("%w: 此氣瓶已有重複場次，請由管理員核對歸屬", service.ErrConflict)
			}
			e = db.QueryRow(ctx, `SELECT e.id,e.event_id,e.survey_id FROM event e JOIN survey s ON s.id=e.survey_id WHERE s.site_id=$1 AND e.survey_date=$2 AND COALESCE(NULLIF(replace(btrim(e.event_time),'-',':'),''),'na')=$3 AND e.depth_m=$4 FOR UPDATE OF e`, sub.Event.SiteID, sub.Event.SurveyDate, tm, sub.Event.DepthM).Scan(&id, &eventID, &survey)
			if e != nil && translateError(e) != service.ErrNotFound {
				return e
			}
			if id == 0 {
				createdEvent = true
				eventID, e = service.ReefEventID(siteCode, sub.Event.SurveyDate, tm, sub.Event.DepthM)
				if e != nil {
					return e
				}
				if e = db.QueryRow(ctx, `INSERT INTO event(survey_id,event_id,survey_date,event_time,depth_m,cwa_station_id) VALUES($1,$2,$3,$4,$5,COALESCE($6,(SELECT cwa_station_id FROM site WHERE id=$7))) RETURNING id,event_id`, survey, eventID, sub.Event.SurveyDate, tm, sub.Event.DepthM, sub.Event.CWAStationID, sub.Event.SiteID).Scan(&id, &eventID); e != nil {
					return translateError(e)
				}
			}
		}

		var archived bool
		if e = db.QueryRow(ctx, `SELECT publication_status='archived' FROM event WHERE id=$1`, id).Scan(&archived); e != nil {
			return e
		}
		if archived {
			return fmt.Errorf("%w: 此氣瓶已封存，不能接續投稿", service.ErrConflict)
		}

		if sub.EntryMetadata.SiteSnapshot == nil {
			var stored []byte
			if e = db.QueryRow(ctx, `SELECT site_snapshot FROM event WHERE id=$1`, id).Scan(&stored); e != nil {
				return e
			}
			// An existing observation never inherits today's edited site defaults.
			if len(stored) > 0 {
				defaults = stored
			} else {
				var hasSource bool
				if e = db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM event_submission WHERE event_id=$1) OR EXISTS(SELECT 1 FROM transect WHERE event_id=$2)`, id, eventID).Scan(&hasSource); e != nil {
					return e
				}
				if hasSource {
					defaults = nil
				}
			}
			if len(defaults) > 0 {
				var snapshot service.SiteDefaults
				if e = json.Unmarshal(defaults, &snapshot); e != nil {
					return e
				}
				sub.EntryMetadata.SiteSnapshot = &snapshot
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
		if _, e = db.Exec(ctx, `INSERT INTO event_submission(event_id,generation,source_kind,payload,source_snapshot) SELECT id,submission_generation,'published_base',reef_submission_from_event(id),reef_submission_source_snapshot(id) FROM event WHERE id=$1 AND publication_status='published' AND NOT EXISTS(SELECT 1 FROM event_submission WHERE event_id=$1 AND generation=event.submission_generation)`, id); e != nil {
			return e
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
		if e = db.QueryRow(ctx, `INSERT INTO event_submission(event_id,submitted_by,recorder_names,payload,generation) SELECT $1,$2,$3,$4,submission_generation FROM event WHERE id=$1 RETURNING id`, id, actorID, names, raw).Scan(&sid); e != nil {
			return e
		}
		if e = invalidateWorkingResult(ctx, db, id); e != nil {
			return e
		}
		if createdEvent {
			if _, e = db.Exec(ctx, `INSERT INTO reef_event_identity_review(event_id,candidate_event_id)
 SELECT $1,e.id FROM event e JOIN survey v ON v.id=e.survey_id
 WHERE e.id<>$1 AND v.site_id=$2 AND e.survey_date=$3 AND e.depth_m=$4
 AND e.publication_status<>'archived' AND e.activity_id IS NOT DISTINCT FROM (SELECT activity_id FROM event WHERE id=$1)
 ON CONFLICT DO NOTHING`, id, sub.Event.SiteID, sub.Event.SurveyDate, sub.Event.DepthM); e != nil {
				return e
			}
		}
		var identityPending bool
		if e = db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM reef_event_identity_review WHERE (event_id=$1 OR candidate_event_id=$1) AND status='pending')`, id).Scan(&identityPending); e != nil {
			return e
		}
		if identityPending {
			result.Status = "identity_review"
		} else if e = autoMergeEvent(ctx, db, id); e != nil {
			return e
		}
		var publication, reviewStatus string
		if e = db.QueryRow(ctx, `SELECT publication_status,review_status FROM event WHERE id=$1`, id).Scan(&publication, &reviewStatus); e != nil {
			return e
		}

		identityStatus := result.Status
		result = service.ReefCheckSubmissionResult{SubmissionID: sid, EventDBID: id, EventID: eventID, SurveyDBID: survey, Status: "saved", ReviewStatus: reviewStatus, PublicationStatus: publication, ReceiptID: fmt.Sprintf("RC-S-%d", sid), SiteNameZH: name, SiteNameEN: english, SurveyDate: sub.Event.SurveyDate, EventTime: tm, DepthM: sub.Event.DepthM, SavedAt: time.Now().UTC().Format(time.RFC3339)}
		if identityStatus != "" {
			result.Status = identityStatus
		}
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
	out.IdentityCandidates, err = jsonRows[service.EventIdentityCandidate](ctx, r.db, `SELECT jsonb_build_object('id',x.id,'event_id',x.event_id,'event_time',x.event_time,'publication_status',x.publication_status)
 FROM reef_event_identity_review c JOIN event x ON x.id=CASE WHEN c.event_id=$1 THEN c.candidate_event_id ELSE c.event_id END
 WHERE (c.event_id=$1 OR c.candidate_event_id=$1) AND c.status='pending' ORDER BY x.id`, id)
	if err != nil {
		return
	}
	out.Submissions, err = jsonRows[service.EventSubmission](ctx, r.db, `SELECT (to_jsonb(s)-'source_snapshot')||jsonb_build_object('created_at',s.created_at::text) FROM event_submission s WHERE event_id=$1 AND generation=(SELECT submission_generation FROM event WHERE id=$1) AND NOT EXISTS(SELECT 1 FROM event_submission n WHERE n.supersedes_id=s.id) ORDER BY id`, id)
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
	out.Fields = eventSiteFields(out.Fields, out.Event)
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
	out.History, err = jsonRows[json.RawMessage](ctx, r.db, `SELECT data FROM (
 SELECT a.created_at,jsonb_build_object('id',a.id,'action',a.action,'actor_name',u.name,'created_at',a.created_at,'submission_ids',a.submission_ids,'resolutions',a.resolutions,'result',a.result) data FROM event_merge_audit a JOIN users u ON u.id=a.actor_id WHERE event_id=$1
 UNION ALL SELECT x.created_at,jsonb_build_object('id',x.id,'action',CASE WHEN x.supersedes_id IS NULL THEN 'submit' ELSE 'edit' END,'actor_name',COALESCE(u.name,array_to_string(x.recorder_names,'、'),'未記錄'),'created_at',x.created_at,'submission_ids',jsonb_build_array(x.id),'supersedes_id',x.supersedes_id,'result',x.payload) FROM event_submission x LEFT JOIN users u ON u.id=x.submitted_by WHERE event_id=$1
 ) history ORDER BY created_at DESC`, id)
	if err != nil {
		return
	}
	if out.Event.HasWorkingResult {
		err = r.db.QueryRow(ctx, `SELECT payload FROM event_working_result WHERE event_id=$1 AND generation=$2`, id, out.Event.SubmissionGeneration).Scan(&out.Candidate)
		if err != nil {
			return
		}
		out.CandidateFields, err = service.MergeFields([]service.EventSubmission{{ID: 0, Payload: out.Candidate}})
		out.CandidateFields = eventSiteFields(out.CandidateFields, out.Event)
		if err != nil {
			return
		}
	}

	var version string
	err = r.db.QueryRow(ctx, `SELECT updated_at::text||':'||review_version::text FROM event WHERE id=$1`, id).Scan(&version)
	b, _ := json.Marshal(out.Submissions)
	out.Version = fmt.Sprintf("%x", sha256.Sum256(append([]byte(version), b...)))
	return
}

// Site names describe the event's related site, not diver observations. Keep the
// immutable source payloads intact, but use the current site in review/results.
func eventSiteFields(fields []service.MergeField, event service.ReefDataEvent) []service.MergeField {
	names := map[string]string{"/event/site_name_zh": event.SiteName, "/event/site_name_en__lookup": event.SiteEnglish}
	for i := range fields {
		if name, ok := names[fields[i].Path]; ok {
			fields[i].Conflict = false
			for j := range fields[i].Choices {
				fields[i].Choices[j].Value = name
			}
			delete(names, fields[i].Path)
		}
	}
	// Sources may omit both lookup names altogether.
	for _, path := range []string{"/event/site_name_zh", "/event/site_name_en__lookup"} {
		if name, ok := names[path]; ok {
			fields = append(fields, service.MergeField{Path: path, Choices: []service.MergeChoice{{SubmissionID: 0, Value: name}}})
		}
	}
	return fields
}
