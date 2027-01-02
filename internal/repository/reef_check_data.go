package repository

import (
	"coast-monitoring/internal/policy"
	"coast-monitoring/internal/service"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type ReefDataRepository struct{ db DBTX }

func NewReefDataRepository(db DBTX) ReefDataRepository { return ReefDataRepository{db: db} }

const reefEventSelect = `SELECT jsonb_build_object(
 'submission_generation',e.submission_generation,'has_working_result',EXISTS(SELECT 1 FROM event_working_result w WHERE w.event_id=e.id AND w.generation=e.submission_generation),'review_status',e.review_status,'merged_by',e.merged_by,'merged_at',e.merged_at,'confirmed_by',e.confirmed_by,'confirmed_at',e.confirmed_at,'submission_count',(SELECT count(*) FROM event_submission x WHERE x.event_id=e.id AND x.generation=e.submission_generation AND NOT EXISTS(SELECT 1 FROM event_submission n WHERE n.supersedes_id=x.id)),
 'site_code',p.site_code,'activity_type',(SELECT c.data->>'recruitment_type' FROM public_content c WHERE c.id=e.activity_id),'entry_metadata',COALESCE((SELECT to_jsonb(m) FROM reef_check_entry_metadata m WHERE m.event_id=e.id),'{}'::jsonb)||jsonb_build_object('end_time',e.end_time,'destructive_storm',e.destructive_storm,'last_storm',e.last_storm,'site_snapshot',e.site_snapshot),
 'activity_name',(SELECT c.data->>'title' FROM public_content c WHERE c.id=e.activity_id),
 'missing_reason',e.missing_reason,'publication_status',e.publication_status,'id',e.id,'event_id',e.event_id,'survey_id',s.id,'survey_date',e.survey_date::text,
 'event_time',e.event_time,'depth_m',e.depth_m,'site_id',p.id,'site_name',p.name_zh,
 'site_english',COALESCE(p.name_en,''),'region',COALESCE(p.region,''),'county',COALESCE(p.county,''),
 'location',COALESCE(p.location,''),'latitude',p.latitude,'longitude',p.longitude,
 'start_date',s.start_date::text,'end_date',s.end_date::text,'label',COALESCE(s.label,''),
 'activity_id',e.activity_id,'sea_temp_source',e.sea_temp_source,'sea_temp_observed_at',e.sea_temp_observed_at,'sea_temp_fetched_at',e.sea_temp_fetched_at,'cwa_station_id',e.cwa_station_id,
 'cwa_station_name',cwa.name_zh,
 'water_temp_c',(SELECT t.water_temp_c FROM transect t WHERE t.event_id=e.event_id AND t.water_temp_c IS NOT NULL LIMIT 1),
 'divers',(SELECT jsonb_agg(to_jsonb(participant)) FROM (
   SELECT DISTINCT t.method,concat_ws(' · ',nullif(d.name_zh,''),nullif(d.name_en,''),nullif(d.reef_check_code,''),'(#'||d.id||')') AS label
   FROM transect t JOIN transect_participant tp ON tp.transect_id=t.id JOIN diver d ON d.id=tp.diver_id
   WHERE t.event_id=e.event_id
 ) participant),
 'methods',COALESCE((SELECT jsonb_agg(t.method ORDER BY t.method) FROM transect t WHERE t.event_id=e.event_id),'[]'::jsonb))
 FROM event e JOIN survey s ON s.id=e.survey_id JOIN site p ON p.id=s.site_id
 LEFT JOIN cwa_marine_station cwa ON cwa.id=e.cwa_station_id `

func (r ReefDataRepository) ListEvents(ctx context.Context) ([]service.ReefDataEvent, error) {
	rows, err := r.db.Query(ctx, reefEventSelect+` ORDER BY e.survey_date DESC,p.name_zh,e.depth_m,e.event_time,e.id`)
	if err != nil {
		return nil, translateError(err)
	}
	defer rows.Close()
	out := []service.ReefDataEvent{}
	for rows.Next() {
		var raw []byte
		if err = rows.Scan(&raw); err != nil {
			return nil, err
		}
		var e service.ReefDataEvent
		if err = json.Unmarshal(raw, &e); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, translateError(rows.Err())
}

func (r ReefDataRepository) Codes(ctx context.Context) ([]service.ReefDataCode, error) {
	rows, err := r.db.Query(ctx, `SELECT code,numeric_code,name_zh,is_active FROM substrate_type ORDER BY sort_order,code`)
	if err != nil {
		return nil, translateError(err)
	}
	defer rows.Close()
	out := []service.ReefDataCode{}
	for rows.Next() {
		var c service.ReefDataCode
		if err = rows.Scan(&c.Code, &c.NumericCode, &c.NameZH, &c.Active); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, translateError(rows.Err())
}

func (r ReefDataRepository) Event(ctx context.Context, id int) (service.ReefDataDetail, error) {
	detail := service.ReefDataDetail{Transects: []service.ReefDataTransect{}}
	var raw []byte
	err := r.db.QueryRow(ctx, reefEventSelect+` WHERE e.id=$1`, id).Scan(&raw)
	if err != nil {
		return detail, translateError(err)
	}
	if err = json.Unmarshal(raw, &detail.Event); err != nil {
		return detail, err
	}
	rows, err := r.db.Query(ctx, `SELECT id FROM transect WHERE event_id=$1 ORDER BY method`, detail.Event.EventID)
	if err != nil {
		return detail, translateError(err)
	}
	ids := []int{}
	for rows.Next() {
		var tid int
		if err = rows.Scan(&tid); err != nil {
			rows.Close()
			return detail, err
		}
		ids = append(ids, tid)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return detail, translateError(err)
	}
	for _, tid := range ids {
		t, e := r.Transect(ctx, tid, false)
		if e != nil {
			return detail, e
		}
		detail.Transects = append(detail.Transects, t)
	}
	return detail, nil
}

func (r ReefDataRepository) Transect(ctx context.Context, id int, lock bool) (service.ReefDataTransect, error) {
	var t service.ReefDataTransect
	// The parent lock serializes UI edits; the fingerprint also catches import changes.
	if lock {
		var n int
		if err := r.db.QueryRow(ctx, `SELECT id FROM transect WHERE id=$1 FOR UPDATE`, id).Scan(&n); err != nil {
			return t, translateError(err)
		}
	}
	var raw []byte
	err := r.db.QueryRow(ctx, `WITH source AS (
 SELECT t.*, COALESCE(e.submission_snapshot->>'bleaching_mode'='point_marks',false) AS point_marks
 FROM transect t JOIN event e ON e.event_id=t.event_id WHERE t.id=$1
 ), denominators AS (
 SELECT segment, count(*) FILTER (WHERE substrate_code IN ('HC','HC-a','HC-b','HC-c')) AS hc_points,
 count(*) FILTER (WHERE substrate_code='SC') AS sc_points
 FROM substrate_point WHERE transect_id=$1 AND substrate_layer='surface' AND substrate_code<>'NA' GROUP BY segment
 ), point_bleaching AS (
 SELECT b.* FROM substrate_bleaching_point_summary b JOIN source t ON t.id=b.transect_id WHERE t.point_marks
 ), bleaching_counts AS (
 SELECT b.segment,
   CASE WHEN b.hc_record_status='recorded' THEN b.hc_bleached_count END AS hc,
   CASE WHEN b.sc_record_status='recorded' THEN b.sc_bleached_count END AS sc
 FROM substrate_bleaching b JOIN source t ON t.id=b.transect_id WHERE NOT t.point_marks
 UNION ALL
 SELECT p.segment, p.derived_hc_bleached_point_count, p.derived_sc_bleached_point_count
 FROM point_bleaching p JOIN denominators d USING(segment)
 ), bleaching_stats AS (
 SELECT code, count(bleached) AS n, sum(bleached) AS total, avg(bleached) AS mean,
   stddev_samp(bleached) AS sd, stddev_samp(bleached)/sqrt(NULLIF(count(bleached),0)) AS se,
   sum(bleached) FILTER (WHERE points>0) AS rate_count,
   sum(points) FILTER (WHERE points>0 AND bleached IS NOT NULL) AS rate_points,
   100.0*sum(bleached) FILTER (WHERE points>0)/NULLIF(sum(points) FILTER (WHERE points>0 AND bleached IS NOT NULL),0) AS bleaching_percent
 FROM bleaching_counts b LEFT JOIN denominators d USING(segment)
 CROSS JOIN LATERAL (VALUES ('HC', b.hc, d.hc_points), ('SC', b.sc, d.sc_points)) coral(code,bleached,points)
 GROUP BY code
 ) SELECT jsonb_build_object(
 'id',t.id,'event_id',t.event_id,'method',t.method,'fish_length_mode',t.fish_size_mode,'start_time',t.start_time,
 'water_temp_c',t.water_temp_c,'visibility_min_m',t.visibility_min_m,'visibility_max_m',t.visibility_max_m,
 'comments',t.comments,'rkc_bleaching_note',t.rkc_bleaching_note,
 'other_damage_note',t.other_damage_note,'coral_morphology',t.coral_morphology,
 'point_marks',t.point_marks,
 'derived_bleaching',COALESCE((SELECT jsonb_agg(to_jsonb(b)||jsonb_build_object(
   'hc_points',d.hc_points,'sc_points',d.sc_points,
   'hc_percent',100.0*b.derived_hc_bleached_point_count/NULLIF(d.hc_points,0),
   'sc_percent',100.0*b.derived_sc_bleached_point_count/NULLIF(d.sc_points,0),
   'derived_hc_bleached_point_count',CASE WHEN d.segment IS NOT NULL THEN b.derived_hc_bleached_point_count END,
   'derived_sc_bleached_point_count',CASE WHEN d.segment IS NOT NULL THEN b.derived_sc_bleached_point_count END) ORDER BY b.segment)
   FROM point_bleaching b LEFT JOIN denominators d USING(segment)),'[]'::jsonb),
 'fish_size_mode',t.fish_size_mode,'classify_hard_coral',t.classify_hard_coral,'points',COALESCE((SELECT jsonb_agg(to_jsonb(p) ORDER BY p.substrate_layer,p.position_m,p.id) FROM substrate_point p WHERE p.transect_id=t.id),'[]'::jsonb),
 'summaries',jsonb_build_object('bleaching',COALESCE((SELECT jsonb_agg(to_jsonb(s) ORDER BY s.code) FROM bleaching_stats s),'[]'::jsonb),
 'substrate',COALESCE((SELECT jsonb_agg(to_jsonb(s)) FROM substrate_summary s WHERE s.transect_id=t.id),'[]'::jsonb),'belt',COALESCE((SELECT jsonb_agg(to_jsonb(s)) FROM belt_summary s WHERE s.transect_id=t.id),'[]'::jsonb),'impact',COALESCE((SELECT jsonb_agg(to_jsonb(s)) FROM impact_summary s WHERE s.transect_id=t.id),'[]'::jsonb)),
 'bleaching',COALESCE((SELECT jsonb_agg(to_jsonb(b)||jsonb_build_object(
   'hc_points',d.hc_points,'sc_points',d.sc_points,
   'hc_record_status',CASE WHEN b.hc_bleached_count IS NULL THEN 'not_recorded' ELSE b.hc_record_status END,
   'sc_record_status',CASE WHEN b.sc_bleached_count IS NULL THEN 'not_recorded' ELSE b.sc_record_status END,
   'hc_percent',CASE WHEN b.hc_record_status='recorded' THEN 100.0*b.hc_bleached_count/NULLIF(d.hc_points,0) END,
   'sc_percent',CASE WHEN b.sc_record_status='recorded' THEN 100.0*b.sc_bleached_count/NULLIF(d.sc_points,0) END) ORDER BY b.segment,b.id)
   FROM substrate_bleaching b LEFT JOIN denominators d USING(segment) WHERE b.transect_id=t.id),'[]'::jsonb),
 'belt',COALESCE((SELECT jsonb_agg(to_jsonb(b)||jsonb_build_object('taxon_group',x.taxon_group,'name_zh',x.name_zh,'name_en',COALESCE(x.name_en,''),'size_class',COALESCE(x.size_class,''),'is_aggregate',x.is_aggregate) ORDER BY x.sort_order,x.id,b.segment,b.id) FROM belt_observation b JOIN taxon x ON x.id=b.taxon_id WHERE b.transect_id=t.id),'[]'::jsonb),
 'impacts',COALESCE((SELECT jsonb_agg(to_jsonb(i)||jsonb_build_object('impact_group',x.impact_group,'name_zh',x.name_zh,'name_en',COALESCE(x.name_en,''),'value_type',COALESCE(i.source_unit,x.value_type::text),'has_raw_count',CASE WHEN i.source_unit IS NULL THEN x.has_raw_count ELSE i.source_unit='count' END) ORDER BY x.sort_order,x.id,i.segment,i.id) FROM impact_observation_with_level i JOIN impact_type x ON x.id=i.impact_type_id WHERE i.transect_id=t.id),'[]'::jsonb),
  'participants',COALESCE((SELECT jsonb_agg(to_jsonb(p)||jsonb_build_object('name_zh',COALESCE(d.name_zh,''),'name_en',COALESCE(d.name_en,''),'reef_check_code',COALESCE(d.reef_check_code,''),'user_id',COALESCE(p.user_id,d.user_id),'user_email',COALESCE(u.email,''),'user_name',COALESCE(u.name,'')) ORDER BY p.role,p.id) FROM transect_participant p JOIN diver d ON d.id=p.diver_id LEFT JOIN users u ON u.id=COALESCE(p.user_id,d.user_id) WHERE p.transect_id=t.id),'[]'::jsonb))
  FROM source t`, id).Scan(&raw)
	if err != nil {
		return t, translateError(err)
	}
	if err = json.Unmarshal(raw, &t); err != nil {
		return t, err
	}
	t.Version = t.Revision()
	return t, nil
}

// Update must run in the same transaction as Transect(lock=true), validation and audit logging.
// Only existing child rows are updated: missing methods, layers, taxa and roster links stay missing.
func (r ReefDataRepository) Update(ctx context.Context, id int, u service.ReefDataUpdate) (service.ReefDataTransect, error) {
	if err := r.requireUnpublishedTransect(ctx, id); err != nil {
		return service.ReefDataTransect{}, err
	}
	if m := u.Metadata; m != nil {
		_, err := r.db.Exec(ctx, `UPDATE transect SET start_time=$2,water_temp_c=$3,visibility_min_m=$4,visibility_max_m=$5,comments=$6,rkc_bleaching_note=$7 WHERE id=$1`, id, m.StartTime, m.WaterTemp, m.VisibilityMin, m.VisibilityMax, m.Comments, m.RKCNote)
		if err != nil {
			return service.ReefDataTransect{}, translateError(err)
		}
	}
	for _, c := range u.Changes {
		var query string
		var args []any
		switch c.Kind {
		case "point":
			query = `UPDATE substrate_point SET substrate_code=$3,is_bleached=CASE WHEN $3 IN ('HC','HC-a','HC-b','HC-c','SC','SI(HC)','SI(SC)','SI(HC-a)','SI(HC-b)','SI(HC-c)') THEN is_bleached ELSE NULL END,disease_status=CASE WHEN $3 IN ('HC','HC-a','HC-b','HC-c','SC','SI(HC)','SI(SC)','SI(HC-a)','SI(HC-b)','SI(HC-c)') THEN disease_status ELSE NULL END,health_reviewed=CASE WHEN $3 IN ('HC','HC-a','HC-b','HC-c','SC','SI(HC)','SI(SC)','SI(HC-a)','SI(HC-b)','SI(HC-c)') THEN health_reviewed ELSE false END WHERE transect_id=$1 AND id=$2`
			args = []any{id, c.ID, c.Code}
		case "bleaching":
			query = `UPDATE substrate_bleaching SET hc_bleached_count=COALESCE($3,0),sc_bleached_count=COALESCE($4,0),hc_record_status=COALESCE(NULLIF($5,''),'recorded'),sc_record_status=COALESCE(NULLIF($6,''),'recorded') WHERE transect_id=$1 AND id=$2`
			args = []any{id, c.ID, c.HC, c.SC, c.HCStatus, c.SCStatus}
		case "belt":
			query = `UPDATE belt_observation SET count=$3,record_status=COALESCE(NULLIF($4,''),'recorded') WHERE transect_id=$1 AND id=$2`
			args = []any{id, c.ID, c.Value, c.RecordStatus}
		case "impact":
			query = `UPDATE impact_observation SET raw_value=$3,record_status=COALESCE(NULLIF($4,''),'recorded') WHERE transect_id=$1 AND id=$2`
			args = []any{id, c.ID, c.Value, c.RecordStatus}
		default:
			return service.ReefDataTransect{}, service.ErrValidation
		}
		tag, err := r.db.Exec(ctx, query, args...)
		if err != nil {
			return service.ReefDataTransect{}, translateError(err)
		}
		if tag.RowsAffected() != 1 {
			return service.ReefDataTransect{}, service.ErrConflict
		}
	}
	return r.Transect(ctx, id, false)
}

var nonAlnumRe = regexp.MustCompile(`[^a-zA-Z0-9]+`)

func cleanSlug(s string) string {
	slug := strings.ToLower(nonAlnumRe.ReplaceAllString(s, "-"))
	slug = strings.Trim(slug, "-")
	if slug == "" {
		return "site"
	}
	return slug
}

func (r ReefDataRepository) CreateEvent(ctx context.Context, input service.ReefDataCreateInput) (service.ReefDataDetail, error) {
	if err := resolveAirSource(ctx, r.db, &input.EntryMetadata, input.SiteID, input.SurveyDate, input.EventTime); err != nil {
		return service.ReefDataDetail{}, err
	}
	if input.ActivityID != nil {
		var allowed bool
		err := r.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM reef_check_activity a JOIN reef_check_activity_site s ON s.activity_id=a.id WHERE a.activity_content_id=$1 AND a.is_active AND s.site_id=$2 AND $3::date BETWEEN a.start_date AND a.end_date)`, *input.ActivityID, input.SiteID, input.SurveyDate).Scan(&allowed)
		if err != nil {
			return service.ReefDataDetail{}, err
		}
		if !allowed {
			return service.ReefDataDetail{}, fmt.Errorf("%w: 活動未開放此樣點或日期填報", service.ErrValidation)
		}
	}

	var siteCode string
	var siteStationID *string
	err := r.db.QueryRow(ctx, `SELECT COALESCE(site_code, ''), cwa_station_id FROM site WHERE id=$1`, input.SiteID).Scan(&siteCode, &siteStationID)
	if err != nil {
		return service.ReefDataDetail{}, translateError(err)
	}

	finalEventID, err := service.ReefEventID(siteCode, input.SurveyDate, input.EventTime, input.DepthM)
	if err != nil {
		return service.ReefDataDetail{}, err
	}
	input.EventTime, err = service.NormalizeReefEventTime(input.EventTime)
	if err != nil {
		return service.ReefDataDetail{}, err
	}

	cwaStationID := input.CWAStationID
	if (cwaStationID == nil || *cwaStationID == "") && siteStationID != nil {
		cwaStationID = siteStationID
	}

	temp, err := resolveEventTemperature(ctx, r.db, cwaStationID, input.SurveyDate, input.EventTime, input.WaterTemp, input.TemperatureSource)
	if err != nil {
		return service.ReefDataDetail{}, err
	}
	waterTemp := temp.Value

	var duplicate bool
	if err = r.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM event e JOIN survey s ON s.id=e.survey_id WHERE s.site_id=$1 AND e.survey_date=$2::date AND COALESCE(NULLIF(replace(btrim(e.event_time),'-',':'),''),'na')=$3 AND e.depth_m=$4)`, input.SiteID, input.SurveyDate, input.EventTime, input.DepthM).Scan(&duplicate); err != nil {
		return service.ReefDataDetail{}, err
	}
	if duplicate {
		return service.ReefDataDetail{}, fmt.Errorf("%w: 同樣點、日期、時間及深度的氣瓶已存在", service.ErrConflict)
	}
	var surveyID int
	err = r.db.QueryRow(ctx, `
		INSERT INTO survey (site_id, start_date, end_date, label)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (site_id, start_date) DO UPDATE SET end_date=GREATEST(survey.end_date, EXCLUDED.end_date)
		RETURNING id
	`, input.SiteID, input.StartDate, input.EndDate, input.Label).Scan(&surveyID)
	if err != nil {
		return service.ReefDataDetail{}, translateError(err)
	}

	var eventID int
	err = r.db.QueryRow(ctx, `
		INSERT INTO event (survey_id, event_id, survey_date, event_time, depth_m, cwa_station_id,activity_id)
		VALUES ($1, $2, $3, $4, $5, $6,$7)
		RETURNING id
	`, surveyID, finalEventID, input.SurveyDate, input.EventTime, input.DepthM, cwaStationID, input.ActivityID).Scan(&eventID)
	if err != nil {
		return service.ReefDataDetail{}, translateError(err)
	}

	if err = saveEventTemperature(ctx, r.db, eventID, temp); err != nil {
		return service.ReefDataDetail{}, err
	}

	m := input.EntryMetadata
	if m.SiteSnapshot == nil {
		var raw []byte
		if err = r.db.QueryRow(ctx, `SELECT site_defaults FROM site WHERE id=$1`, input.SiteID).Scan(&raw); err != nil {
			return service.ReefDataDetail{}, err
		}
		var defaults service.SiteDefaults
		if err = json.Unmarshal(raw, &defaults); err != nil {
			return service.ReefDataDetail{}, err
		}
		m.SiteSnapshot = &defaults
	}
	if err = saveEntryMetadata(ctx, r.db, eventID, nil, m); err != nil {
		return service.ReefDataDetail{}, err
	}

	for _, method := range input.Methods {
		var transectID int
		err = r.db.QueryRow(ctx, `
			INSERT INTO transect (event_id, method, depth_m, survey_date, start_time, water_temp_c)
			VALUES ($1, $2, $3, $4, $5, $6)
			RETURNING id
		`, finalEventID, method, input.DepthM, input.SurveyDate, input.EventTime, waterTemp).Scan(&transectID)
		if err != nil {
			return service.ReefDataDetail{}, translateError(err)
		}

		if method == "belt_fish" {
			if _, err = r.db.Exec(ctx, `UPDATE transect SET fish_size_mode=$2,entry_format='reefcheck-web-v5' WHERE id=$1`, transectID, input.FishSizeMode); err != nil {
				return service.ReefDataDetail{}, err
			}
		}
		if method == "line" {
			for seg := 1; seg <= 4; seg++ {
				baseM := float64((seg - 1) * 25)
				for i := 0; i < 40; i++ {
					posM := baseM + float64(i)*0.5
					_, err = r.db.Exec(ctx, `
						INSERT INTO substrate_point (transect_id, segment, position_m, substrate_code, substrate_layer)
						VALUES ($1, $2, $3, 'NA', 'surface')
					`, transectID, seg, posM)
					if err != nil {
						return service.ReefDataDetail{}, translateError(err)
					}
				}
				_, err = r.db.Exec(ctx, `
					INSERT INTO substrate_bleaching (transect_id, segment, hc_bleached_count, sc_bleached_count,hc_record_status,sc_record_status)
 VALUES ($1, $2, 0, 0,'not_recorded','not_recorded')
				`, transectID, seg)
				if err != nil {
					return service.ReefDataDetail{}, translateError(err)
				}
			}
		} else if method == "belt_fish" {
			taxaRows, err := r.db.Query(ctx, `SELECT x.id FROM taxon x JOIN reef_entry_required_taxon r ON r.taxon_id=x.id AND r.template_format='reefcheck-web-v5' WHERE x.taxon_group='fish' AND x.is_active AND NOT x.is_aggregate AND reef_fish_taxon_matches_mode(x.id,$1,'reefcheck-web-v5') ORDER BY x.sort_order,x.id`, input.FishSizeMode)
			if err != nil {
				return service.ReefDataDetail{}, translateError(err)
			}
			var taxaIDs []int
			for taxaRows.Next() {
				var tid int
				if err := taxaRows.Scan(&tid); err == nil {
					taxaIDs = append(taxaIDs, tid)
				}
			}
			taxaRows.Close()
			for _, tid := range taxaIDs {
				for seg := 1; seg <= 4; seg++ {
					_, _ = r.db.Exec(ctx, `
						INSERT INTO belt_observation (transect_id, taxon_id, segment, count,record_status)
 VALUES ($1, $2, $3, 0,'not_recorded')
					`, transectID, tid, seg)
				}
			}
		} else if method == "belt_invert" {
			taxaRows, err := r.db.Query(ctx, `SELECT id FROM taxon WHERE taxon_group IN ('invert', 'rare') AND is_active AND NOT is_aggregate ORDER BY sort_order, id`)
			if err != nil {
				return service.ReefDataDetail{}, translateError(err)
			}
			var taxaIDs []int
			for taxaRows.Next() {
				var tid int
				if err := taxaRows.Scan(&tid); err == nil {
					taxaIDs = append(taxaIDs, tid)
				}
			}
			taxaRows.Close()
			for _, tid := range taxaIDs {
				for seg := 1; seg <= 4; seg++ {
					_, _ = r.db.Exec(ctx, `
						INSERT INTO belt_observation (transect_id, taxon_id, segment, count,record_status)
 VALUES ($1, $2, $3, 0,'not_recorded')
					`, transectID, tid, seg)
				}
			}
			impactRows, err := r.db.Query(ctx, `SELECT id FROM impact_type WHERE is_active ORDER BY sort_order, id`)
			if err != nil {
				return service.ReefDataDetail{}, translateError(err)
			}
			var impactIDs []int
			for impactRows.Next() {
				var iid int
				if err := impactRows.Scan(&iid); err == nil {
					impactIDs = append(impactIDs, iid)
				}
			}
			impactRows.Close()
			for _, iid := range impactIDs {
				for seg := 1; seg <= 4; seg++ {
					_, _ = r.db.Exec(ctx, `
						INSERT INTO impact_observation (transect_id, impact_type_id, segment, raw_value,record_status)
 VALUES ($1, $2, $3, 0,'not_recorded')
					`, transectID, iid, seg)
				}
			}
		}
	}

	return r.Event(ctx, eventID)
}

func (r ReefDataRepository) DeleteEvent(ctx context.Context, id int) (service.ReefDataDetail, error) {
	detail, err := r.Event(ctx, id)
	if err != nil {
		return detail, err
	}
	if detail.Event.PublicationStatus == "published" {
		return detail, fmt.Errorf("%w: 已發布場次請先封存，不能直接刪除", service.ErrConflict)
	}
	var surveyID int
	err = r.db.QueryRow(ctx, `SELECT survey_id FROM event WHERE id=$1`, id).Scan(&surveyID)
	if err != nil {
		return detail, translateError(err)
	}
	tag, err := r.db.Exec(ctx, `DELETE FROM event WHERE id=$1`, id)
	if err != nil {
		return detail, translateError(err)
	}
	if tag.RowsAffected() == 0 {
		return detail, service.ErrNotFound
	}
	var remaining int
	_ = r.db.QueryRow(ctx, `SELECT count(*) FROM event WHERE survey_id=$1`, surveyID).Scan(&remaining)
	if remaining == 0 {
		_, _ = r.db.Exec(ctx, `DELETE FROM survey WHERE id=$1`, surveyID)
	}
	return detail, nil
}

func (r ReefDataRepository) Sites(ctx context.Context) ([]service.ReefDataSite, error) {
	rows, err := r.db.Query(ctx, `
		SELECT s.id, s.name_zh, COALESCE(s.name_en, ''), COALESCE(s.region, ''), COALESCE(s.county, ''),
		       COALESCE(s.location, ''), s.latitude, s.longitude, s.is_active, s.cwa_station_id, cwa.name_zh, s.cwa_station_source,s.cwa_station_updated_at,s.cwa_station_updated_by::text, COALESCE(s.site_code, ''), s.reef_location_id, COALESCE((SELECT name FROM reef_location WHERE id=s.reef_location_id),''), s.cwa_air_station_id, (SELECT name_zh FROM cwa_air_station WHERE id=s.cwa_air_station_id), s.cwa_air_station_source,s.cwa_air_station_updated_at,s.cwa_air_station_updated_by::text,
 ARRAY(SELECT location_id FROM reef_location_site WHERE site_id=s.id ORDER BY location_id),
 COALESCE((SELECT jsonb_agg(jsonb_build_object('id',l.id,'name',l.name) ORDER BY l.id) FROM reef_location_site m JOIN reef_location l ON l.id=m.location_id WHERE m.site_id=s.id),'[]'::jsonb),s.historical_aliases,s.site_defaults,s.is_approved
		FROM site s
		LEFT JOIN cwa_marine_station cwa ON cwa.id = s.cwa_station_id
		WHERE s.is_active ORDER BY s.name_zh
	`)
	if err != nil {
		return nil, translateError(err)
	}
	defer rows.Close()
	var out []service.ReefDataSite
	for rows.Next() {
		var s service.ReefDataSite
		var stID, stName sql.NullString
		if err := rows.Scan(&s.ID, &s.NameZH, &s.NameEN, &s.Region, &s.County, &s.Location, &s.Latitude, &s.Longitude, &s.IsActive, &stID, &stName, &s.CWAStationSource, &s.CWAStationUpdatedAt, &s.CWAStationUpdatedBy, &s.SiteCode, &s.ReefLocationID, &s.ReefLocationName, &s.CWAAirStationID, &s.CWAAirStationName, &s.CWAAirStationSource, &s.CWAAirStationUpdatedAt, &s.CWAAirStationUpdatedBy, &s.ReefLocationIDs, &s.ReefLocations, &s.HistoricalAliases, &s.SiteDefaults, &s.IsApproved); err != nil {
			return nil, err
		}
		if stID.Valid {
			s.CWAStationID = &stID.String
		}
		if stName.Valid {
			s.CWAStationName = &stName.String
		}
		out = append(out, s)
	}
	return out, translateError(rows.Err())
}

func (r ReefDataRepository) Users(ctx context.Context) ([]service.ReefDataUser, error) {
	rows, err := r.db.Query(ctx, `SELECT id, email, name, role FROM users WHERE status = 'active' ORDER BY email`)
	if err != nil {
		return nil, translateError(err)
	}
	defer rows.Close()
	var out []service.ReefDataUser
	for rows.Next() {
		var u service.ReefDataUser
		if err := rows.Scan(&u.ID, &u.Email, &u.Name, &u.Role); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, translateError(rows.Err())
}

func (r ReefDataRepository) Divers(ctx context.Context) ([]service.ReefDataDiver, error) {
	rows, err := r.db.Query(ctx, `SELECT d.id, COALESCE(d.name_zh, ''), COALESCE(d.name_en, ''), COALESCE(d.reef_check_code, ''), d.user_id, COALESCE(u.email, ''), d.is_active FROM diver d LEFT JOIN users u ON u.id = d.user_id WHERE d.is_active ORDER BY d.name_zh, d.name_en`)
	if err != nil {
		return nil, translateError(err)
	}
	defer rows.Close()
	var out []service.ReefDataDiver
	for rows.Next() {
		var d service.ReefDataDiver
		if err := rows.Scan(&d.ID, &d.NameZH, &d.NameEN, &d.ReefCheckCode, &d.UserID, &d.UserEmail, &d.IsActive); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, translateError(rows.Err())
}

func (r ReefDataRepository) AddParticipant(ctx context.Context, transectID int, p service.ReefDataParticipantInput) error {
	if err := r.requireUnpublishedTransect(ctx, transectID); err != nil {
		return err
	}
	diverID := 0
	if p.DiverID != nil && *p.DiverID > 0 {
		diverID = *p.DiverID
		if p.UserID != nil {
			_, _ = r.db.Exec(ctx, `UPDATE diver SET user_id=$2 WHERE id=$1 AND user_id IS NULL`, diverID, p.UserID)
		}
	} else if p.UserID != nil {
		err := r.db.QueryRow(ctx, `SELECT id FROM diver WHERE user_id=$1`, p.UserID).Scan(&diverID)
		if err != nil {
			var name, email string
			if err := r.db.QueryRow(ctx, `SELECT name, email FROM users WHERE id=$1`, p.UserID).Scan(&name, &email); err != nil {
				return translateError(err)
			}
			displayName := p.NameZH
			if displayName == "" {
				displayName = name
			}
			if displayName == "" {
				displayName = email
			}
			err = r.db.QueryRow(ctx, `INSERT INTO diver (name_zh, user_id) VALUES ($1, $2) RETURNING id`, displayName, p.UserID).Scan(&diverID)
			if err != nil {
				return translateError(err)
			}
		}
	} else if p.NameZH != "" || p.NameEN != "" {
		err := r.db.QueryRow(ctx, `INSERT INTO diver (name_zh, name_en, reef_check_code) VALUES (NULLIF($1, ''), NULLIF($2, ''), NULLIF($3, '')) RETURNING id`, p.NameZH, p.NameEN, p.ReefCheckCode).Scan(&diverID)
		if err != nil {
			return translateError(err)
		}
	}
	if diverID == 0 {
		return fmt.Errorf("%w: 請指定潛水員或使用者", service.ErrValidation)
	}
	role := p.Role
	if role == "" {
		role = "member"
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO transect_participant (transect_id, diver_id, user_id, role)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (transect_id, diver_id, role) DO UPDATE SET user_id=EXCLUDED.user_id
	`, transectID, diverID, p.UserID, role)
	return translateError(err)
}

func (r ReefDataRepository) ParticipantSnapshot(ctx context.Context, id int) (json.RawMessage, error) {
	var raw json.RawMessage
	err := r.db.QueryRow(ctx, `SELECT to_jsonb(p) FROM transect_participant p WHERE id=$1 FOR UPDATE`, id).Scan(&raw)
	return raw, translateError(err)
}

func (r ReefDataRepository) RemoveParticipant(ctx context.Context, participantID int) error {
	var tid int
	if err := r.db.QueryRow(ctx, `SELECT transect_id FROM transect_participant WHERE id=$1`, participantID).Scan(&tid); err != nil {
		return translateError(err)
	}
	if err := r.requireUnpublishedTransect(ctx, tid); err != nil {
		return err
	}
	tag, err := r.db.Exec(ctx, `DELETE FROM transect_participant WHERE id=$1`, participantID)
	if err != nil {
		return translateError(err)
	}
	if tag.RowsAffected() == 0 {
		return service.ErrNotFound
	}
	return nil
}

func isForeignKeyError(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503"
}

func (r ReefDataRepository) ListDivers(ctx context.Context) ([]service.ReefDataDiver, error) {
	rows, err := r.db.Query(ctx, `
		SELECT d.id, COALESCE(d.name_zh, ''), COALESCE(d.name_en, ''), COALESCE(d.reef_check_code, ''), d.user_id, COALESCE(u.email, ''), d.is_active
		FROM diver d
		LEFT JOIN users u ON u.id = d.user_id
		ORDER BY d.id DESC
	`)
	if err != nil {
		return nil, translateError(err)
	}
	defer rows.Close()
	var out []service.ReefDataDiver
	for rows.Next() {
		var d service.ReefDataDiver
		if err := rows.Scan(&d.ID, &d.NameZH, &d.NameEN, &d.ReefCheckCode, &d.UserID, &d.UserEmail, &d.IsActive); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, translateError(rows.Err())
}

func (r ReefDataRepository) GetDiver(ctx context.Context, id int) (service.ReefDataDiver, error) {
	var d service.ReefDataDiver
	err := r.db.QueryRow(ctx, `
		SELECT d.id, COALESCE(d.name_zh, ''), COALESCE(d.name_en, ''), COALESCE(d.reef_check_code, ''), d.user_id, COALESCE(u.email, ''), d.is_active
		FROM diver d
		LEFT JOIN users u ON u.id = d.user_id
		WHERE d.id = $1
	`, id).Scan(&d.ID, &d.NameZH, &d.NameEN, &d.ReefCheckCode, &d.UserID, &d.UserEmail, &d.IsActive)
	return d, translateError(err)
}

func (r ReefDataRepository) CreateDiver(ctx context.Context, input service.ReefDataDiverInput) (service.ReefDataDiver, error) {
	nameZH := strings.TrimSpace(input.NameZH)
	nameEN := strings.TrimSpace(input.NameEN)
	if nameZH == "" && nameEN == "" {
		return service.ReefDataDiver{}, fmt.Errorf("%w: 中文姓名與英文姓名至少需填寫一項", service.ErrValidation)
	}
	isActive := true
	if input.IsActive != nil {
		isActive = *input.IsActive
	}
	var id int
	err := r.db.QueryRow(ctx, `
		INSERT INTO diver (name_zh, name_en, reef_check_code, user_id, is_active)
		VALUES (NULLIF($1, ''), NULLIF($2, ''), NULLIF($3, ''), $4, $5)
		RETURNING id
	`, nameZH, nameEN, strings.TrimSpace(input.ReefCheckCode), input.UserID, isActive).Scan(&id)
	if err != nil {
		return service.ReefDataDiver{}, translateError(err)
	}
	return r.GetDiver(ctx, id)
}

func (r ReefDataRepository) UpdateDiver(ctx context.Context, id int, input service.ReefDataDiverInput) (service.ReefDataDiver, error) {
	existing, err := r.GetDiver(ctx, id)
	if err != nil {
		return service.ReefDataDiver{}, err
	}
	nameZH := strings.TrimSpace(input.NameZH)
	nameEN := strings.TrimSpace(input.NameEN)
	if nameZH == "" && nameEN == "" {
		nameZH = existing.NameZH
		nameEN = existing.NameEN
	}
	if nameZH == "" && nameEN == "" {
		return service.ReefDataDiver{}, fmt.Errorf("%w: 中文姓名與英文姓名至少需填寫一項", service.ErrValidation)
	}
	isActive := existing.IsActive
	if input.IsActive != nil {
		isActive = *input.IsActive
	}
	userID := input.UserID
	if userID == nil {
		userID = existing.UserID
	}
	_, err = r.db.Exec(ctx, `
		UPDATE diver
		SET name_zh = NULLIF($2, ''),
			name_en = NULLIF($3, ''),
			reef_check_code = NULLIF($4, ''),
			user_id = $5,
			is_active = $6
		WHERE id = $1
	`, id, nameZH, nameEN, strings.TrimSpace(input.ReefCheckCode), userID, isActive)
	if err != nil {
		return service.ReefDataDiver{}, translateError(err)
	}
	return r.GetDiver(ctx, id)
}

func (r ReefDataRepository) DeleteDiver(ctx context.Context, id int) (service.ReefDataDiver, error) {
	existing, err := r.GetDiver(ctx, id)
	if err != nil {
		return service.ReefDataDiver{}, err
	}
	tag, err := r.db.Exec(ctx, `DELETE FROM diver WHERE id = $1`, id)
	if err != nil {
		if isForeignKeyError(err) {
			if _, sErr := r.db.Exec(ctx, `UPDATE diver SET is_active = false WHERE id = $1`, id); sErr != nil {
				return service.ReefDataDiver{}, translateError(sErr)
			}
			existing.IsActive = false
			return existing, nil
		}
		return service.ReefDataDiver{}, translateError(err)
	}
	if tag.RowsAffected() == 0 {
		return service.ReefDataDiver{}, service.ErrNotFound
	}
	return existing, nil
}

func (r ReefDataRepository) ListSites(ctx context.Context) ([]service.ReefDataSite, error) {
	rows, err := r.db.Query(ctx, `
		SELECT s.id, s.name_zh, COALESCE(s.name_en, ''), COALESCE(s.region, ''), COALESCE(s.county, ''),
		       COALESCE(s.location, ''), s.latitude, s.longitude, s.is_active, s.cwa_station_id, cwa.name_zh, s.cwa_station_source,s.cwa_station_updated_at,s.cwa_station_updated_by::text, COALESCE(s.site_code, ''), s.reef_location_id, COALESCE((SELECT name FROM reef_location WHERE id=s.reef_location_id),''), s.cwa_air_station_id, (SELECT name_zh FROM cwa_air_station WHERE id=s.cwa_air_station_id), s.cwa_air_station_source,s.cwa_air_station_updated_at,s.cwa_air_station_updated_by::text,
 ARRAY(SELECT location_id FROM reef_location_site WHERE site_id=s.id ORDER BY location_id),
 COALESCE((SELECT jsonb_agg(jsonb_build_object('id',l.id,'name',l.name) ORDER BY l.id) FROM reef_location_site m JOIN reef_location l ON l.id=m.location_id WHERE m.site_id=s.id),'[]'::jsonb),s.historical_aliases,s.site_defaults,s.is_approved
		FROM site s
		LEFT JOIN cwa_marine_station cwa ON cwa.id = s.cwa_station_id
		ORDER BY s.id DESC
	`)
	if err != nil {
		return nil, translateError(err)
	}
	defer rows.Close()
	var out []service.ReefDataSite
	for rows.Next() {
		var s service.ReefDataSite
		var stID, stName sql.NullString
		if err := rows.Scan(&s.ID, &s.NameZH, &s.NameEN, &s.Region, &s.County, &s.Location, &s.Latitude, &s.Longitude, &s.IsActive, &stID, &stName, &s.CWAStationSource, &s.CWAStationUpdatedAt, &s.CWAStationUpdatedBy, &s.SiteCode, &s.ReefLocationID, &s.ReefLocationName, &s.CWAAirStationID, &s.CWAAirStationName, &s.CWAAirStationSource, &s.CWAAirStationUpdatedAt, &s.CWAAirStationUpdatedBy, &s.ReefLocationIDs, &s.ReefLocations, &s.HistoricalAliases, &s.SiteDefaults, &s.IsApproved); err != nil {
			return nil, err
		}
		if stID.Valid {
			s.CWAStationID = &stID.String
		}
		if stName.Valid {
			s.CWAStationName = &stName.String
		}
		out = append(out, s)
	}
	return out, translateError(rows.Err())
}

func (r ReefDataRepository) GetSite(ctx context.Context, id int) (service.ReefDataSite, error) {
	var s service.ReefDataSite
	var stID, stName sql.NullString
	err := r.db.QueryRow(ctx, `
		SELECT s.id, s.name_zh, COALESCE(s.name_en, ''), COALESCE(s.region, ''), COALESCE(s.county, ''),
		       COALESCE(s.location, ''), s.latitude, s.longitude, s.is_active, s.cwa_station_id, cwa.name_zh, s.cwa_station_source,s.cwa_station_updated_at,s.cwa_station_updated_by::text, COALESCE(s.site_code, ''), s.reef_location_id, COALESCE((SELECT name FROM reef_location WHERE id=s.reef_location_id),''), s.cwa_air_station_id, (SELECT name_zh FROM cwa_air_station WHERE id=s.cwa_air_station_id), s.cwa_air_station_source,s.cwa_air_station_updated_at,s.cwa_air_station_updated_by::text,
 ARRAY(SELECT location_id FROM reef_location_site WHERE site_id=s.id ORDER BY location_id),
 COALESCE((SELECT jsonb_agg(jsonb_build_object('id',l.id,'name',l.name) ORDER BY l.id) FROM reef_location_site m JOIN reef_location l ON l.id=m.location_id WHERE m.site_id=s.id),'[]'::jsonb),s.historical_aliases,s.site_defaults,s.is_approved
		FROM site s
		LEFT JOIN cwa_marine_station cwa ON cwa.id = s.cwa_station_id
		WHERE s.id = $1
	`, id).Scan(&s.ID, &s.NameZH, &s.NameEN, &s.Region, &s.County, &s.Location, &s.Latitude, &s.Longitude, &s.IsActive, &stID, &stName, &s.CWAStationSource, &s.CWAStationUpdatedAt, &s.CWAStationUpdatedBy, &s.SiteCode, &s.ReefLocationID, &s.ReefLocationName, &s.CWAAirStationID, &s.CWAAirStationName, &s.CWAAirStationSource, &s.CWAAirStationUpdatedAt, &s.CWAAirStationUpdatedBy, &s.ReefLocationIDs, &s.ReefLocations, &s.HistoricalAliases, &s.SiteDefaults, &s.IsApproved)
	if err != nil {
		return s, translateError(err)
	}
	if stID.Valid {
		s.CWAStationID = &stID.String
	}
	if stName.Valid {
		s.CWAStationName = &stName.String
	}
	return s, nil
}

func (r ReefDataRepository) createSite(ctx context.Context, input service.ReefDataSiteInput) (service.ReefDataSite, error) {
	siteCode := ""
	if input.SiteCode != nil {
		siteCode = strings.TrimSpace(*input.SiteCode)
	}
	if err := service.ValidateSiteCode(siteCode); err != nil {
		return service.ReefDataSite{}, err
	}

	nameZH := strings.TrimSpace(input.NameZH)
	if nameZH == "" {
		return service.ReefDataSite{}, fmt.Errorf("%w: 樣點中文名稱不能為空", service.ErrValidation)
	}
	isActive := true
	if input.IsActive != nil {
		isActive = *input.IsActive
	}
	var id int
	err := r.db.QueryRow(ctx, `
		INSERT INTO site (region, county, location, name_zh, name_en, latitude, longitude, is_active, cwa_station_id,cwa_station_source,cwa_station_updated_at,cwa_station_updated_by,site_code,reef_location_id,cwa_air_station_id,cwa_air_station_source,cwa_air_station_updated_at,cwa_air_station_updated_by)
		VALUES (NULLIF($1, ''), NULLIF($2, ''), NULLIF($3, ''), $4, NULLIF($5, ''), $6, $7, $8, NULLIF($9, ''),CASE WHEN $9::text IS NULL THEN 'unknown' ELSE 'manual' END,CASE WHEN $9::text IS NOT NULL THEN now() END,NULLIF($10,'')::uuid,NULLIF($11,''),NULLIF($12,0),NULLIF($13,''),CASE WHEN $13::text IS NULL THEN 'unknown' ELSE 'manual' END,CASE WHEN $13::text IS NOT NULL THEN clock_timestamp() END,CASE WHEN $13::text IS NOT NULL THEN NULLIF($10,'')::uuid END)
		RETURNING id
	`, strings.TrimSpace(input.Region), strings.TrimSpace(input.County), strings.TrimSpace(input.Location), nameZH, strings.TrimSpace(input.NameEN), input.Latitude, input.Longitude, isActive, input.CWAStationID, input.CWAStationUpdatedBy, siteCode, input.ReefLocationID, input.CWAAirStationID).Scan(&id)
	if err != nil {
		return service.ReefDataSite{}, translateError(err)
	}
	return r.GetSite(ctx, id)
}

func (r ReefDataRepository) updateSite(ctx context.Context, id int, input service.ReefDataSiteInput) (service.ReefDataSite, error) {
	existing, err := r.GetSite(ctx, id)
	if err != nil {
		return service.ReefDataSite{}, err
	}
	siteCode := existing.SiteCode
	if input.SiteCode != nil {
		siteCode = strings.TrimSpace(*input.SiteCode)
	}
	if err := service.ValidateSiteCode(siteCode); err != nil {
		return service.ReefDataSite{}, err
	}

	nameZH := strings.TrimSpace(input.NameZH)
	if nameZH == "" {
		nameZH = existing.NameZH
	}
	nameEN := strings.TrimSpace(input.NameEN)
	if nameEN == "" {
		nameEN = existing.NameEN
	}
	isActive := existing.IsActive
	if input.IsActive != nil {
		isActive = *input.IsActive
	}
	cwaStationID := input.CWAStationID
	if cwaStationID == nil {
		cwaStationID = existing.CWAStationID
	}
	latitude := input.Latitude
	if latitude == nil {
		latitude = existing.Latitude
	}
	longitude := input.Longitude
	if longitude == nil {
		longitude = existing.Longitude
	}
	_, err = r.db.Exec(ctx, `
		UPDATE site
		SET region = NULLIF($2, ''),
			county = NULLIF($3, ''),
			location = NULLIF($4, ''),
			name_zh = $5,
			name_en = NULLIF($6, ''),
			latitude = $7,
			longitude = $8,
			is_active = $9,
			cwa_station_id = NULLIF($10, ''),
 cwa_station_source=CASE WHEN $11 THEN 'manual' ELSE cwa_station_source END,
 cwa_station_updated_at=CASE WHEN $11 THEN clock_timestamp() ELSE cwa_station_updated_at END,
 cwa_station_updated_by=CASE WHEN $11 THEN NULLIF($12,'')::uuid ELSE cwa_station_updated_by END,
 site_code=NULLIF($13,''),
 reef_location_id=CASE WHEN $14::int IS NULL THEN reef_location_id ELSE NULLIF($14,0) END,
 cwa_air_station_id=CASE WHEN $15::text IS NULL THEN cwa_air_station_id ELSE NULLIF($15,'') END,
 cwa_air_station_source=CASE WHEN $15::text IS NULL THEN cwa_air_station_source ELSE 'manual' END,
 cwa_air_station_updated_at=CASE WHEN $15::text IS NULL THEN cwa_air_station_updated_at ELSE clock_timestamp() END,
 cwa_air_station_updated_by=CASE WHEN $15::text IS NULL THEN cwa_air_station_updated_by ELSE NULLIF($12,'')::uuid END
		WHERE id = $1
	`, id, strings.TrimSpace(input.Region), strings.TrimSpace(input.County), strings.TrimSpace(input.Location), nameZH, nameEN, latitude, longitude, isActive, cwaStationID, input.CWAStationID != nil, input.CWAStationUpdatedBy, siteCode, input.ReefLocationID, input.CWAAirStationID)
	if err != nil {
		return service.ReefDataSite{}, translateError(err)
	}
	return r.GetSite(ctx, id)
}

func (r ReefDataRepository) DeleteSite(ctx context.Context, id int) (service.ReefDataSite, error) {
	existing, err := r.GetSite(ctx, id)
	if err != nil {
		return service.ReefDataSite{}, err
	}
	tag, err := r.db.Exec(ctx, `DELETE FROM site WHERE id = $1`, id)
	if err != nil {
		if isForeignKeyError(err) {
			if _, sErr := r.db.Exec(ctx, `UPDATE site SET is_active = false WHERE id = $1`, id); sErr != nil {
				return service.ReefDataSite{}, translateError(sErr)
			}
			existing.IsActive = false
			return existing, nil
		}
		return service.ReefDataSite{}, translateError(err)
	}
	if tag.RowsAffected() == 0 {
		return service.ReefDataSite{}, service.ErrNotFound
	}
	return existing, nil
}

func (r ReefDataRepository) ListTaxa(ctx context.Context) ([]service.ReefDataTaxon, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, taxon_group::text, name_zh, COALESCE(name_en, ''), COALESCE(size_class, ''), is_aggregate, COALESCE(aggregate_of, ''), sort_order, is_active
		FROM taxon
		ORDER BY sort_order, id
	`)
	if err != nil {
		return nil, translateError(err)
	}
	defer rows.Close()
	var out []service.ReefDataTaxon
	for rows.Next() {
		var t service.ReefDataTaxon
		if err := rows.Scan(&t.ID, &t.TaxonGroup, &t.NameZH, &t.NameEN, &t.SizeClass, &t.IsAggregate, &t.AggregateOf, &t.SortOrder, &t.IsActive); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, translateError(rows.Err())
}

func (r ReefDataRepository) GetTaxon(ctx context.Context, id int) (service.ReefDataTaxon, error) {
	var t service.ReefDataTaxon
	err := r.db.QueryRow(ctx, `
		SELECT id, taxon_group::text, name_zh, COALESCE(name_en, ''), COALESCE(size_class, ''), is_aggregate, COALESCE(aggregate_of, ''), sort_order, is_active
		FROM taxon
		WHERE id = $1
	`, id).Scan(&t.ID, &t.TaxonGroup, &t.NameZH, &t.NameEN, &t.SizeClass, &t.IsAggregate, &t.AggregateOf, &t.SortOrder, &t.IsActive)
	return t, translateError(err)
}

func (r ReefDataRepository) CreateTaxon(ctx context.Context, input service.ReefDataTaxonInput) (service.ReefDataTaxon, error) {
	nameZH := strings.TrimSpace(input.NameZH)
	if nameZH == "" {
		return service.ReefDataTaxon{}, fmt.Errorf("%w: 物種中文名稱不能為空", service.ErrValidation)
	}
	group := strings.TrimSpace(input.TaxonGroup)
	if group != "fish" && group != "invert" && group != "rare" {
		return service.ReefDataTaxon{}, fmt.Errorf("%w: taxon_group 必須為 fish, invert 或 rare", service.ErrValidation)
	}
	isAggregate := false
	if input.IsAggregate != nil {
		isAggregate = *input.IsAggregate
	}
	sortOrder := 0
	if input.SortOrder != nil {
		sortOrder = *input.SortOrder
	}
	isActive := true
	if input.IsActive != nil {
		isActive = *input.IsActive
	}
	var id int
	err := r.db.QueryRow(ctx, `
		INSERT INTO taxon (taxon_group, name_zh, name_en, size_class, is_aggregate, aggregate_of, sort_order, is_active)
		VALUES ($1::taxon_group, $2, NULLIF($3, ''), NULLIF($4, ''), $5, NULLIF($6, ''), $7, $8)
		RETURNING id
	`, group, nameZH, strings.TrimSpace(input.NameEN), strings.TrimSpace(input.SizeClass), isAggregate, strings.TrimSpace(input.AggregateOf), sortOrder, isActive).Scan(&id)
	if err != nil {
		return service.ReefDataTaxon{}, translateError(err)
	}
	return r.GetTaxon(ctx, id)
}

func (r ReefDataRepository) UpdateTaxon(ctx context.Context, id int, input service.ReefDataTaxonInput) (service.ReefDataTaxon, error) {
	existing, err := r.GetTaxon(ctx, id)
	if err != nil {
		return service.ReefDataTaxon{}, err
	}
	nameZH := strings.TrimSpace(input.NameZH)
	if nameZH == "" {
		nameZH = existing.NameZH
	}
	group := strings.TrimSpace(input.TaxonGroup)
	if group == "" {
		group = existing.TaxonGroup
	}
	if group != "fish" && group != "invert" && group != "rare" {
		return service.ReefDataTaxon{}, fmt.Errorf("%w: taxon_group 必須為 fish, invert 或 rare", service.ErrValidation)
	}
	isAggregate := existing.IsAggregate
	if input.IsAggregate != nil {
		isAggregate = *input.IsAggregate
	}
	sortOrder := existing.SortOrder
	if input.SortOrder != nil {
		sortOrder = *input.SortOrder
	}
	isActive := existing.IsActive
	if input.IsActive != nil {
		isActive = *input.IsActive
	}
	_, err = r.db.Exec(ctx, `
		UPDATE taxon
		SET taxon_group = $2::taxon_group,
			name_zh = $3,
			name_en = NULLIF($4, ''),
			size_class = NULLIF($5, ''),
			is_aggregate = $6,
			aggregate_of = NULLIF($7, ''),
			sort_order = $8,
			is_active = $9
		WHERE id = $1
	`, id, group, nameZH, strings.TrimSpace(input.NameEN), strings.TrimSpace(input.SizeClass), isAggregate, strings.TrimSpace(input.AggregateOf), sortOrder, isActive)
	if err != nil {
		return service.ReefDataTaxon{}, translateError(err)
	}
	return r.GetTaxon(ctx, id)
}

func (r ReefDataRepository) DeleteTaxon(ctx context.Context, id int) (service.ReefDataTaxon, error) {
	existing, err := r.GetTaxon(ctx, id)
	if err != nil {
		return service.ReefDataTaxon{}, err
	}
	tag, err := r.db.Exec(ctx, `DELETE FROM taxon WHERE id = $1`, id)
	if err != nil {
		if isForeignKeyError(err) {
			if _, sErr := r.db.Exec(ctx, `UPDATE taxon SET is_active = false WHERE id = $1`, id); sErr != nil {
				return service.ReefDataTaxon{}, translateError(sErr)
			}
			existing.IsActive = false
			return existing, nil
		}
		return service.ReefDataTaxon{}, translateError(err)
	}
	if tag.RowsAffected() == 0 {
		return service.ReefDataTaxon{}, service.ErrNotFound
	}
	return existing, nil
}

func (r ReefDataRepository) ListSubstrateTypes(ctx context.Context) ([]service.ReefDataSubstrateType, error) {
	rows, err := r.db.Query(ctx, `
		SELECT code, numeric_code, name_zh, name_en, sort_order, is_active
		FROM substrate_type
		ORDER BY sort_order, numeric_code
	`)
	if err != nil {
		return nil, translateError(err)
	}
	defer rows.Close()
	var out []service.ReefDataSubstrateType
	for rows.Next() {
		var s service.ReefDataSubstrateType
		if err := rows.Scan(&s.Code, &s.NumericCode, &s.NameZH, &s.NameEN, &s.SortOrder, &s.IsActive); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, translateError(rows.Err())
}

func (r ReefDataRepository) GetSubstrateType(ctx context.Context, code string) (service.ReefDataSubstrateType, error) {
	var s service.ReefDataSubstrateType
	err := r.db.QueryRow(ctx, `
		SELECT code, numeric_code, name_zh, name_en, sort_order, is_active
		FROM substrate_type
		WHERE code = $1
	`, strings.TrimSpace(code)).Scan(&s.Code, &s.NumericCode, &s.NameZH, &s.NameEN, &s.SortOrder, &s.IsActive)
	return s, translateError(err)
}

func (r ReefDataRepository) CreateSubstrateType(ctx context.Context, input service.ReefDataSubstrateTypeInput) (service.ReefDataSubstrateType, error) {
	code := strings.TrimSpace(input.Code)
	if code == "" {
		return service.ReefDataSubstrateType{}, fmt.Errorf("%w: 代碼 (code) 不能為空", service.ErrValidation)
	}
	nameZH := strings.TrimSpace(input.NameZH)
	nameEN := strings.TrimSpace(input.NameEN)
	if nameZH == "" || nameEN == "" {
		return service.ReefDataSubstrateType{}, fmt.Errorf("%w: 中文名稱與英文名稱不能為空", service.ErrValidation)
	}
	numericCode := 0
	if input.NumericCode != nil {
		numericCode = *input.NumericCode
	}
	sortOrder := 0
	if input.SortOrder != nil {
		sortOrder = *input.SortOrder
	}
	isActive := true
	if input.IsActive != nil {
		isActive = *input.IsActive
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO substrate_type (code, numeric_code, name_zh, name_en, sort_order, is_active)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, code, numericCode, nameZH, nameEN, sortOrder, isActive)
	if err != nil {
		return service.ReefDataSubstrateType{}, translateError(err)
	}
	return r.GetSubstrateType(ctx, code)
}

func (r ReefDataRepository) UpdateSubstrateType(ctx context.Context, code string, input service.ReefDataSubstrateTypeInput) (service.ReefDataSubstrateType, error) {
	existing, err := r.GetSubstrateType(ctx, code)
	if err != nil {
		return service.ReefDataSubstrateType{}, err
	}
	nameZH := strings.TrimSpace(input.NameZH)
	if nameZH == "" {
		nameZH = existing.NameZH
	}
	nameEN := strings.TrimSpace(input.NameEN)
	if nameEN == "" {
		nameEN = existing.NameEN
	}
	numericCode := existing.NumericCode
	if input.NumericCode != nil {
		numericCode = *input.NumericCode
	}
	sortOrder := existing.SortOrder
	if input.SortOrder != nil {
		sortOrder = *input.SortOrder
	}
	isActive := existing.IsActive
	if input.IsActive != nil {
		isActive = *input.IsActive
	}
	_, err = r.db.Exec(ctx, `
		UPDATE substrate_type
		SET numeric_code = $2,
			name_zh = $3,
			name_en = $4,
			sort_order = $5,
			is_active = $6
		WHERE code = $1
	`, existing.Code, numericCode, nameZH, nameEN, sortOrder, isActive)
	if err != nil {
		return service.ReefDataSubstrateType{}, translateError(err)
	}
	return r.GetSubstrateType(ctx, existing.Code)
}

func (r ReefDataRepository) DeleteSubstrateType(ctx context.Context, code string) (service.ReefDataSubstrateType, error) {
	existing, err := r.GetSubstrateType(ctx, code)
	if err != nil {
		return service.ReefDataSubstrateType{}, err
	}
	tag, err := r.db.Exec(ctx, `DELETE FROM substrate_type WHERE code = $1`, existing.Code)
	if err != nil {
		if isForeignKeyError(err) {
			if _, sErr := r.db.Exec(ctx, `UPDATE substrate_type SET is_active = false WHERE code = $1`, existing.Code); sErr != nil {
				return service.ReefDataSubstrateType{}, translateError(sErr)
			}
			existing.IsActive = false
			return existing, nil
		}
		return service.ReefDataSubstrateType{}, translateError(err)
	}
	if tag.RowsAffected() == 0 {
		return service.ReefDataSubstrateType{}, service.ErrNotFound
	}
	return existing, nil
}

func (r ReefDataRepository) ListImpactTypes(ctx context.Context) ([]service.ReefDataImpactType, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, impact_group::text, name_zh, COALESCE(name_en, ''), value_type::text, has_raw_count, sort_order, is_active
		FROM impact_type
		ORDER BY sort_order, id
	`)
	if err != nil {
		return nil, translateError(err)
	}
	defer rows.Close()
	var out []service.ReefDataImpactType
	for rows.Next() {
		var i service.ReefDataImpactType
		if err := rows.Scan(&i.ID, &i.ImpactGroup, &i.NameZH, &i.NameEN, &i.ValueType, &i.HasRawCount, &i.SortOrder, &i.IsActive); err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, translateError(rows.Err())
}

func (r ReefDataRepository) GetImpactType(ctx context.Context, id int) (service.ReefDataImpactType, error) {
	var i service.ReefDataImpactType
	err := r.db.QueryRow(ctx, `
		SELECT id, impact_group::text, name_zh, COALESCE(name_en, ''), value_type::text, has_raw_count, sort_order, is_active
		FROM impact_type
		WHERE id = $1
	`, id).Scan(&i.ID, &i.ImpactGroup, &i.NameZH, &i.NameEN, &i.ValueType, &i.HasRawCount, &i.SortOrder, &i.IsActive)
	return i, translateError(err)
}

func (r ReefDataRepository) CreateImpactType(ctx context.Context, input service.ReefDataImpactTypeInput) (service.ReefDataImpactType, error) {
	nameZH := strings.TrimSpace(input.NameZH)
	if nameZH == "" {
		return service.ReefDataImpactType{}, fmt.Errorf("%w: 指標中文名稱不能為空", service.ErrValidation)
	}
	group := strings.TrimSpace(input.ImpactGroup)
	if group != "coral_damage" && group != "trash" && group != "bleaching" && group != "disease" {
		return service.ReefDataImpactType{}, fmt.Errorf("%w: impact_group 必須為 coral_damage, trash, bleaching 或 disease", service.ErrValidation)
	}
	valType := strings.TrimSpace(input.ValueType)
	if valType != "level" && valType != "count" && valType != "percent" {
		return service.ReefDataImpactType{}, fmt.Errorf("%w: value_type 必須為 level, count 或 percent", service.ErrValidation)
	}
	hasRawCount := false
	if input.HasRawCount != nil {
		hasRawCount = *input.HasRawCount
	}
	sortOrder := 0
	if input.SortOrder != nil {
		sortOrder = *input.SortOrder
	}
	isActive := true
	if input.IsActive != nil {
		isActive = *input.IsActive
	}
	var id int
	err := r.db.QueryRow(ctx, `
		INSERT INTO impact_type (impact_group, name_zh, name_en, value_type, has_raw_count, sort_order, is_active)
		VALUES ($1::impact_group, $2, NULLIF($3, ''), $4::impact_value_type, $5, $6, $7)
		RETURNING id
	`, group, nameZH, strings.TrimSpace(input.NameEN), valType, hasRawCount, sortOrder, isActive).Scan(&id)
	if err != nil {
		return service.ReefDataImpactType{}, translateError(err)
	}
	return r.GetImpactType(ctx, id)
}

func (r ReefDataRepository) UpdateImpactType(ctx context.Context, id int, input service.ReefDataImpactTypeInput) (service.ReefDataImpactType, error) {
	existing, err := r.GetImpactType(ctx, id)
	if err != nil {
		return service.ReefDataImpactType{}, err
	}
	nameZH := strings.TrimSpace(input.NameZH)
	if nameZH == "" {
		nameZH = existing.NameZH
	}
	group := strings.TrimSpace(input.ImpactGroup)
	if group == "" {
		group = existing.ImpactGroup
	}
	if group != "coral_damage" && group != "trash" && group != "bleaching" && group != "disease" {
		return service.ReefDataImpactType{}, fmt.Errorf("%w: impact_group 必須為 coral_damage, trash, bleaching 或 disease", service.ErrValidation)
	}
	valType := strings.TrimSpace(input.ValueType)
	if valType == "" {
		valType = existing.ValueType
	}
	if valType != "level" && valType != "count" && valType != "percent" {
		return service.ReefDataImpactType{}, fmt.Errorf("%w: value_type 必須為 level, count 或 percent", service.ErrValidation)
	}
	hasRawCount := existing.HasRawCount
	if input.HasRawCount != nil {
		hasRawCount = *input.HasRawCount
	}
	sortOrder := existing.SortOrder
	if input.SortOrder != nil {
		sortOrder = *input.SortOrder
	}
	isActive := existing.IsActive
	if input.IsActive != nil {
		isActive = *input.IsActive
	}
	_, err = r.db.Exec(ctx, `
		UPDATE impact_type
		SET impact_group = $2::impact_group,
			name_zh = $3,
			name_en = NULLIF($4, ''),
			value_type = $5::impact_value_type,
			has_raw_count = $6,
			sort_order = $7,
			is_active = $8
		WHERE id = $1
	`, id, group, nameZH, strings.TrimSpace(input.NameEN), valType, hasRawCount, sortOrder, isActive)
	if err != nil {
		return service.ReefDataImpactType{}, translateError(err)
	}
	return r.GetImpactType(ctx, id)
}

func (r ReefDataRepository) DeleteImpactType(ctx context.Context, id int) (service.ReefDataImpactType, error) {
	existing, err := r.GetImpactType(ctx, id)
	if err != nil {
		return service.ReefDataImpactType{}, err
	}
	tag, err := r.db.Exec(ctx, `DELETE FROM impact_type WHERE id = $1`, id)
	if err != nil {
		if isForeignKeyError(err) {
			if _, sErr := r.db.Exec(ctx, `UPDATE impact_type SET is_active = false WHERE id = $1`, id); sErr != nil {
				return service.ReefDataImpactType{}, translateError(sErr)
			}
			existing.IsActive = false
			return existing, nil
		}
		return service.ReefDataImpactType{}, translateError(err)
	}
	if tag.RowsAffected() == 0 {
		return service.ReefDataImpactType{}, service.ErrNotFound
	}
	return existing, nil
}

type txStarter interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

func (r ReefDataRepository) Config(ctx context.Context) (service.ReefCheckConfig, error) {
	sites, err := r.ListSites(ctx)
	if err != nil {
		return service.ReefCheckConfig{}, err
	}
	codes, err := r.Codes(ctx)
	if err != nil {
		return service.ReefCheckConfig{}, err
	}
	taxa, err := r.ListTaxa(ctx)
	if err != nil {
		return service.ReefCheckConfig{}, err
	}
	impacts, err := r.ListImpactTypes(ctx)
	if err != nil {
		return service.ReefCheckConfig{}, err
	}
	var boardJSON []byte
	if err := r.db.QueryRow(ctx, `SELECT jsonb_build_object(
 'format','reefcheck-web-v4',
 'taxa',(SELECT jsonb_agg(to_jsonb(x)||jsonb_build_object('entry_row_id',b.row_id) ORDER BY x.sort_order,x.id) FROM reef_entry_required_taxon b JOIN taxon x ON x.id=b.taxon_id WHERE b.template_format='reefcheck-web-v4'),
 'impacts',(SELECT jsonb_agg(to_jsonb(x)||jsonb_build_object('entry_row_id',b.row_id) ORDER BY x.sort_order,x.id) FROM reef_entry_required_impact b JOIN impact_type x ON x.id=b.impact_type_id WHERE b.template_format='reefcheck-web-v4')
)`).Scan(&boardJSON); err != nil {
		return service.ReefCheckConfig{}, err
	}
	var entryBoard service.ReefCheckEntryBoard
	if err := json.Unmarshal(boardJSON, &entryBoard); err != nil {
		return service.ReefCheckConfig{}, err
	}
	var newer service.ReefCheckEntryBoard
	if err := r.db.QueryRow(ctx, `SELECT jsonb_build_object('format','reefcheck-web-v5',
 'taxa',(SELECT jsonb_agg(to_jsonb(x)||jsonb_build_object('entry_row_id',b.row_id) ORDER BY x.sort_order,x.id) FROM reef_entry_required_taxon b JOIN taxon x ON x.id=b.taxon_id WHERE b.template_format='reefcheck-web-v5'),
 'impacts',(SELECT jsonb_agg(to_jsonb(x)||jsonb_build_object('entry_row_id',b.row_id) ORDER BY x.sort_order,x.id) FROM reef_entry_required_impact b JOIN impact_type x ON x.id=b.impact_type_id WHERE b.template_format='reefcheck-web-v5'))`).Scan(&boardJSON); err != nil {
		return service.ReefCheckConfig{}, err
	}
	if err := json.Unmarshal(boardJSON, &newer); err != nil {
		return service.ReefCheckConfig{}, err
	}
	return service.ReefCheckConfig{
		Sites:       sites,
		Codes:       codes,
		Taxa:        taxa,
		Impacts:     impacts,
		EntryBoard:  &entryBoard,
		EntryBoards: map[string]service.ReefCheckEntryBoard{"reefcheck-web-v4": entryBoard, "reefcheck-web-v5": newer},
	}, nil
}

func (r ReefDataRepository) materializeSurvey(ctx context.Context, sub service.ReefCheckSurveySubmission, actor *policy.User, targetID int) (service.ReefCheckSubmissionResult, error) {
	down := []service.ReefCheckSubstratePointInput{}
	if targetID > 0 && sub.Format == "reefcheck-review-v1" {
		surface := []service.ReefCheckSubstratePointInput{}
		for _, p := range sub.SubstratePoints {
			if p.SubstrateLayer == "down" {
				down = append(down, p)
			} else {
				surface = append(surface, p)
			}
		}
		sub.SubstratePoints = surface
	}
	if err := sub.Validate(); err != nil {
		return service.ReefCheckSubmissionResult{}, err
	}
	sub.SubstratePoints = append(sub.SubstratePoints, down...)

	exec := r.db
	if starter, ok := r.db.(txStarter); ok {
		tx, err := starter.Begin(ctx)
		if err != nil {
			return service.ReefCheckSubmissionResult{}, translateError(err)
		}
		defer tx.Rollback(ctx)
		exec = tx
	}

	var activity *service.ReefCheckActivity
	var err error
	if targetID == 0 {
		activity, err = (ReefDataRepository{db: exec}).checkActivityScope(ctx, sub)
	}
	if err != nil {
		return service.ReefCheckSubmissionResult{}, err
	}
	var siteID int
	var siteNameZH, siteNameEN, siteCode string
	var siteStationID *string
	siteZHInput := strings.TrimSpace(sub.Event.SiteNameZH)
	siteENInput := strings.TrimSpace(sub.Event.SiteNameENLookup)

	err = exec.QueryRow(ctx, `
		SELECT id, name_zh, COALESCE(name_en, ''), cwa_station_id, COALESCE(site_code, '')
		FROM site
		WHERE id = $1 AND is_active AND ($2 = '' OR $2 = name_zh) AND ($3 = '' OR LOWER($3) = LOWER(name_en))
		ORDER BY (id = $1) DESC, (name_zh = $2) DESC
		LIMIT 1
	`, sub.Event.SiteID, siteZHInput, siteENInput).Scan(&siteID, &siteNameZH, &siteNameEN, &siteStationID, &siteCode)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
			return service.ReefCheckSubmissionResult{}, fmt.Errorf("%w: 找不到正式樣點，請聯絡管理員", service.ErrValidation)
		}
		return service.ReefCheckSubmissionResult{}, translateError(err)
	}

	cwaStationID := sub.Event.CWAStationID
	if (cwaStationID == nil || *cwaStationID == "") && siteStationID != nil {
		cwaStationID = siteStationID
	}
	normTime := strings.TrimSpace(sub.Event.EventTime)
	if normTime == "" {
		normTime = "na"
	}
	timeForTemp := strings.ReplaceAll(normTime, "-", ":")
	var manualTemp *float64
	for _, t := range sub.Transects {
		if t.WaterTempC != nil {
			manualTemp = t.WaterTempC
			break
		}
	}
	temp, err := resolveEventTemperature(ctx, exec, cwaStationID, sub.Event.SurveyDate, timeForTemp, manualTemp, "")
	if err != nil {
		return service.ReefCheckSubmissionResult{}, err
	}
	var cwaTemp sql.NullFloat64
	if temp.Value != nil {
		cwaTemp = sql.NullFloat64{Float64: *temp.Value, Valid: true}
	}

	var surveyID int
	err = exec.QueryRow(ctx, `
		INSERT INTO survey (site_id, start_date, end_date)
		VALUES ($1, $2, $2)
		ON CONFLICT (site_id, start_date) DO UPDATE SET end_date = GREATEST(survey.end_date, EXCLUDED.end_date)
		RETURNING id
	`, siteID, sub.Event.SurveyDate).Scan(&surveyID)
	if err != nil {
		return service.ReefCheckSubmissionResult{}, translateError(err)
	}

	if _, err = exec.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, fmt.Sprintf("%d:%s:%s:%g", siteID, sub.Event.SurveyDate, timeForTemp, sub.Event.DepthM)); err != nil {
		return service.ReefCheckSubmissionResult{}, err
	}
	var eventDBID int
	var finalEventID string

	var matches int
	if err = exec.QueryRow(ctx, `SELECT count(*) FROM event e JOIN survey s ON s.id=e.survey_id WHERE s.site_id=$1 AND e.survey_date=$2::date AND COALESCE(NULLIF(replace(btrim(e.event_time),'-',':'),''),'na')=$3 AND e.depth_m=$4`, siteID, sub.Event.SurveyDate, timeForTemp, sub.Event.DepthM).Scan(&matches); err != nil {
		return service.ReefCheckSubmissionResult{}, err
	}
	if matches > 1 {
		return service.ReefCheckSubmissionResult{}, fmt.Errorf("%w: 此日期、樣點、氣瓶與深度已有重複場次", service.ErrConflict)
	}
	err = exec.QueryRow(ctx, `SELECT e.id,e.event_id,e.survey_id FROM event e JOIN survey s ON s.id=e.survey_id WHERE s.site_id=$1 AND e.survey_date=$2::date AND COALESCE(NULLIF(replace(btrim(e.event_time),'-',':'),''),'na')=$3 AND e.depth_m=$4`, siteID, sub.Event.SurveyDate, timeForTemp, sub.Event.DepthM).Scan(&eventDBID, &finalEventID, &surveyID)

	if err != nil && !errors.Is(err, pgx.ErrNoRows) && !errors.Is(err, sql.ErrNoRows) {
		return service.ReefCheckSubmissionResult{}, translateError(err)
	}

	if eventDBID != 0 && eventDBID != targetID {
		return service.ReefCheckSubmissionResult{}, fmt.Errorf("%w: 此氣瓶已存在 (%s)，請開啟原紀錄或核對日期、時間與深度", service.ErrConflict, finalEventID)
	}

	if eventDBID == 0 {
		finalEventID, err = service.ReefEventID(siteCode, sub.Event.SurveyDate, normTime, sub.Event.DepthM)
		if err != nil {
			return service.ReefCheckSubmissionResult{}, err
		}

		err = exec.QueryRow(ctx, `
			INSERT INTO event (survey_id, event_id, survey_date, event_time, depth_m, cwa_station_id)
			VALUES ($1, $2, $3, $4, $5, $6)
			RETURNING id
		`, surveyID, finalEventID, sub.Event.SurveyDate, normTime, sub.Event.DepthM, cwaStationID).Scan(&eventDBID)
		if err != nil {
			return service.ReefCheckSubmissionResult{}, translateError(err)
		}
	}

	if err = saveEventTemperature(ctx, exec, eventDBID, temp); err != nil {
		return service.ReefCheckSubmissionResult{}, err
	}

	snapshot, err := json.Marshal(sub)
	if err != nil {
		return service.ReefCheckSubmissionResult{}, err
	}
	if _, err = exec.Exec(ctx, `UPDATE event SET missing_reason=$2,submission_snapshot=$3::jsonb WHERE id=$1`, eventDBID, sub.MissingReason, snapshot); err != nil {
		return service.ReefCheckSubmissionResult{}, err
	}
	var entryConfig any
	if activity != nil {
		entryConfig = activity.ID
		if _, err = exec.Exec(ctx, `UPDATE event SET activity_id=$2 WHERE id=$1`, eventDBID, activity.ActivityID); err != nil {
			return service.ReefCheckSubmissionResult{}, err
		}
	}
	m := sub.EntryMetadata
	if err = resolveAirSource(ctx, exec, &m, siteID, sub.Event.SurveyDate, sub.Event.EventTime); err != nil {
		return service.ReefCheckSubmissionResult{}, err
	}
	if err = saveEntryMetadata(ctx, exec, eventDBID, entryConfig, m); err != nil {
		return service.ReefCheckSubmissionResult{}, err
	}

	methods := make([]string, 0, len(sub.Transects))
	transectMap := make(map[string]int)
	methodMap := make(map[string]int)

	for _, t := range sub.Transects {
		waterTemp := t.WaterTempC
		if waterTemp == nil && cwaTemp.Valid {
			waterTemp = &cwaTemp.Float64
		}
		startTime := strings.TrimSpace(t.StartTime)
		if startTime == "" {
			startTime = normTime
		}
		visibilityMin, visibilityMax := t.VisibilityMinM, t.VisibilityMaxM
		if visibilityMin == nil {
			visibilityMin = t.VisibilityM
		}
		if visibilityMax == nil {
			visibilityMax = t.VisibilityM
		}
		var fishLengthMode any
		if t.Method == "belt_fish" && t.FishSizeMode != "" {
			fishLengthMode = t.FishSizeMode
		}

		var transectID int
		err = exec.QueryRow(ctx, `
			INSERT INTO transect (survey_id, event_id, method, depth_m, survey_date, start_time, water_temp_c, visibility_min_m, visibility_max_m, comments, fish_size_mode)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
			ON CONFLICT (event_id, method) DO UPDATE SET
				survey_date = EXCLUDED.survey_date,
				start_time = COALESCE(NULLIF(EXCLUDED.start_time, ''), transect.start_time),
				water_temp_c = COALESCE(EXCLUDED.water_temp_c, transect.water_temp_c),
				visibility_min_m = COALESCE(EXCLUDED.visibility_min_m, transect.visibility_min_m),
				visibility_max_m = COALESCE(EXCLUDED.visibility_max_m, transect.visibility_max_m),
				comments = COALESCE(NULLIF(EXCLUDED.comments, ''), transect.comments),
				fish_size_mode = COALESCE(EXCLUDED.fish_size_mode, transect.fish_size_mode)
			RETURNING id
		`, surveyID, finalEventID, t.Method, sub.Event.DepthM, sub.Event.SurveyDate, startTime, waterTemp, visibilityMin, visibilityMax, strings.TrimSpace(t.Comments), fishLengthMode).Scan(&transectID)
		if err != nil {
			return service.ReefCheckSubmissionResult{}, translateError(err)
		}

		if _, err = exec.Exec(ctx, `UPDATE transect SET fish_size_mode=NULLIF($2,''),classify_hard_coral=$3 WHERE id=$1`, transectID, t.FishSizeMode, t.ClassifyHardCoral); err != nil {
			return service.ReefCheckSubmissionResult{}, err
		}
		methods = append(methods, t.Method)
		if service.IsReefCheckWebFormat(sub.Format) || (targetID > 0 && sub.Format == "reefcheck-review-v1") {
			_, err = exec.Exec(ctx, `UPDATE transect SET coral_morphology=NULLIF($2,''),rkc_bleaching_note=NULLIF($3,''),other_damage_note=NULLIF($4,''),entry_format=NULLIF($5,'') WHERE id=$1`, transectID, t.CoralMorphology, sub.RKCNote, sub.OtherDamageNote, t.EntryFormat)
			if err != nil {
				return service.ReefCheckSubmissionResult{}, translateError(err)
			}
		}
		if t.TransectKey != "" {
			transectMap[t.TransectKey] = transectID
		}
		methodMap[t.Method] = transectID

		addParticipant := func(name string, role string) error {
			name = strings.TrimSpace(name)
			if name == "" {
				return nil
			}
			var diverID int
			err := exec.QueryRow(ctx, `SELECT id FROM diver WHERE name_zh = $1 OR name_en = $1 LIMIT 1`, name).Scan(&diverID)
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
					err = exec.QueryRow(ctx, `INSERT INTO diver (name_zh, is_active) VALUES ($1, true) RETURNING id`, name).Scan(&diverID)
					if err != nil {
						return err
					}
				} else {
					return err
				}
			}
			var userID *uuid.UUID
			if actor != nil && targetID == 0 {
				userID = &actor.ID
			} else if targetID > 0 {
				if err := exec.QueryRow(ctx, `SELECT user_id FROM diver WHERE id=$1`, diverID).Scan(&userID); err != nil {
					return err
				}
			}
			_, err = exec.Exec(ctx, `
				INSERT INTO transect_participant (transect_id, diver_id, user_id, role)
				VALUES ($1, $2, $3, $4)
				ON CONFLICT (transect_id, diver_id, role) DO UPDATE SET
					user_id = COALESCE(EXCLUDED.user_id, transect_participant.user_id)
			`, transectID, diverID, userID, role)
			return err
		}

		for _, rec := range t.Recorders {
			for _, part := range strings.Split(rec, "、") {
				for _, subPart := range strings.Split(part, ",") {
					if err := addParticipant(subPart, "member"); err != nil {
						return service.ReefCheckSubmissionResult{}, translateError(err)
					}
				}
			}
		}
		for _, name := range strings.FieldsFunc(t.TeamLeader, func(r rune) bool { return r == '、' || r == ',' }) {
			if err := addParticipant(name, "team_leader"); err != nil {
				return service.ReefCheckSubmissionResult{}, translateError(err)
			}
		}
		for _, name := range strings.FieldsFunc(t.TeamScientist, func(r rune) bool { return r == '、' || r == ',' }) {
			if err := addParticipant(name, "team_scientist"); err != nil {
				return service.ReefCheckSubmissionResult{}, translateError(err)
			}
		}
	}

	if lineID, ok := methodMap["line"]; ok && lineID > 0 {
		for _, p := range sub.SubstratePoints {
			layer := strings.TrimSpace(p.SubstrateLayer)
			if layer == "" {
				layer = "surface"
			}
			code := strings.TrimSpace(p.SubstrateCode)
			if code == "" {
				code = "NA"
			}
			_, err = exec.Exec(ctx, `
				INSERT INTO substrate_point (transect_id, segment, position_m, substrate_code, substrate_layer, is_bleached, health_status,disease_status,raw_input_code,health_reviewed)
				VALUES ($1, $2, $3, $4, $5::substrate_layer, $6, $7,$8,$9,COALESCE($10,false))
				ON CONFLICT (transect_id, position_m, substrate_layer) DO UPDATE SET
					substrate_code = EXCLUDED.substrate_code,
					segment = EXCLUDED.segment,
					is_bleached = EXCLUDED.is_bleached,
					health_status = EXCLUDED.health_status,disease_status=EXCLUDED.disease_status,raw_input_code=EXCLUDED.raw_input_code,health_reviewed=EXCLUDED.health_reviewed
			`, lineID, p.Segment, p.PositionM, code, layer, p.IsBleached, p.HealthStatus, p.DiseaseStatus, p.RawInputCode, p.HealthReviewed)
			if err != nil {
				return service.ReefCheckSubmissionResult{}, translateError(err)
			}
		}

		for _, m := range sub.MudAudit {
			down := strings.TrimSpace(m.Down)
			if down != "" && down != "NA" {
				_, err = exec.Exec(ctx, `
					INSERT INTO substrate_point (transect_id, segment, position_m, substrate_code, substrate_layer)
					VALUES ($1, $2, $3, $4, 'down'::substrate_layer)
					ON CONFLICT (transect_id, position_m, substrate_layer) DO UPDATE SET
						substrate_code = EXCLUDED.substrate_code,
						segment = EXCLUDED.segment
				`, lineID, m.Segment, m.PositionM, down)
				if err != nil {
					return service.ReefCheckSubmissionResult{}, translateError(err)
				}
			}
		}

		for _, b := range sub.SubstrateBleaching {
			cnt := 0
			status := "not_recorded"
			if b.BleachedPoints != nil {
				cnt = *b.BleachedPoints
				status = "recorded"
			}
			if cnt < 0 {
				cnt = 0
			}
			if b.SubstrateCode == "HC" {
				_, err = exec.Exec(ctx, `
					INSERT INTO substrate_bleaching (transect_id, segment, hc_bleached_count, sc_bleached_count, hc_record_status, sc_record_status)
					VALUES ($1, $2, $3, 0, $4, 'not_recorded')
					ON CONFLICT (transect_id, segment) DO UPDATE SET
						hc_bleached_count = EXCLUDED.hc_bleached_count, hc_record_status=EXCLUDED.hc_record_status
				`, lineID, b.Segment, cnt, status)
			} else if b.SubstrateCode == "SC" {
				_, err = exec.Exec(ctx, `
					INSERT INTO substrate_bleaching (transect_id, segment, hc_bleached_count, sc_bleached_count, hc_record_status, sc_record_status)
					VALUES ($1, $2, 0, $3, 'not_recorded', $4)
					ON CONFLICT (transect_id, segment) DO UPDATE SET
						sc_bleached_count = EXCLUDED.sc_bleached_count, sc_record_status=EXCLUDED.sc_record_status
				`, lineID, b.Segment, cnt, status)
			}
			if err != nil {
				return service.ReefCheckSubmissionResult{}, translateError(err)
			}
		}
	}

	type taxonRecord struct {
		id          int
		group       string
		nameZH      string
		nameEN      string
		sizeClass   string
		isAggregate bool
		aggregateOf string
	}
	taxaRows, err := exec.Query(ctx, `
		SELECT id, taxon_group::text, name_zh, COALESCE(name_en, ''), COALESCE(size_class, ''), is_aggregate, COALESCE(aggregate_of, '')
		FROM taxon
		WHERE is_active
	`)
	if err != nil {
		return service.ReefCheckSubmissionResult{}, translateError(err)
	}
	var taxa []taxonRecord
	for taxaRows.Next() {
		var tr taxonRecord
		if err := taxaRows.Scan(&tr.id, &tr.group, &tr.nameZH, &tr.nameEN, &tr.sizeClass, &tr.isAggregate, &tr.aggregateOf); err != nil {
			taxaRows.Close()
			return service.ReefCheckSubmissionResult{}, err
		}
		taxa = append(taxa, tr)
	}
	taxaRows.Close()

	normSize := func(s string) string {
		return strings.ToLower(strings.ReplaceAll(strings.TrimSpace(s), " ", ""))
	}

	findTaxon := func(group, nameEN, sizeClass, localRowID string) int {
		for _, t := range taxa {
			if t.group == group && !t.isAggregate && strings.EqualFold(t.nameEN, strings.TrimSpace(nameEN)) && normSize(t.sizeClass) == normSize(sizeClass) {
				return t.id
			}
		}
		// Named Other rows are local observations, not mandatory future catalog rows.
		if (service.IsReefCheckWebFormat(sub.Format) || (targetID > 0 && sub.Format == "reefcheck-review-v1")) && localRowID != "" && strings.HasPrefix(nameEN, "Other: ") && strings.TrimSpace(strings.TrimPrefix(nameEN, "Other: ")) != "" {
			var id int
			if err := exec.QueryRow(ctx, `INSERT INTO taxon(taxon_group,name_zh,name_en,size_class,is_active) VALUES($1::taxon_group,$2,$3,NULLIF($4,''),false) ON CONFLICT(taxon_group,name_en,(COALESCE(size_class,''))) DO UPDATE SET name_en=EXCLUDED.name_en RETURNING id`, group, strings.TrimSpace(strings.TrimPrefix(nameEN, "Other: ")), nameEN, sizeClass).Scan(&id); err == nil {
				taxa = append(taxa, taxonRecord{id: id, group: group, nameEN: nameEN, sizeClass: sizeClass})
				return id
			}
		}
		return 0
	}

	for _, obs := range sub.BeltObservations {
		tID := 0
		if obs.TransectKey != "" && transectMap[obs.TransectKey] > 0 {
			tID = transectMap[obs.TransectKey]
		} else {
			if obs.TaxonGroup == "fish" {
				tID = methodMap["belt_fish"]
			} else {
				tID = methodMap["belt_invert"]
			}
		}
		if tID == 0 {
			continue
		}
		var count any
		status := "not_recorded"
		if obs.Count != nil {
			count = *obs.Count
			status = "recorded"
		}
		taxonID := findTaxon(obs.TaxonGroup, obs.TaxonNameENLookup, obs.TaxonSizeClassLookup, obs.TaxonLocalRowID)
		if taxonID == 0 {
			return service.ReefCheckSubmissionResult{}, fmt.Errorf("%w: 未知物种或體長級距 %s (%s)", service.ErrValidation, obs.TaxonNameENLookup, obs.TaxonSizeClassLookup)
		}
		if obs.TaxonGroup == "fish" {
			var matches bool
			if err = exec.QueryRow(ctx, `SELECT reef_fish_taxon_matches_mode($1,t.fish_size_mode,COALESCE(t.entry_format,$3)) FROM transect t WHERE t.id=$2`, taxonID, tID, sub.Format).Scan(&matches); err != nil {
				return service.ReefCheckSubmissionResult{}, err
			}
			if !matches {
				return service.ReefCheckSubmissionResult{}, fmt.Errorf("%w: 魚類體長模式與觀測列不符：%s (%s)", service.ErrValidation, obs.TaxonNameENLookup, obs.TaxonSizeClassLookup)
			}
		}
		_, err = exec.Exec(ctx, `INSERT INTO belt_observation(transect_id,taxon_id,segment,count,record_status,observed_size,notes) VALUES($1,$2,$3,$4,$5,NULLIF($6,''),NULLIF($7,'')) ON CONFLICT(transect_id,taxon_id,segment) DO UPDATE SET count=EXCLUDED.count,record_status=EXCLUDED.record_status,observed_size=EXCLUDED.observed_size,notes=EXCLUDED.notes`, tID, taxonID, obs.Segment, count, status, obs.ObservedSize, obs.Notes)
		if err != nil {
			return service.ReefCheckSubmissionResult{}, translateError(err)
		}
	}

	if invertID, ok := methodMap["belt_invert"]; ok && invertID > 0 && len(sub.ImpactObservations) > 0 {
		type impactRecord struct {
			id        int
			group     string
			nameZH    string
			nameEN    string
			valueType string
		}
		impactRows, err := exec.Query(ctx, `
			SELECT id, impact_group::text, name_zh, COALESCE(name_en, ''), value_type::text
			FROM impact_type
			WHERE is_active
		`)
		if err != nil {
			return service.ReefCheckSubmissionResult{}, translateError(err)
		}
		var impacts []impactRecord
		for impactRows.Next() {
			var ir impactRecord
			if err := impactRows.Scan(&ir.id, &ir.group, &ir.nameZH, &ir.nameEN, &ir.valueType); err != nil {
				impactRows.Close()
				return service.ReefCheckSubmissionResult{}, err
			}
			impacts = append(impacts, ir)
		}
		impactRows.Close()

		findImpact := func(group, nameEN string) int {
			for _, imp := range impacts {
				if imp.group == group && (strings.EqualFold(imp.nameEN, nameEN) || strings.EqualFold(imp.nameZH, nameEN)) {
					return imp.id
				}
			}
			return 0
		}

		for _, imp := range sub.ImpactObservations {
			var rawVal any
			status := "not_recorded"
			if imp.RawValue != nil {
				rawVal = *imp.RawValue
				status = "recorded"
			}
			impactID := findImpact(imp.ImpactGroup, imp.ImpactNameENLookup)
			if impactID == 0 {
				return service.ReefCheckSubmissionResult{}, fmt.Errorf("%w: 未知環境衝擊項目", service.ErrValidation)
			}
			err = upsertImpactObservation(ctx, exec, invertID, impactID, imp.Segment, rawVal, status)
			if err != nil {
				return service.ReefCheckSubmissionResult{}, translateError(err)
			}
		}
	}

	if err := validateStoredEvent(ctx, exec, finalEventID); err != nil {
		return service.ReefCheckSubmissionResult{}, err
	}

	receiptID := fmt.Sprintf("RC-%s-%d", strings.ReplaceAll(sub.Event.SurveyDate, "-", ""), eventDBID)
	reviewStatus := "draft"
	if sub.MissingReason != "" || len(sub.ValidationIssues) > 0 {
		reviewStatus = "draft"
	}

	if tx, ok := exec.(pgx.Tx); ok {
		if err := tx.Commit(ctx); err != nil {
			return service.ReefCheckSubmissionResult{}, translateError(err)
		}
	}

	return service.ReefCheckSubmissionResult{
		PublicationStatus: "draft",
		Status:            "saved",
		ReceiptID:         receiptID,
		EventID:           finalEventID,
		EventDBID:         eventDBID,
		SurveyDBID:        surveyID,
		SiteNameZH:        siteNameZH,
		SiteNameEN:        siteNameEN,
		SurveyDate:        sub.Event.SurveyDate,
		EventTime:         normTime,
		DepthM:            sub.Event.DepthM,
		Methods:           methods,
		ReviewStatus:      reviewStatus,
		SavedAt:           time.Now().UTC().Format(time.RFC3339),
	}, nil
}

func upsertBeltObservation(ctx context.Context, db DBTX, transect, taxon, segment int, count any, status string) error {
	if status == "not_recorded" {
		count = nil
	}
	_, err := db.Exec(ctx, `INSERT INTO belt_observation(transect_id,taxon_id,segment,count,record_status) VALUES($1,$2,$3,$4,$5)
 ON CONFLICT(transect_id,taxon_id,segment) DO UPDATE SET count=EXCLUDED.count,record_status=EXCLUDED.record_status`, transect, taxon, segment, count, status)
	return err
}
func upsertImpactObservation(ctx context.Context, db DBTX, transect, impact, segment int, value any, status string) error {
	if status == "not_recorded" {
		value = nil
	}
	_, err := db.Exec(ctx, `INSERT INTO impact_observation(transect_id,impact_type_id,segment,raw_value,record_status) VALUES($1,$2,$3,$4,$5)
 ON CONFLICT(transect_id,impact_type_id,segment) DO UPDATE SET raw_value=EXCLUDED.raw_value,record_status=EXCLUDED.record_status`, transect, impact, segment, value, status)
	return err
}
