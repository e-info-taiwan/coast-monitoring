package repository

import (
	"coast-monitoring/internal/service"
	"context"
	"encoding/json"
	"fmt"
)

func (r ReefDataRepository) AirStations(ctx context.Context) ([]service.AirStation, error) {
	return jsonRows[service.AirStation](ctx, r.db, `SELECT to_jsonb(s)||jsonb_build_object('last_fetched_at',(SELECT max(c.fetched_at) FROM cwa_air_daily_cache c WHERE c.station_id=s.id)) FROM cwa_air_station s ORDER BY s.name_zh,s.id`)
}

func resolveAirSource(ctx context.Context, db DBTX, m *service.ReefCheckEntryMetadata, site int, date, eventTime string) error {
	if err := m.ValidateAirSource(); err != nil {
		return err
	}
	if m.AirTemperatureSource == "" {
		m.AirTemperatureSource = "unknown"
	}
	if m.AirTemperatureSource != "cwa_codis" {
		return nil
	}
	var raw []byte
	if err := db.QueryRow(ctx, `SELECT to_jsonb(r) FROM reef_air_reference r WHERE id=$1::uuid`, m.AirTemperatureReference.ID).Scan(&raw); err != nil {
		if translateError(err) == service.ErrNotFound {
			return fmt.Errorf("%w: 氣溫來源不存在，請重新查詢", service.ErrValidation)
		}
		return err
	}
	var ref service.AirTemperatureReference
	if err := json.Unmarshal(raw, &ref); err != nil {
		return err
	}
	tm, err := service.NormalizeReefEventTime(eventTime)
	if err != nil {
		return err
	}
	if ref.SiteID != site || ref.SurveyDate != date || ref.EventTime != tm || ref.Temperature != *m.AirTemperature {
		return fmt.Errorf("%w: 氣溫來源與樣點、日期、時間或數值不符，請重新查詢或改為手動填寫", service.ErrValidation)
	}
	// Site defaults may change after a draft was saved; retain the original source.
	m.AirTemperatureReference = &ref
	return nil
}

func saveEntryMetadata(ctx context.Context, db DBTX, eventID int, entryConfig any, m service.ReefCheckEntryMetadata) error {
	if err := m.ValidateObservationInfo(false); err != nil {
		return err
	}
	if _, err := db.Exec(ctx, `UPDATE event SET end_time=COALESCE(NULLIF($2,''),end_time),destructive_storm=COALESCE($3,destructive_storm),last_storm=CASE WHEN $3::bool=false THEN NULL ELSE COALESCE(NULLIF($4,''),last_storm) END,site_snapshot=COALESCE($5,site_snapshot) WHERE id=$1`, eventID, m.EndTime, m.DestructiveStorm, m.LastStorm, m.SiteSnapshot); err != nil {
		return err
	}
	source := m.AirTemperatureSource
	if source == "" {
		source = "unknown"
	}
	var reference any
	if m.AirTemperatureReference != nil {
		raw, err := json.Marshal(m.AirTemperatureReference)
		if err != nil {
			return err
		}
		reference = raw
	}
	_, err := db.Exec(ctx, `INSERT INTO reef_check_entry_metadata(event_id,entry_config_id,weather,air_temperature_c,latitude,longitude,air_temperature_source,air_temperature_reference)
 VALUES($1,$2,NULLIF($3,''),$4,$5,$6,$7,$8::jsonb)
 ON CONFLICT(event_id) DO UPDATE SET weather=EXCLUDED.weather,air_temperature_c=EXCLUDED.air_temperature_c,latitude=EXCLUDED.latitude,longitude=EXCLUDED.longitude,air_temperature_source=EXCLUDED.air_temperature_source,air_temperature_reference=EXCLUDED.air_temperature_reference`, eventID, entryConfig, m.Weather, m.AirTemperature, m.Latitude, m.Longitude, source, reference)
	return err
}
