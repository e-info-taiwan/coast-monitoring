package repository

import (
	"coast-monitoring/internal/service"
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

func (r ReefDataRepository) CreateSite(ctx context.Context, in service.ReefDataSiteInput) (out service.ReefDataSite, err error) {
	err = reefTransaction(ctx, r.db, func(db DBTX) error {
		rr := NewReefDataRepository(db)
		var e error
		out, e = rr.createSite(ctx, in)
		if e != nil {
			return e
		}
		if e = rr.saveSiteExtensions(ctx, out.ID, in); e != nil {
			return e
		}
		out, e = rr.GetSite(ctx, out.ID)
		return e
	})
	return
}
func (r ReefDataRepository) UpdateSite(ctx context.Context, id int, in service.ReefDataSiteInput) (out service.ReefDataSite, err error) {
	err = reefTransaction(ctx, r.db, func(db DBTX) error {
		rr := NewReefDataRepository(db)
		before, e := rr.GetSite(ctx, id)
		if e != nil {
			return e
		}
		out, e = rr.updateSite(ctx, id, in)
		if e != nil {
			return e
		}
		if e = rr.saveSiteExtensions(ctx, id, in); e != nil {
			return e
		}
		out, e = rr.GetSite(ctx, id)
		if e != nil {
			return e
		}
		if in.CWAStationUpdatedBy != "" {
			return displayAudit(ctx, db, "site", id, in.CWAStationUpdatedBy, before, out)
		}
		return nil
	})
	return
}
func (r ReefDataRepository) saveSiteExtensions(ctx context.Context, id int, in service.ReefDataSiteInput) error {
	if in.ReefLocationIDs != nil {
		seen := map[int]bool{}
		for _, v := range *in.ReefLocationIDs {
			if v <= 0 || seen[v] {
				return fmt.Errorf("%w: 地點重複或無效", service.ErrValidation)
			}
			seen[v] = true
		}
		if _, e := r.db.Exec(ctx, `SELECT id FROM site WHERE id=$1 FOR UPDATE`, id); e != nil {
			return e
		}
		// Legacy scalar is a compatibility projection, never the membership authority.
		var first *int
		if len(*in.ReefLocationIDs) > 0 {
			first = &(*in.ReefLocationIDs)[0]
		}
		if _, e := r.db.Exec(ctx, `UPDATE site SET reef_location_id=$2 WHERE id=$1`, id, first); e != nil {
			return translateError(e)
		}
		if _, e := r.db.Exec(ctx, `DELETE FROM reef_location_site WHERE site_id=$1`, id); e != nil {
			return e
		}
		for _, v := range *in.ReefLocationIDs {
			if _, e := r.db.Exec(ctx, `INSERT INTO reef_location_site(location_id,site_id) VALUES($1,$2)`, v, id); e != nil {
				return translateError(e)
			}
		}
	}
	if in.HistoricalAliases != nil {
		aliases := []string{}
		seen := map[string]bool{}
		for _, v := range *in.HistoricalAliases {
			v = strings.TrimSpace(v)
			if v == "" || len(v) > 200 {
				return fmt.Errorf("%w: 歷史別名不可空白或超過 200 字元", service.ErrValidation)
			}
			key := strings.ToLower(v)
			if !seen[key] {
				aliases = append(aliases, v)
				seen[key] = true
			}
		}
		if _, e := r.db.Exec(ctx, `UPDATE site SET historical_aliases=$2 WHERE id=$1`, id, aliases); e != nil {
			return e
		}
	}
	if len(in.SiteDefaults) > 0 {
		var obj *service.SiteDefaults
		if json.Unmarshal(in.SiteDefaults, &obj) != nil || obj == nil {
			return fmt.Errorf("%w: 樣點預設必須為物件", service.ErrValidation)
		}
		if e := obj.Validate(); e != nil {
			return e
		}
		clean, _ := json.Marshal(obj)
		if _, e := r.db.Exec(ctx, `UPDATE site SET site_defaults=$2 WHERE id=$1`, id, clean); e != nil {
			return e
		}
	}
	if in.IsApproved != nil {
		if _, e := r.db.Exec(ctx, `UPDATE site SET is_approved=$2 WHERE id=$1`, id, *in.IsApproved); e != nil {
			return e
		}
	}
	return nil
}
