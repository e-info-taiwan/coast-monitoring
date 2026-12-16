package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

type AirObservation struct {
	ObservedAt  time.Time `json:"observed_at"`
	Temperature float64   `json:"air_temperature_c"`
}

// CODIS's public daily report returns hourly observations in Taiwan local time.
// Source contract: /Pages/StationData/stn-tool/stn-config.js, report_date.
func FetchCWAAir(ctx context.Context, client *http.Client, station, stationType, date string) ([]AirObservation, error) {
	if !regexp.MustCompile(`^[A-Z0-9]{6}$`).MatchString(station) {
		return nil, fmt.Errorf("invalid CWA station")
	}
	if _, err := time.Parse("2006-01-02", date); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	values := url.Values{"date": {date + "T00:00:00"}, "type": {"report_date"}, "stn_ID": {station}, "stn_type": {stationType}, "start": {date + "T00:00:00"}, "end": {date + "T23:59:59"}, "item": {""}, "more": {""}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://codis.cwa.gov.tw/api/station", strings.NewReader(values.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Referer", "https://codis.cwa.gov.tw/StationData")
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("CWA returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	return ParseCWAAir(body, station, date)
}
func ParseCWAAir(body []byte, station, date string) ([]AirObservation, error) {
	var payload struct {
		Code int `json:"code"`
		Data []struct {
			StationID string
			Rows      []struct {
				DataTime       string
				AirTemperature struct {
					Instantaneous  *float64
					Instantaneousf json.RawMessage
				}
			} `json:"dts"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, err
	}
	if payload.Code != 200 {
		return nil, fmt.Errorf("CWA report unavailable (%d)", payload.Code)
	}
	result := []AirObservation{}
	for _, s := range payload.Data {
		if s.StationID != station {
			continue
		}
		for _, row := range s.Rows {
			value := row.AirTemperature.Instantaneous
			// Missing codes and quality flags must not become numerical temperatures.
			flag := string(row.AirTemperature.Instantaneousf)
			if value == nil || !finite(*value) || *value < -20 || *value > 60 || (flag != "" && flag != "null" && flag != "0") {
				continue
			}
			observed, err := time.Parse(time.RFC3339, row.DataTime+"+08:00")
			if err != nil {
				return nil, fmt.Errorf("CWA observation time: %w", err)
			}
			if observed.Format("2006-01-02") != date {
				continue
			}
			result = append(result, AirObservation{observed, *value})
		}
	}
	return result, nil
}
