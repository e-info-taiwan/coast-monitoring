package repository

import (
	"coast-monitoring/internal/service"
	"context"
	"encoding/json"
)

// ReportHistory is deliberately independent of list pagination, selected dates
// and the 100-event manual selection limit. Only published history is expanded.
func (r ReefDataRepository) ReportHistory(ctx context.Context, selected []service.ReefDataDetail) ([]service.ReefDataDetail, error) {
	type group struct {
		Site  int     `json:"site"`
		Depth float64 `json:"depth"`
	}
	groups := []group{}
	seen := map[group]bool{}
	selectedIDs := map[int]bool{}
	for _, d := range selected {
		g := group{d.Event.SiteID, d.Event.DepthM}
		if !seen[g] {
			groups = append(groups, g)
			seen[g] = true
		}
		selectedIDs[d.Event.ID] = true
	}
	raw, err := json.Marshal(groups)
	if err != nil {
		return nil, err
	}
	rows, err := r.db.Query(ctx, `SELECT e.id FROM event e JOIN survey v ON v.id=e.survey_id
 WHERE e.publication_status='published' AND EXISTS(SELECT 1 FROM jsonb_to_recordset($1::jsonb) AS g(site int,depth numeric) WHERE g.site=v.site_id AND g.depth=e.depth_m)
 ORDER BY e.survey_date,e.event_time,e.id`, raw)
	if err != nil {
		return nil, err
	}
	ids := []int{}
	for rows.Next() {
		var id int
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		if !selectedIDs[id] {
			ids = append(ids, id)
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	result := append([]service.ReefDataDetail{}, selected...)
	for _, id := range ids {
		d, e := r.Event(ctx, id)
		if e != nil {
			return nil, e
		}
		result = append(result, d)
	}
	return result, nil
}
