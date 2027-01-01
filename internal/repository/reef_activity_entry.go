package repository

import (
	"context"
	"encoding/json"
	"strings"

	"coast-monitoring/internal/service"
)

// VerifyActivityEntry uses the activity code as a read capability. The code is
// revalidated on every refresh, and submission still checks scope in its own transaction.
func (r ReefDataRepository) VerifyActivityEntry(ctx context.Context, code string) (out service.ReefActivityEntry, err error) {
	out.Events = []service.ReefActivityEntryEvent{}
	err = reefTransaction(ctx, r.db, func(db DBTX) error {
		if _, e := db.Exec(ctx, `SELECT id FROM reef_check_activity WHERE code_hash=$1 FOR SHARE`, activityHash(code)); e != nil {
			return e
		}
		a, e := (ReefDataRepository{db: db}).VerifyActivity(ctx, code)
		if e != nil {
			return e
		}
		a.Code = ""
		out.ReefCheckActivity = a
		rows, e := db.Query(ctx, `SELECT e.id,e.event_id,s.id,s.name_zh,COALESCE(s.name_en,''),e.survey_date::text,
 COALESCE(NULLIF(replace(btrim(e.event_time),'-',':'),''),'na'),e.depth_m::float8,e.publication_status,e.review_status,
 EXISTS(SELECT 1 FROM reef_event_identity_review x WHERE (x.event_id=e.id OR x.candidate_event_id=e.id) AND x.status='pending'),
 COALESCE((SELECT jsonb_agg(jsonb_build_object('id',x.id,'payload',x.payload) ORDER BY x.id)
 FROM event_submission x WHERE x.event_id=e.id AND x.generation=e.submission_generation
 AND NOT EXISTS(SELECT 1 FROM event_submission n WHERE n.supersedes_id=x.id)),
 jsonb_build_array(jsonb_build_object('id',0,'payload',reef_submission_from_event(e.id))))
 FROM event e JOIN survey v ON v.id=e.survey_id JOIN site s ON s.id=v.site_id
 JOIN reef_check_activity_site scope ON scope.site_id=s.id AND scope.activity_id=$1
 WHERE e.activity_id=$2 AND e.publication_status<>'archived' AND s.is_active
 AND e.survey_date BETWEEN $3::date AND $4::date
 ORDER BY e.survey_date DESC,e.event_time,e.depth_m,e.id`, a.ID, a.ActivityID, a.StartDate, a.EndDate)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			var event service.ReefActivityEntryEvent
			var raw []byte
			if e = rows.Scan(&event.EventDBID, &event.EventID, &event.SiteID, &event.SiteNameZH, &event.SiteNameEN, &event.SurveyDate, &event.EventTime, &event.DepthM, &event.Publication, &event.ReviewStatus, &event.IdentityPending, &raw); e != nil {
				return e
			}
			var sources []service.EventSubmission
			if e = json.Unmarshal(raw, &sources); e != nil {
				return e
			}
			if e = summarizeEntrySources(&event, sources); e != nil {
				return e
			}
			out.Events = append(out.Events, event)
		}
		return rows.Err()
	})
	return out, translateError(err)
}

func summarizeEntrySources(event *service.ReefActivityEntryEvent, sources []service.EventSubmission) error {
	methods := []string{"line", "belt_fish", "belt_invert"}
	event.Methods = map[string]service.ReefActivityMethodState{}
	event.SubmittedMethods, event.RemainingMethods = []string{}, []string{}
	for _, method := range methods {
		event.Methods[method] = service.ReefActivityMethodState{Status: "not_submitted", Recorders: []string{}, TeamLeaders: []string{}, TeamScientists: []string{}}
	}
	add := func(list []string, values ...string) []string {
		for _, value := range values {
			value = strings.TrimSpace(value)
			if value == "" {
				continue
			}
			found := false
			for _, old := range list {
				if value == old {
					found = true
					break
				}
			}
			if !found {
				list = append(list, value)
			}
		}
		return list
	}
	conditionsConflicted := map[string]bool{}
	common := func(key string, dest **float64, value *float64) {
		if value == nil || conditionsConflicted[key] {
			return
		}
		if *dest != nil && **dest != *value {
			*dest = nil
			conditionsConflicted[key] = true
			event.HasConflicts = true
			return
		}
		v := *value
		*dest = &v
	}
	for _, source := range sources {
		var payload service.ReefCheckSurveySubmission
		if err := json.Unmarshal(source.Payload, &payload); err != nil {
			return err
		}
		if event.EntryMetadata == nil {
			m := payload.EntryMetadata
			event.EntryMetadata = &m
		}
		seen := map[string]bool{}
		for _, t := range payload.Transects {
			common("water", &event.WaterTempC, t.WaterTempC)
			min, max := t.VisibilityMinM, t.VisibilityMaxM
			if min == nil {
				min = t.VisibilityM
			}
			if max == nil {
				max = t.VisibilityM
			}
			common("visibility_min", &event.VisibilityMinM, min)
			common("visibility_max", &event.VisibilityMaxM, max)
			m, ok := event.Methods[t.Method]
			if !ok || seen[t.Method] {
				continue
			}
			seen[t.Method] = true
			m.Status, m.Submitted = "submitted", true
			if source.ID > 0 {
				m.SubmissionCount++
			}
			m.Recorders = add(m.Recorders, t.Recorders...)
			m.TeamLeaders = add(m.TeamLeaders, t.TeamLeader)
			m.TeamScientists = add(m.TeamScientists, t.TeamScientist)
			event.Methods[t.Method] = m
		}
	}
	fields, err := service.MergeFields(sources)
	if err != nil {
		return err
	}
	for _, f := range fields {
		if f.Conflict && !strings.HasSuffix(f.Path, "/recorders") {
			event.HasConflicts = true
			if strings.HasPrefix(f.Path, "/entry_metadata/") {
				event.EntryMetadata = nil
			}
		}
	}
	for _, method := range methods {
		if event.Methods[method].Submitted {
			event.SubmittedMethods = append(event.SubmittedMethods, method)
		} else {
			event.RemainingMethods = append(event.RemainingMethods, method)
		}
	}
	event.CanContinue = len(event.RemainingMethods) > 0
	return nil
}
