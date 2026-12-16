package service

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type airRoundTrip func(*http.Request) (*http.Response, error)

func (f airRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestCWAAirUsesDailyReportAndPreservesZero(t *testing.T) {
	client := &http.Client{Transport: airRoundTrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != "https://codis.cwa.gov.tw/api/station" || r.Method != "POST" {
			t.Fatal(r.Method, r.URL)
		}
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		if r.Form.Get("stn_ID") != "C0R880" || r.Form.Get("type") != "report_date" || r.Form.Get("end") != "2025-10-28T23:59:59" {
			t.Fatal(r.Form)
		}
		deadline, ok := r.Context().Deadline()
		if !ok || time.Until(deadline) > 8*time.Second {
			t.Fatal("unbounded remote query")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"code":200,"data":[{"StationID":"C0R880","dts":[{"DataTime":"2025-10-28T09:00:00","AirTemperature":{"Instantaneous":0}},{"DataTime":"2025-10-28T10:00:00","AirTemperature":{"Instantaneous":-99}},{"DataTime":"2025-10-28T11:00:00","AirTemperature":{"Instantaneous":null}},{"DataTime":"2025-10-28T12:00:00","AirTemperature":{"Instantaneous":23,"Instantaneousf":1}},{"DataTime":"2025-10-29T09:00:00","AirTemperature":{"Instantaneous":24}}]}]}`))}, nil
	})}
	rows, err := FetchCWAAir(context.Background(), client, "C0R880", "auto_C0", "2025-10-28")
	if err != nil || len(rows) != 1 || rows[0].Temperature != 0 || rows[0].ObservedAt.Format(time.RFC3339) != "2025-10-28T09:00:00+08:00" {
		t.Fatalf("%+v %v", rows, err)
	}
}
func TestCWAAirFailureIsNotEmptySuccess(t *testing.T) {
	for _, raw := range []string{`{"code":500}`, `not JSON`, `{"code":200,"data":[{"StationID":"C0R880","dts":[{"DataTime":"invalid","AirTemperature":{"Instantaneous":20}}]}]}`} {
		if _, err := ParseCWAAir([]byte(raw), "C0R880", "2025-10-28"); err == nil {
			t.Fatal(raw)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	client := &http.Client{Transport: airRoundTrip(func(r *http.Request) (*http.Response, error) { return nil, r.Context().Err() })}
	if _, err := FetchCWAAir(ctx, client, "C0R880", "auto_C0", "2025-10-28"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
