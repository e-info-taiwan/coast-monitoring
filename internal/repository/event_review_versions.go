package repository

import (
	"coast-monitoring/internal/policy"
	"coast-monitoring/internal/service"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
)

func invalidateWorkingResult(ctx context.Context, db DBTX, id int) error {
	if _, err := db.Exec(ctx, `DELETE FROM event_working_result WHERE event_id=$1`, id); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `UPDATE event SET review_version=review_version+1 WHERE id=$1`, id)
	return err
}
func (r ReefDataRepository) StartEventEdit(ctx context.Context, id int, version string, actor policy.User) (sid int64, err error) {
	if !policy.CanUseAdminAPI(actor) {
		return 0, service.ErrForbidden
	}
	err = reefTransaction(ctx, r.db, func(db DBTX) error {
		if e := requireCurrentReviewer(ctx, db, actor); e != nil {
			return e
		}
		var locked int
		if e := db.QueryRow(ctx, `SELECT id FROM event WHERE id=$1 FOR UPDATE`, id).Scan(&locked); e != nil {
			return translateError(e)
		}
		repo := ReefDataRepository{db: mergeDB{db}}
		review, e := repo.MergeReview(ctx, id)
		if e != nil {
			return e
		}
		if review.Version != version {
			return service.ErrConflict
		}
		// Edit the one source directly; revisions preserve its original evidence.
		if len(review.Submissions) == 1 {
			sid = review.Submissions[0].ID
			return nil
		}
		// Resume the current working source rather than duplicating it on every click.
		for _, s := range review.Submissions {
			if s.SourceKind == "migrated_draft" || s.SubmittedBy != nil && *s.SubmittedBy == actor.ID.String() {
				sid = s.ID
				return nil
			}
		}
		if len(review.Submissions) > 1 {
			return fmt.Errorf("%w: 請選擇要修改的來源草稿", service.ErrConflict)
		}
		if e = db.QueryRow(ctx, `INSERT INTO event_submission(event_id,generation,source_kind,submitted_by,payload,source_snapshot,recorder_names)
   SELECT e.id,e.submission_generation,CASE WHEN e.publication_status='published' THEN 'published_edit' ELSE 'admin_edit' END,$2,reef_submission_from_event(e.id),reef_submission_source_snapshot(e.id),
   COALESCE((SELECT array_agg(DISTINCT COALESCE(NULLIF(d.name_zh,''),d.name_en)) FROM transect t JOIN transect_participant tp ON tp.transect_id=t.id JOIN diver d ON d.id=tp.diver_id WHERE t.event_id=e.event_id),'{}'::text[])
   FROM event e WHERE e.id=$1 RETURNING id`, id, actor.ID).Scan(&sid); e != nil {
			return e
		}
		if e := invalidateWorkingResult(ctx, db, id); e != nil {
			return e
		}
		return autoMergeEvent(ctx, db, id)
	})
	return
}
func (r ReefDataRepository) EditEventSubmission(ctx context.Context, id int, sid int64, in service.EventSubmissionEdit, actor policy.User) error {
	if !policy.CanUseAdminAPI(actor) {
		return service.ErrForbidden
	}
	return reefTransaction(ctx, r.db, func(db DBTX) error {
		if e := requireCurrentReviewer(ctx, db, actor); e != nil {
			return e
		}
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
		var source *service.EventSubmission
		for i := range review.Submissions {
			if review.Submissions[i].ID == sid {
				source = &review.Submissions[i]
				break
			}
		}
		if source == nil {
			return service.ErrNotFound
		}
		// Preserve original submissions as evidence. An edit supersedes a source within this generation.
		fields, err := service.MergeFields([]service.EventSubmission{*source})
		if err != nil {
			return err
		}
		for path := range in.Resolutions {
			if strings.HasPrefix(path, "/entry_metadata/air_temperature_reference") || path == "/entry_metadata/air_temperature_source" {
				return fmt.Errorf("%w: 氣溫來源由系統保存，請修改氣溫數值", service.ErrValidation)
			}
			if strings.HasPrefix(path, "/handboard_photos/") || path == "/format" || path == "/event/site_id" || path == "/event/survey_date" || path == "/event/site_name_zh" || path == "/event/site_name_en__lookup" {
				return fmt.Errorf("%w: 無法修改場次歸屬或來源格式", service.ErrValidation)
			}
		}
		sub, err := service.ResolveMerge(fields, in.Resolutions)
		if err != nil {
			return err
		}
		if _, changed := in.Resolutions["/entry_metadata/air_temperature_c"]; changed {
			sub.EntryMetadata.SetManualAirTemperature()
		}
		if err = resolveAirSource(ctx, db, &sub.EntryMetadata, sub.Event.SiteID, sub.Event.SurveyDate, sub.Event.EventTime); err != nil {
			return err
		}
		sub.Event.SiteNameZH = review.Event.SiteName
		sub.Event.SiteNameENLookup = review.Event.SiteEnglish
		sub.ActivityCode = ""
		raw, err := json.Marshal(sub)
		if err != nil {
			return err
		}
		if sub.Event.SiteID != review.Event.SiteID || sub.Event.SurveyDate != review.Event.SurveyDate {
			return service.ErrValidation
		}
		names := []string{}
		for _, t := range sub.Transects {
			names = append(names, t.Recorders...)
		}
		var replacement int64
		if err = db.QueryRow(ctx, `INSERT INTO event_submission(event_id,generation,source_kind,submitted_by,payload,recorder_names,source_snapshot,supersedes_id) VALUES($1,$2,'admin_edit',$3,$4,$5,(SELECT source_snapshot FROM event_submission WHERE id=$6),$6) RETURNING id`, id, review.Event.SubmissionGeneration, actor.ID, raw, names, sid).Scan(&replacement); err != nil {
			return err
		}
		if e := invalidateWorkingResult(ctx, db, id); e != nil {
			return e
		}
		return autoMergeEvent(ctx, db, id)
	})
}

