package repository

import (
	"coast-monitoring/internal/service"
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"time"
)

func (r ReefDataRepository) ReefLocations(ctx context.Context, public bool) ([]service.ReefLocation, error) {
	return jsonRows[service.ReefLocation](ctx, r.db, `SELECT jsonb_build_object('id',l.id,'name',l.name,'version',l.updated_at::text,'site_count',(SELECT count(*) FROM site s WHERE s.reef_location_id=l.id AND (NOT $1 OR s.is_active))) FROM reef_location l ORDER BY l.name`, public)
}
func (r ReefDataRepository) SaveReefLocation(ctx context.Context, id int, name, version, actor string) (service.ReefLocation, error) {
	var out service.ReefLocation
	err := reefTransaction(ctx, r.db, func(db DBTX) error {
		if id == 0 {
			if err := db.QueryRow(ctx, `INSERT INTO reef_location(name) VALUES($1) RETURNING id,name,updated_at::text`, name).Scan(&out.ID, &out.Name, &out.Version); err != nil {
				return translateError(err)
			}
		} else {
			if err := db.QueryRow(ctx, `UPDATE reef_location SET name=$2,updated_at=clock_timestamp() WHERE id=$1 AND updated_at::text=$3 RETURNING id,name,updated_at::text`, id, name, version).Scan(&out.ID, &out.Name, &out.Version); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return service.ErrConflict
				}
				return translateError(err)
			}
		}
		return displayAudit(ctx, db, "reef_location", out.ID, actor, nil, out)
	})
	return out, err
}
func (r ReefDataRepository) SaveLocationChart(ctx context.Context, id int, in service.LocationChartSettingInput, actor string) (service.LocationChartSettingInput, error) {
	err := reefTransaction(ctx, r.db, func(db DBTX) error {
		// Lock the parent to serialize first writes and reject stale settings.
		var exists int
		if err := db.QueryRow(ctx, `SELECT id FROM reef_location WHERE id=$1 FOR UPDATE`, id).Scan(&exists); err != nil {
			return translateError(err)
		}
		var old *string
		if err := db.QueryRow(ctx, `SELECT (SELECT updated_at::text FROM reef_location_chart_setting WHERE location_id=$1 AND chart_key=$2)`, id, in.ChartKey).Scan(&old); err != nil {
			return err
		}
		if (old == nil && in.Version != "") || (old != nil && *old != in.Version) {
			return service.ErrConflict
		}
		before := old
		if err := db.QueryRow(ctx, `INSERT INTO reef_location_chart_setting(location_id,chart_key,is_visible) VALUES($1,$2,$3) ON CONFLICT(location_id,chart_key) DO UPDATE SET is_visible=EXCLUDED.is_visible,updated_at=clock_timestamp() RETURNING updated_at::text`, id, in.ChartKey, in.Visible).Scan(&in.Version); err != nil {
			return translateError(err)
		}
		return displayAudit(ctx, db, "location_chart", id, actor, before, in)
	})
	return in, err
}
func (r ReefDataRepository) LocationDisplay(ctx context.Context, id int, admin bool) (service.LocationDisplay, error) {
	out := service.LocationDisplay{Sites: []service.ReefDataSite{}, Charts: []service.LocationChart{}, Years: []int{}}
	if err := r.db.QueryRow(ctx, `SELECT id,name,updated_at::text FROM reef_location WHERE id=$1`, id).Scan(&out.Location.ID, &out.Location.Name, &out.Location.Version); err != nil {
		return out, translateError(err)
	}
	sites, err := jsonRows[service.ReefDataSite](ctx, r.db, `SELECT to_jsonb(s)||jsonb_build_object('reef_location_name',$3::text) FROM site s WHERE reef_location_id=$1 AND ($2 OR is_active) ORDER BY site_code,name_zh`, id, admin, out.Location.Name)
	if err != nil {
		return out, err
	}
	out.Sites = sites
	out.Location.SiteCount = len(sites)
	out.Charts, err = jsonRows[service.LocationChart](ctx, r.db, `SELECT to_jsonb(c)||jsonb_build_object('is_visible',COALESCE(s.is_visible,true),'version',COALESCE(s.updated_at::text,''),'indicators',(SELECT jsonb_agg(jsonb_build_object('key',i.key,'name',i.name) ORDER BY i.sort_order) FROM reef_chart_indicator i WHERE i.chart_key=c.chart_key),'series','[]'::jsonb,'unit_label',CASE c.unit WHEN 'percent' THEN '%' WHEN 'impact_level' THEN '級（0–3）' ELSE '隻／100 m²' END) FROM reef_chart_definition c LEFT JOIN reef_location_chart_setting s ON s.chart_key=c.chart_key AND s.location_id=$1 WHERE $2 OR COALESCE(s.is_visible,true) ORDER BY c.sort_order`, id, admin)
	if err != nil {
		return out, err
	}
	rows, err := r.db.Query(ctx, `SELECT DISTINCT extract(year FROM e.survey_date)::int FROM event e JOIN survey v ON v.id=e.survey_id JOIN site s ON s.id=v.site_id WHERE s.reef_location_id=$1 AND s.is_active AND e.publication_status='published' ORDER BY 1 DESC`, id)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var y int
		if err = rows.Scan(&y); err != nil {
			return out, err
		}
		out.Years = append(out.Years, y)
	}
	if len(out.Years) > 0 {
		out.Year = &out.Years[0]
	}
	return out, rows.Err()
}
func (r ReefDataRepository) LocationSeries(ctx context.Context, id int, f service.PublicReefFilter, year int, keys []string) (service.LocationDisplay, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if starter, ok := r.db.(txStarter); ok {
		tx, err := starter.Begin(ctx)
		if err != nil {
			return service.LocationDisplay{}, err
		}
		defer func() {
			c, stop := context.WithTimeout(context.Background(), 5*time.Second)
			defer stop()
			_ = tx.Rollback(c)
		}()
		r.db = tx
		if _, err = tx.Exec(ctx, `SET LOCAL statement_timeout='18s'`); err != nil {
			return service.LocationDisplay{}, err
		}
	}
	out, err := r.LocationDisplay(ctx, id, false)
	if err != nil {
		return out, err
	}
	if year == 0 {
		switch {
		case f.FromYear == f.ToYear:
			year = f.FromYear
		case f.YearRangeSet || f.FromYear != 1900 || f.ToYear != 2100 || f.Date != "" || f.EventID != "" || len(f.EventIDs) > 0:
			// Explicit ranges/dates/events already constrain the query. Do not
			// silently intersect them with the location's latest survey year.
		case out.Year != nil:
			// Preserve the initial annual-chart view; history remains unlimited.
			year = *out.Year
		}
	}
	out.Year = nil
	if year > 0 {
		out.Year = &year
	}
	catalog, err := jsonRows[service.LocationChart](ctx, r.db, `SELECT jsonb_build_object('chart_key',chart_key) FROM reef_chart_definition`)
	if err != nil {
		return out, err
	}
	valid := map[string]bool{}
	for _, c := range catalog {
		valid[c.Key] = true
	}
	for _, k := range keys {
		if !valid[k] {
			return out, fmt.Errorf("%w: 無效圖表", service.ErrValidation)
		}
	}
	selected := []service.LocationChart{}
	for _, c := range out.Charts {
		include := len(keys) == 0
		for _, k := range keys {
			include = include || k == c.Key
		}
		if include {
			selected = append(selected, c)
		}
	}
	out.Charts = selected
	keys = []string{}
	indices := map[string]int{}
	for i, c := range out.Charts {
		keys = append(keys, c.Key)
		indices[c.Key] = i
	}
	if len(keys) == 0 {
		return out, nil
	}
	if f.EventIDs == nil {
		f.EventIDs = []string{}
	}
	rows, err := r.db.Query(ctx, `WITH selected AS MATERIALIZED (
 SELECT s.id site_id,s.name_zh,e.event_id,e.survey_date,e.event_time,e.depth_m,e.updated_at,t.id transect_id
 FROM site s JOIN survey v ON v.site_id=s.id JOIN event e ON e.survey_id=v.id JOIN transect t ON t.event_id=e.event_id
 WHERE s.reef_location_id=$1 AND s.is_active AND e.publication_status='published'
 AND e.survey_date>=make_date($2,1,1) AND e.survey_date<make_date($3+1,1,1)
 AND ($10::int=0 OR s.id=$10) AND ($4::numeric IS NULL OR e.depth_m=$4) AND ($5='' OR e.event_id=$5)
 AND (cardinality($6::text[])=0 OR e.event_id=ANY($6::text[])) AND ($7='' OR e.survey_date=NULLIF($7,'')::date)
 ), samples AS MATERIALIZED (
 SELECT e.*,a.* FROM selected e CROSS JOIN LATERAL reef_location_chart_samples(e.transect_id,ARRAY(SELECT chart_key FROM reef_chart_definition WHERE chart_key=ANY($8::text[]) AND ($9::int=0 OR period='history' OR extract(year FROM e.survey_date)=$9))) a
 JOIN reef_chart_definition c ON c.chart_key=a.chart_key
 WHERE $9::int=0 OR c.period='history' OR extract(year FROM e.survey_date)=$9
 ) SELECT a.site_id,a.name_zh,a.event_id,a.survey_date::text,NULLIF(NULLIF(replace(a.event_time,'-',':'),'na'),''),a.depth_m::float8,
 a.chart_key,a.key,i.name,c.unit,sum(a.value)::float8,avg(a.value)::float8,stddev_samp(a.value)::float8,(stddev_samp(a.value)/sqrt(NULLIF(count(a.value),0)))::float8,count(a.value)::int,
 to_char(max(a.updated_at) AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
 FROM samples a JOIN reef_chart_indicator i ON i.chart_key=a.chart_key AND i.key=a.key JOIN reef_chart_definition c ON c.chart_key=a.chart_key
 GROUP BY a.site_id,a.name_zh,a.event_id,a.survey_date,a.event_time,a.depth_m,a.chart_key,a.key,i.name,c.unit,c.sort_order,i.sort_order
 ORDER BY c.sort_order,a.survey_date,a.event_time,a.site_id,a.depth_m,a.event_id,i.sort_order`, id, f.FromYear, f.ToYear, f.Depth, f.EventID, f.EventIDs, f.Date, keys, year, f.SiteID)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var row service.PublicReefSeries
		if err = rows.Scan(&row.SiteID, &row.SiteName, &row.EventID, &row.Date, &row.Time, &row.Depth, &row.Chart, &row.Key, &row.Name, &row.Unit, &row.Total, &row.Mean, &row.SD, &row.SE, &row.N, &row.UpdatedAt); err != nil {
			return out, err
		}
		row.Value = row.Mean
		if row.Unit != "individuals_per_100m2" {
			row.Total = nil
		}
		row.NormalizeUnit()
		if row.Unit == "impact_level" {
			row.UnitLabel = "級（0–3）"
		}
		row.Status = "ok"
		if row.N == 0 {
			row.Status = "not_calculable"
			row.MissingReason = "無資料或缺少完整分類紀錄"
		}
		if row.N == 1 {
			row.MissingReason = "有效段數不足，SD／SE 無法計算"
		}
		c := &out.Charts[indices[row.Chart]]
		c.Series = append(c.Series, row)
		c.Availability = c.Availability || row.N > 0
	}
	return out, rows.Err()
}
