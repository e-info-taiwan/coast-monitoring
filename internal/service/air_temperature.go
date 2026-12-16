package service

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

// An immutable reference is issued by the server when it obtains CODIS data.
// Submitted fields are resolved from ID on the server, never trusted as evidence.
type AirTemperatureReference struct {
	ID          string    `json:"id"`
	SiteID      int       `json:"site_id"`
	SurveyDate  string    `json:"survey_date"`
	EventTime   string    `json:"event_time"`
	StationID   string    `json:"station_id"`
	StationName string    `json:"station_name"`
	Temperature float64   `json:"air_temperature_c"`
	ObservedAt  time.Time `json:"observed_at"`
	FetchedAt   time.Time `json:"fetched_at"`
}

type AirStation struct {
	ID            string     `json:"id"`
	Name          string     `json:"name_zh"`
	StationType   string     `json:"station_type"`
	LastFetchedAt *time.Time `json:"last_fetched_at"`
}

func (m ReefCheckEntryMetadata) ValidateAirSource() error {
	bad := func() error {
		return fmt.Errorf("%w: 氣溫來源不完整，請重新查詢氣溫或改為手動填寫", ErrValidation)
	}
	switch m.AirTemperatureSource {
	case "", "unknown", "manual":
		if m.AirTemperatureReference != nil {
			return bad()
		}
	case "cwa_codis":
		if m.AirTemperature == nil || m.AirTemperatureReference == nil {
			return bad()
		}
		if _, err := uuid.Parse(m.AirTemperatureReference.ID); err != nil {
			return bad()
		}
	default:
		return bad()
	}
	return nil
}

// Staff edits retain the original source in the audit history, not on the new value.
func (m *ReefCheckEntryMetadata) SetManualAirTemperature() {
	m.AirTemperatureSource = "manual"
	if m.AirTemperature == nil {
		m.AirTemperatureSource = "unknown"
	}
	m.AirTemperatureReference = nil
}
