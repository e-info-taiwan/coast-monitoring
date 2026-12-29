package repository

import (
	"coast-monitoring/internal/service"
	"context"
	"sort"
)

func (r ReefDataRepository) PublicSeriesPage(ctx context.Context, id int, f service.PublicReefFilter, page int) (service.ReefSeriesPage, error) {
	out := service.ReefSeriesPage{Page: page, PageSize: 10, Depth: f.Depth, Depths: []float64{}, Dates: []string{}, Years: []int{}, EventIDs: []string{}}
	if f.EventIDs == nil {
		f.EventIDs = []string{}
	}
	rows, err := r.db.Query(ctx, `SELECT reef_public_event_id(s.site_code,e.survey_date,e.event_time,e.depth_m),e.depth_m::float8,e.survey_date::text,extract(year FROM e.survey_date)::int
 FROM event e JOIN survey v ON v.id=e.survey_id JOIN site s ON s.id=v.site_id
 WHERE s.id=$1 AND s.is_active AND s.is_approved AND e.publication_status='published'
 AND extract(year FROM e.survey_date) BETWEEN $2 AND $3
 AND ($4='' OR e.survey_date=NULLIF($4,'')::date) AND ($5='' OR e.event_id=$5 OR reef_public_event_id(s.site_code,e.survey_date,e.event_time,e.depth_m)=$5)
 AND (cardinality($6::text[])=0 OR e.event_id=ANY($6) OR reef_public_event_id(s.site_code,e.survey_date,e.event_time,e.depth_m)=ANY($6))
 AND ($8='' OR e.survey_date>=NULLIF($8,'')::date) AND ($9='' OR e.survey_date<=NULLIF($9,'')::date) AND ($7='' OR EXISTS(SELECT 1 FROM transect t WHERE t.event_id=e.event_id AND t.method::text=$7))
 ORDER BY e.survey_date DESC,e.event_time DESC,e.id DESC`, id, f.FromYear, f.ToYear, f.Date, f.EventID, f.EventIDs, f.Method, f.FromDate, f.ToDate)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	type event struct {
		key, date string
		depth     float64
		year      int
	}
	events := []event{}
	depths := map[float64]bool{}
	for rows.Next() {
		var e event
		if err = rows.Scan(&e.key, &e.depth, &e.date, &e.year); err != nil {
			return out, err
		}
		events = append(events, e)
		if !depths[e.depth] {
			out.Depths = append(out.Depths, e.depth)
			depths[e.depth] = true
		}
	}
	if err = rows.Err(); err != nil {
		return out, err
	}
	sort.Float64s(out.Depths)
	if out.Depth == nil && len(out.Depths) > 0 {
		d := out.Depths[0]
		for _, v := range out.Depths {
			if v < d {
				d = v
			}
		}
		out.Depth = &d
	}
	dates := map[string]bool{}
	years := map[int]bool{}
	for _, e := range events {
		if out.Depth != nil && e.depth != *out.Depth {
			continue
		}
		if !dates[e.date] {
			out.Dates = append(out.Dates, e.date)
			dates[e.date] = true
		}
		if !years[e.year] {
			out.Years = append(out.Years, e.year)
			years[e.year] = true
		}
		if out.Total >= page*10 && out.Total < (page+1)*10 {
			out.EventIDs = append(out.EventIDs, e.key)
		}
		out.Total++
	}
	out.HasPrevious = page > 0
	out.HasNext = (page+1)*10 < out.Total
	return out, nil
}
