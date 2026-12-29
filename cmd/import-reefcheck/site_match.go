package main

import (
	"coast-monitoring/internal/repository"
	"coast-monitoring/internal/service"
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"path/filepath"
)

// Persist the full matching checklist outside the observation transaction so
// unresolved source rows survive rollback and can be reviewed in the admin UI.
func prepareSiteMatches(ctx context.Context, pool *pgxpool.Pool, dir, hash string) error {
	sites, err := repository.NewReefDataRepository(pool).ListSites(ctx)
	if err != nil {
		return err
	}
	rows, err := readCSV(filepath.Join(dir, "site_official_lookup.csv"))
	if err != nil {
		return err
	}
	pending := 0
	for index, row := range rows {
		code := row["site_code"]
		if code == "" {
			code = row["siteCode"]
		}
		source := service.SiteImportIdentity{SiteCode: code, NameZH: row["name_zh"], NameEN: row["dive_site__lookup"]}
		result := service.MatchImportSite(source, sites)
		raw, _ := json.Marshal(source)
		var status string
		err = pool.QueryRow(ctx, `INSERT INTO reef_import_site_match(source_sha256,source_filename,source_row,source_identity,candidates,target_site_id,status,reason)
 VALUES($1,'site_official_lookup.csv',$2,$3,$4,$5,$6,$7)
 ON CONFLICT(source_sha256,source_filename,source_row) DO UPDATE SET source_identity=EXCLUDED.source_identity
 RETURNING status`, hash, index+2, raw, result.Candidates, result.SiteID, result.Status, result.Reason).Scan(&status)
		if err != nil {
			return err
		}
		if status == "pending" {
			pending++
		}
	}
	if pending > 0 {
		return fmt.Errorf("%d 個樣點待人工對應；請在後台匯入對應確認後重跑，未新增主檔或修改觀測", pending)
	}
	return nil
}