// Run the existing relational writer inside a rolled-back savepoint for complete validation.
// Nothing from a merge or a confirmation becomes visible to public readers.
func validateWorkingPayload(ctx context.Context, db DBTX, id int, sub service.ReefCheckSurveySubmission, actor policy.User) error {
	starter, ok := db.(txStarter)
	if !ok {
		return fmt.Errorf("review requires a database transaction")
	}
	tx, err := starter.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	return applyWorkingPayload(ctx, tx, id, sub, actor)
}
func applyWorkingPayload(ctx context.Context, db DBTX, id int, sub service.ReefCheckSurveySubmission, actor policy.User) error {
	sub.ActivityCode = "reviewed"
	var oldGate *string
	if err := db.QueryRow(ctx, `SELECT current_setting('coast.publish_event',true)`).Scan(&oldGate); err != nil {
		return err
	}
	defer func() {
		previous := ""
		if oldGate != nil {
			previous = *oldGate
		}
		_, _ = db.Exec(context.WithoutCancel(ctx), `SELECT set_config('coast.publish_event',$1,true)`, previous)
	}()
	if _, err := db.Exec(ctx, `SELECT set_config('coast.publish_event',$1,true)`, fmt.Sprint(id)); err != nil {
		return err
	}
	var key string
	if err := db.QueryRow(ctx, `SELECT event_id FROM event WHERE id=$1 FOR UPDATE`, id).Scan(&key); err != nil {
		return translateError(err)
	}
	// Preserve original observer links and temperature provenance when the values were not edited.
	type rosterRow struct {
		Method  string  `json:"method"`
		DiverID int     `json:"diver_id"`
		Role    string  `json:"role"`
		UserID  *string `json:"user_id"`
	}
	roster, err := jsonRows[rosterRow](ctx, db, `SELECT jsonb_build_object('method',t.method,'diver_id',p.diver_id,'role',p.role,'user_id',p.user_id) FROM transect t JOIN transect_participant p ON p.transect_id=t.id WHERE t.event_id=$1`, key)
	if err != nil {
		return err
	}
	var temperature eventTemperature
	var station *string
	var oldTime string
	if err = db.QueryRow(ctx, `SELECT sea_temp_c,sea_temp_source,sea_temp_observed_at,sea_temp_fetched_at,cwa_station_id,event_time FROM event WHERE id=$1`, id).Scan(&temperature.Value, &temperature.Source, &temperature.ObservedAt, &temperature.FetchedAt, &station, &oldTime); err != nil {
		return err
	}
	desiredStation := sub.Event.CWAStationID
	if desiredStation == nil {
		desiredStation = station
	}
	var manual *float64
	for _, t := range sub.Transects {
		if t.WaterTempC != nil {
			manual = t.WaterTempC
			break
		}
	}
	if !reflect.DeepEqual(manual, temperature.Value) || !reflect.DeepEqual(desiredStation, station) || oldTime != sub.Event.EventTime {
		temperature, err = resolveEventTemperature(ctx, db, desiredStation, sub.Event.SurveyDate, sub.Event.EventTime, manual, "")
		if err != nil {
			return err
		}
	}

	if _, err := db.Exec(ctx, `UPDATE event SET event_time=$2,depth_m=$3 WHERE id=$1`, id, sub.Event.EventTime, sub.Event.DepthM); err != nil {
		return translateError(err)
	}
	incidental, err := jsonRows[json.RawMessage](ctx, db, `SELECT to_jsonb(x)||jsonb_build_object('method',t.method) FROM transect t JOIN incidental_sighting x ON x.transect_id=t.id WHERE t.event_id=$1`, key)
	if err != nil {
		return err
	}

	if _, err := db.Exec(ctx, `DELETE FROM transect WHERE event_id=$1`, key); err != nil {
		return err
	}
	if _, err := (ReefDataRepository{db: mergeDB{db}}).materializeSurvey(ctx, sub, &actor, id); err != nil {
		return err
	}
	for _, t := range sub.Transects {
		rkc, other := sub.RKCNote, sub.OtherDamageNote
		if t.RKCNote != nil {
			rkc = *t.RKCNote
		}
		if t.OtherDamageNote != nil {
			other = *t.OtherDamageNote
		}
		if _, err := db.Exec(ctx, `UPDATE transect SET coral_morphology=NULLIF($3,''),rkc_bleaching_note=NULLIF($4,''),other_damage_note=NULLIF($5,'') WHERE event_id=$1 AND method::text=$2`, key, t.Method, t.CoralMorphology, rkc, other); err != nil {
			return err
		}
	}
	for _, row := range incidental {
		if _, err := db.Exec(ctx, `INSERT INTO incidental_sighting(transect_id,observation_scope,segment,taxon_id,count,raw_text,source_file,source_sheet,source_cell) SELECT t.id,x.observation_scope,x.segment,x.taxon_id,x.count,x.raw_text,x.source_file,x.source_sheet,x.source_cell FROM jsonb_populate_record(NULL::incidental_sighting,$2::jsonb) x JOIN transect t ON t.event_id=$1 AND t.method::text=$2::jsonb->>'method'`, key, row); err != nil {
			return err
		}
	}

	for _, old := range roster {
		if _, err := db.Exec(ctx, `UPDATE transect_participant p SET user_id=$5::uuid FROM transect t WHERE p.transect_id=t.id AND t.event_id=$1 AND t.method::text=$2 AND p.diver_id=$3 AND p.role::text=$4`, key, old.Method, old.DiverID, old.Role, old.UserID); err != nil {
			return err
		}
	}
	if _, err := db.Exec(ctx, `UPDATE event SET sea_temp_c=$2,sea_temp_source=$3,sea_temp_observed_at=$4,sea_temp_fetched_at=$5,cwa_station_id=NULLIF($6,'') WHERE id=$1`, id, temperature.Value, temperature.Source, temperature.ObservedAt, temperature.FetchedAt, desiredStation); err != nil {
		return err
	}

	m := sub.EntryMetadata
	if err := resolveAirSource(ctx, db, &m, sub.Event.SiteID, sub.Event.SurveyDate, sub.Event.EventTime); err != nil {
		return err
	}
	sub.EntryMetadata = m
	if err := saveEntryMetadata(ctx, db, id, nil, m); err != nil {
		return err
	}
	// Retain original handboard tokens and the historical unit of each observation.
	for _, p := range sub.SubstratePoints {
		if _, err := db.Exec(ctx, `UPDATE substrate_point p SET raw_input_code=$4 FROM transect t WHERE p.transect_id=t.id AND t.event_id=$1 AND p.position_m=$2 AND p.substrate_layer=$3::substrate_layer`, key, p.PositionM, p.SubstrateLayer, p.RawInputCode); err != nil {
			return err
		}
	}
	for _, o := range sub.ImpactObservations {
		if _, err := db.Exec(ctx, `UPDATE impact_observation b SET source_unit=$5 FROM transect t,impact_type x WHERE b.transect_id=t.id AND t.event_id=$1 AND b.impact_type_id=x.id AND x.impact_group::text=$2 AND x.name_en=$3 AND b.segment=$4`, key, o.ImpactGroup, o.ImpactNameENLookup, o.Segment, o.SourceUnit); err != nil {
			return err
		}
	}
	sub.ActivityCode = ""
	raw, _ := json.Marshal(sub)
	_, err = db.Exec(ctx, `UPDATE event SET submission_snapshot=$2 WHERE id=$1`, id, raw)
	return err
}
func (r ReefDataRepository) MergeEvent(ctx context.Context, id int, in service.EventMergeInput, actor policy.User) error {
	if !policy.CanUseAdminAPI(actor) {
		return service.ErrForbidden
	}
	return reefTransaction(ctx, r.db, func(db DBTX) error {
		if e := requireCurrentReviewer(ctx, db, actor); e != nil {
			return e
		}
		var locked int
		if err := db.QueryRow(ctx, `SELECT id FROM event WHERE id=$1 FOR UPDATE`, id).Scan(&locked); err != nil {
			return translateError(err)
		}
		review, err := (ReefDataRepository{db: mergeDB{db}}).MergeReview(ctx, id)
		if err != nil {
			return err
		}
		if in.Version != review.Version {
			return service.ErrConflict
		}
		if len(review.Submissions) == 0 {
			return fmt.Errorf("%w: 尚無提交紀錄", service.ErrValidation)
		}
		for path := range in.Resolutions {
			if strings.HasPrefix(path, "/handboard_photos/") {
				return fmt.Errorf("%w: 手板照片需保留原始上傳關聯", service.ErrValidation)
			}
		}
		sub, err := service.ResolveMerge(review.Fields, in.Resolutions)
		if err != nil {
			return err
		}
		// A custom measurement must not inherit an automatic source belonging
		// to a different value. Selecting an existing value retains its evidence.
		if _, changed := in.Resolutions["/entry_metadata/air_temperature_c"]; changed {
			ref := sub.EntryMetadata.AirTemperatureReference
			if ref == nil || sub.EntryMetadata.AirTemperature == nil || ref.Temperature != *sub.EntryMetadata.AirTemperature {
				sub.EntryMetadata.SetManualAirTemperature()
			}
		}
		if err = resolveAirSource(ctx, db, &sub.EntryMetadata, sub.Event.SiteID, sub.Event.SurveyDate, sub.Event.EventTime); err != nil {
			return err
		}
		sub.Event.SiteNameZH = review.Event.SiteName
		sub.Event.SiteNameENLookup = review.Event.SiteEnglish
		if sub.Event.SiteID != review.Event.SiteID || sub.Event.SurveyDate != review.Event.SurveyDate {
			return fmt.Errorf("%w: 請先核對場次歸屬", service.ErrValidation)
		}
		if err = validateWorkingPayload(ctx, db, id, sub, actor); err != nil {
			return err
		}
		sub.ActivityCode = ""
		raw, _ := json.Marshal(sub)
		res, _ := json.Marshal(in.Resolutions)
		ids := []int64{}
		for _, s := range review.Submissions {
			ids = append(ids, s.ID)
		}
		if _, err = db.Exec(ctx, `INSERT INTO event_working_result(event_id,generation,payload,base_updated_at,submission_ids) SELECT id,submission_generation,$2,updated_at,$3 FROM event WHERE id=$1 ON CONFLICT(event_id) DO UPDATE SET generation=EXCLUDED.generation,payload=EXCLUDED.payload,base_updated_at=EXCLUDED.base_updated_at,submission_ids=EXCLUDED.submission_ids,updated_at=clock_timestamp()`, id, raw, ids); err != nil {
			return err
		}
		if _, err = db.Exec(ctx, `UPDATE event SET review_status=CASE WHEN review_status='pending' THEN 'merged' ELSE review_status END,merged_by=COALESCE(merged_by,$2),merged_at=COALESCE(merged_at,clock_timestamp()),review_version=review_version+1 WHERE id=$1`, id, actor.ID); err != nil {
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
		if e := requireCurrentReviewer(ctx, db, actor); e != nil {
			return e
		}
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
		if len(review.Candidate) == 0 {
			return service.ErrConflict
		}
		var sub service.ReefCheckSurveySubmission
		if err = json.Unmarshal(review.Candidate, &sub); err != nil {
			return err
		}
		if err = validateWorkingPayload(ctx, db, id, sub, actor); err != nil {
			return err
		}
		if _, err = db.Exec(ctx, `UPDATE event SET review_status='confirmed',confirmed_by=$2,confirmed_at=clock_timestamp(),review_version=review_version+1 WHERE id=$1`, id, actor.ID); err != nil {
			return err
		}
		_, err = db.Exec(ctx, `INSERT INTO event_merge_audit(event_id,actor_id,action,submission_ids,result) SELECT $1,$2,'confirm',submission_ids,payload FROM event_working_result WHERE event_id=$1`, id, actor.ID)
		return err
	})
}

// All old observation mutation endpoints reject public events; edits must use submissions.
func (r ReefDataRepository) requireUnpublishedTransect(ctx context.Context, tid int) error {
	var published bool
	if err := r.db.QueryRow(ctx, `SELECT e.publication_status='published' OR EXISTS(SELECT 1 FROM event_submission x WHERE x.event_id=e.id AND x.generation=e.submission_generation) FROM event e JOIN transect t ON t.event_id=e.event_id WHERE t.id=$1 FOR UPDATE OF e`, tid).Scan(&published); err != nil {
		return translateError(err)
	}
	if published {
		return fmt.Errorf("%w: 請從調查管理建立修改草稿，審核後再發布", service.ErrConflict)
	}
	return nil
}

// Bind publication to the exact reviewed snapshot shown to the administrator.
func (r ReefDataRepository) SetReviewedPublication(ctx context.Context, id int, status, actor, version string) error {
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
		if version == "" || version != review.Version {
			return fmt.Errorf("%w: 審核內容已更新，請重新載入後再發布", service.ErrConflict)
		}
		return repo.SetPublication(ctx, id, status, actor)
	})
}

