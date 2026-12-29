package repository

import (
	"coast-monitoring/internal/service"
	"context"
	"fmt"
)

func (r ReefDataRepository) ResolveEventIdentity(ctx context.Context, id, target int, version, actor string) error {
	if id <= 0 || target < 0 || target == id {
		return service.ErrValidation
	}
	return reefTransaction(ctx, r.db, func(db DBTX) error {
		// Serialize against normal submissions and lock both event records in order.
		var site int
		var date string
		var depth float64
		if err := db.QueryRow(ctx, `SELECT v.site_id,e.survey_date::text,e.depth_m::float8 FROM event e JOIN survey v ON v.id=e.survey_id WHERE e.id=$1`, id).Scan(&site, &date, &depth); err != nil {
			return translateError(err)
		}
		if _, err := db.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, fmt.Sprintf("%d:%s:%g", site, date, depth)); err != nil {
			return err
		}
		if _, err := db.Exec(ctx, `SELECT id FROM event WHERE id=ANY($1::int[]) ORDER BY id FOR UPDATE`, []int{id, target}); err != nil {
			return err
		}
		review, err := (ReefDataRepository{db: db}).MergeReview(ctx, id)
		if err != nil {
			return err
		}
		if review.Version != version {
			return service.ErrConflict
		}
		status := review.Event.PublicationStatus
		if target == 0 {
			tag, err := db.Exec(ctx, `UPDATE reef_event_identity_review SET status='separate',resolved_by=$2::uuid,resolved_at=clock_timestamp() WHERE (event_id=$1 OR candidate_event_id=$1) AND status='pending'`, id, actor)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return service.ErrConflict
			}
		} else {
			if status != "draft" {
				return fmt.Errorf("%w: 僅未發布投稿可移至另一支氣瓶", service.ErrValidation)
			}
			var valid bool
			if err := db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM reef_event_identity_review WHERE ((event_id=$1 AND candidate_event_id=$2) OR (event_id=$2 AND candidate_event_id=$1)) AND status='pending')`, id, target).Scan(&valid); err != nil {
				return err
			}
			if !valid {
				return service.ErrInvalidReference
			}
			// A candidate may have been edited or archived since it was suggested.
			// Recheck its scope while both records are locked.
			if err := db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM event source
 JOIN survey sv ON sv.id=source.survey_id
 JOIN event target ON target.id=$2 JOIN survey tv ON tv.id=target.survey_id
 WHERE source.id=$1 AND sv.site_id=tv.site_id
 AND source.survey_date=target.survey_date AND source.depth_m=target.depth_m
 AND source.activity_id IS NOT DISTINCT FROM target.activity_id
 AND target.publication_status<>'archived')`, id, target).Scan(&valid); err != nil {
				return err
			}
			if !valid {
				return fmt.Errorf("%w: 目標氣瓶已封存或樣點、日期、深度、活動不符，請重新核對", service.ErrConflict)
			}
			// Published target values become an immutable baseline before incoming drafts.
			if _, err := db.Exec(ctx, `INSERT INTO event_submission(event_id,generation,source_kind,payload,source_snapshot)
 SELECT id,submission_generation,'published_base',reef_submission_from_event(id),reef_submission_source_snapshot(id) FROM event
 WHERE id=$1 AND publication_status='published' AND NOT EXISTS(SELECT 1 FROM event_submission WHERE event_id=$1 AND generation=event.submission_generation)`, target); err != nil {
				return err
			}
			// Submitted evidence is immutable. Add a traceable successor at the
			// destination instead of rewriting the original event or generation.
			if _, err := db.Exec(ctx, `INSERT INTO event_submission(event_id,generation,source_kind,submitted_by,recorder_names,payload,source_snapshot,supersedes_id,created_at)
 SELECT $2,(SELECT submission_generation FROM event WHERE id=$2),'identity_transfer',s.submitted_by,s.recorder_names,s.payload,s.source_snapshot,s.id,s.created_at
 FROM event_submission s WHERE s.event_id=$1 AND s.generation=(SELECT submission_generation FROM event WHERE id=$1)
 AND NOT EXISTS(SELECT 1 FROM event_submission newer WHERE newer.supersedes_id=s.id)`, id, target); err != nil {
				return err
			}
			// Keep the source archive and also associate its originals with the
			// resolved cylinder. All original submissions stay at source.
			if _, err := db.Exec(ctx, `INSERT INTO reef_original_file_event(file_id,event_id,method)
 SELECT file_id,$2,method FROM reef_original_file_event WHERE event_id=$1
 ON CONFLICT DO NOTHING`, id, target); err != nil {
				return err
			}
			if _, err := db.Exec(ctx, `UPDATE reef_event_identity_review SET status='merged',resolved_by=$3::uuid,resolved_at=clock_timestamp() WHERE (event_id=$1 AND candidate_event_id=$2) OR (event_id=$2 AND candidate_event_id=$1)`, id, target, actor); err != nil {
				return err
			}
			if _, err := db.Exec(ctx, `UPDATE reef_event_identity_review SET status='separate',resolved_by=$2::uuid,resolved_at=clock_timestamp() WHERE (event_id=$1 OR candidate_event_id=$1) AND status='pending'`, id, actor); err != nil {
				return err
			}
			if _, err := db.Exec(ctx, `UPDATE event SET publication_status='archived' WHERE id=$1`, id); err != nil {
				return err
			}
			if err := invalidateWorkingResult(ctx, db, target); err != nil {
				return err
			}
		}
		if _, err := db.Exec(ctx, `UPDATE event SET review_version=review_version+1 WHERE id=$1`, id); err != nil {
			return err
		}
		return displayAudit(ctx, db, "event_identity", id, actor, nil, map[string]any{"target_event_id": target, "action": map[bool]string{true: "merged", false: "separate"}[target > 0]})
	})
}
