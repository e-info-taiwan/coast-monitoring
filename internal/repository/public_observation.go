package repository

import (
	"coast-monitoring/internal/service"
	"context"
)

func (r ReefDataRepository) PublicObservationInfo(ctx context.Context, site int, ids []string) ([]service.PublicObservationInfo, error) {
	if len(ids) == 0 {
		return []service.PublicObservationInfo{}, nil
	}
	return jsonRows[service.PublicObservationInfo](ctx, r.db, `SELECT jsonb_build_object(
 'event_id',reef_public_event_id(s.site_code,e.survey_date,e.event_time,e.depth_m),'site_id',s.id,'survey_date',e.survey_date,
 'start_time',NULLIF(NULLIF(replace(e.event_time,'-',':'),'na'),''),'end_time',e.end_time,'depth_m',e.depth_m,
 'activity_id',e.activity_id,'activity_type',COALESCE(c.data->>'recruitment_type',''),
 'weather',m.weather,'air_temperature_c',m.air_temperature_c,'air_temperature_source',m.air_temperature_source,
 'air_temperature_reference',m.air_temperature_reference,'latitude',m.latitude,'longitude',m.longitude,
 'water_temperature_c',(SELECT CASE WHEN count(DISTINCT water_temp_c)=1 THEN min(water_temp_c) END FROM transect WHERE event_id=e.event_id),
 'visibility_min_m',(SELECT min(visibility_min_m) FROM transect WHERE event_id=e.event_id),
 'visibility_max_m',(SELECT max(visibility_max_m) FROM transect WHERE event_id=e.event_id),
 'destructive_storm',e.destructive_storm,'last_storm',e.last_storm,'site_snapshot',e.site_snapshot)
 FROM event e JOIN survey v ON v.id=e.survey_id JOIN site s ON s.id=v.site_id
 LEFT JOIN reef_check_entry_metadata m ON m.event_id=e.id LEFT JOIN public_content c ON c.id=e.activity_id
 WHERE s.id=$1 AND s.is_active AND s.is_approved AND e.publication_status='published'
 AND (e.event_id=ANY($2::text[]) OR reef_public_event_id(s.site_code,e.survey_date,e.event_time,e.depth_m)=ANY($2::text[]))
 ORDER BY e.survey_date,e.event_time,e.id`, site, ids)
}