// Automatically prepare the union of compatible source records. This never counts
// as either staff review and never writes to the currently published observations.
func autoMergeEvent(ctx context.Context, db DBTX, id int) error {
	review, err := (ReefDataRepository{db: mergeDB{db}}).MergeReview(ctx, id)
	if err != nil {
		return err
	}
	if len(review.Submissions) == 0 {
		return nil
	}
	sub, err := service.ResolveMerge(review.Fields, nil)
	if errors.Is(err, service.ErrValidation) {
		return nil
	} // Conflicts/incomplete drafts remain available for staff editing.
	if err != nil {
		return err
	}
	sub.ActivityCode = ""
	raw, err := json.Marshal(sub)
	if err != nil {
		return err
	}
	ids := []int64{}
	for _, s := range review.Submissions {
		ids = append(ids, s.ID)
	}
	_, err = db.Exec(ctx, `INSERT INTO event_working_result(event_id,generation,payload,base_updated_at,submission_ids) SELECT id,submission_generation,$2,updated_at,$3 FROM event WHERE id=$1 ON CONFLICT(event_id) DO UPDATE SET generation=EXCLUDED.generation,payload=EXCLUDED.payload,base_updated_at=EXCLUDED.base_updated_at,submission_ids=EXCLUDED.submission_ids,updated_at=clock_timestamp()`, id, raw, ids)
	return err
}

func requireCurrentReviewer(ctx context.Context, db DBTX, actor policy.User) error {
	if !policy.CanUseAdminAPI(actor) {
		return service.ErrForbidden
	}
	var allowed bool
	if err := db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE id=$1 AND role='admin' AND status='active')`, actor.ID).Scan(&allowed); err != nil {
		return err
	}
	if !allowed {
		return service.ErrForbidden
	}
	return nil
}
