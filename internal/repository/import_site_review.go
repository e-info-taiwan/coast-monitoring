package repository

import (
	"coast-monitoring/internal/service"
	"context"
	"encoding/json"
	"fmt"
)

func (r ReefDataRepository) ImportSiteReviews(ctx context.Context) ([]json.RawMessage, error) {
	return jsonRows[json.RawMessage](ctx, r.db, `SELECT to_jsonb(m)||jsonb_build_object('version',updated_at::text) FROM reef_import_site_match m WHERE status='pending' ORDER BY id`)
}
func (r ReefDataRepository) ResolveImportSite(ctx context.Context, id, site int, version, actor string) error {
	return reefTransaction(ctx, r.db, func(db DBTX) error {
		var old []byte
		if err := db.QueryRow(ctx, `SELECT to_jsonb(m) FROM reef_import_site_match m WHERE id=$1 AND updated_at::text=$2 AND status='pending' FOR UPDATE`, id, version).Scan(&old); err != nil {
			if translateError(err) == service.ErrNotFound {
				return service.ErrConflict
			}
			return err
		}
		var approved bool
		if err := db.QueryRow(ctx, `SELECT is_approved FROM site WHERE id=$1`, site).Scan(&approved); err != nil {
			return translateError(err)
		}
		if !approved {
			return fmt.Errorf("%w: 目標需為已核定樣點", service.ErrValidation)
		}
		if _, err := db.Exec(ctx, `UPDATE reef_import_site_match SET target_site_id=$2,status='confirmed',confirmed_by=$3::uuid,confirmed_at=clock_timestamp(),updated_at=clock_timestamp() WHERE id=$1`, id, site, actor); err != nil {
			return err
		}
		return displayAudit(ctx, db, "import_site_match", id, actor, json.RawMessage(old), map[string]any{"site_id": site, "status": "confirmed"})
	})
}
