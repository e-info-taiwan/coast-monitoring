package repository

import (
	"coast-monitoring/internal/service"
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"math"
	"time"
)

func (r ReefDataRepository) EntryEnvironment(ctx context.Context, in service.ReefEntryEnvironmentInput) (service.ReefEntryEnvironment, error) {
	if err := in.Validate(); err != nil {
		return service.ReefEntryEnvironment{}, err
	}
	activity, err := r.VerifyActivity(ctx, in.ActivityCode)
	if err != nil {
		return service.ReefEntryEnvironment{}, err
	}
	if !activity.Allows(in.SiteID, in.SurveyDate, time.Now()) {
		return service.ReefEntryEnvironment{}, fmt.Errorf("%w: 樣點或日期不在活動範圍", service.ErrValidation)
	}
	return r.AirEnvironment(ctx, in.SiteID, in.SurveyDate, in.EventTime)
}
func (r ReefDataRepository) AirEnvironment(ctx context.Context, site int, date, eventTime string) (out service.ReefEntryEnvironment, err error) {
	out = service.ReefEntryEnvironment{SiteID: site, Source: "cwa_codis"}
	if _, err = time.Parse("2006-01-02", date); err != nil {
		return out, service.ErrValidation
	}
	tm, e := service.NormalizeReefEventTime(eventTime)
	if e != nil {
		return out, e
	}
	var stationType *string
	if err = r.db.QueryRow(ctx, `SELECT s.cwa_air_station_id,c.name_zh,c.station_type FROM site s LEFT JOIN cwa_air_station c ON c.id=s.cwa_air_station_id WHERE s.id=$1 AND s.is_active`, site).Scan(&out.StationID, &out.StationName, &stationType); err != nil {
		return out, translateError(err)
	}
	if out.StationID == nil {
		out.Message = "此樣點尚未配對氣溫測站，請手動填寫氣溫。"
		return out, nil
	}
	if tm == "na" {
		out.Message = "未記錄開始時間，無法選取對應時刻氣溫；請手動填寫。"
		return out, nil
	}
	var raw []byte
	err = r.db.QueryRow(ctx, `SELECT observations,fetched_at FROM cwa_air_daily_cache WHERE station_id=$1 AND observed_date=$2::date AND fetched_at>clock_timestamp()-interval '1 hour'`, *out.StationID, date).Scan(&raw, &out.FetchedAt)
	if err == pgx.ErrNoRows {
		rows, e := service.FetchCWAAir(ctx, nil, *out.StationID, *stationType, date)
		if e != nil {
			return out, fmt.Errorf("氣溫查詢失敗: %w", e)
		}
		raw, e = json.Marshal(rows)
		if e != nil {
			return out, e
		}
		if e = r.db.QueryRow(ctx, `INSERT INTO cwa_air_daily_cache(station_id,observed_date,observations) VALUES($1,$2,$3) ON CONFLICT(station_id,observed_date) DO UPDATE SET observations=EXCLUDED.observations,fetched_at=clock_timestamp() RETURNING fetched_at`, *out.StationID, date, raw).Scan(&out.FetchedAt); e != nil {
			return out, e
		}
	} else if err != nil {
		return out, err
	}
	var rows []service.AirObservation
	if err = json.Unmarshal(raw, &rows); err != nil {
		return out, err
	}
	target, _ := time.Parse(time.RFC3339, date+"T"+tm+":00+08:00")
	// Do not silently substitute a distant observation when hourly data is missing.
	closest := 61.0
	for _, row := range rows {
		delta := math.Abs(row.ObservedAt.Sub(target).Minutes())
		if delta < closest {
			closest = delta
			value, at := row.Temperature, row.ObservedAt
			out.AirTempC = &value
			out.ObservedAt = &at
		}
	}
	if out.AirTempC == nil {
		out.Message = "當日開始時間前後一小時內沒有可用氣溫，請手動填寫。"
	} else {
		out.Message = "已取得開始時間附近的氣象署氣溫；手動填寫值優先。"
		var reference []byte
		err = r.db.QueryRow(ctx, `INSERT INTO reef_air_reference(site_id,survey_date,event_time,station_id,station_name,air_temperature_c,observed_at,fetched_at)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8)
 ON CONFLICT(site_id,survey_date,event_time,station_id,station_name,air_temperature_c,observed_at,fetched_at) DO UPDATE SET site_id=EXCLUDED.site_id
 RETURNING to_jsonb(reef_air_reference.*)`, site, date, tm, out.StationID, out.StationName, out.AirTempC, out.ObservedAt, out.FetchedAt).Scan(&reference)
		if err != nil {
			return out, err
		}
		if err = json.Unmarshal(reference, &out.Reference); err != nil {
			return out, err
		}
	}
	return out, nil
}
