package service

type PublicObservationInfo struct {
	EventID                 string                   `json:"event_id"`
	SiteID                  int                      `json:"site_id"`
	SurveyDate              string                   `json:"survey_date"`
	StartTime               *string                  `json:"start_time"`
	EndTime                 *string                  `json:"end_time"`
	Depth                   float64                  `json:"depth_m"`
	ActivityID              *int                     `json:"activity_id"`
	ActivityType            string                   `json:"activity_type"`
	Weather                 string                   `json:"weather"`
	WaterTemperature        *float64                 `json:"water_temperature_c"`
	AirTemperature          *float64                 `json:"air_temperature_c"`
	AirTemperatureSource    string                   `json:"air_temperature_source"`
	AirTemperatureReference *AirTemperatureReference `json:"air_temperature_reference"`
	Latitude                *float64                 `json:"latitude"`
	Longitude               *float64                 `json:"longitude"`
	VisibilityMin           *float64                 `json:"visibility_min_m"`
	VisibilityMax           *float64                 `json:"visibility_max_m"`
	DestructiveStorm        *bool                    `json:"destructive_storm"`
	LastStorm               *string                  `json:"last_storm"`
	SiteSnapshot            *SiteDefaults            `json:"site_snapshot"`
}
