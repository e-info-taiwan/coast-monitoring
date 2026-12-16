package repository

import (
	"coast-monitoring/internal/policy"
	"coast-monitoring/internal/service"
	"context"
	"errors"
	"github.com/google/uuid"
	"os"
	"testing"
	"time"
)

func TestEntryEnvironmentUsesScopedSameDayStationReference(t *testing.T) {
	dsn := os.Getenv("REEF_DATA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("isolated PostgreSQL required")
	}
	ctx := context.Background()
	pool, err := integrationPool(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err = tx.Exec(ctx, `INSERT INTO cwa_air_station(id,name_zh,station_type) VALUES('ENTRY-REF','測試測站','auto_C0')`)
	must(err)
	_, err = tx.Exec(ctx, `INSERT INTO cwa_air_daily_cache(station_id,observed_date,observations) VALUES('ENTRY-REF','2026-11-06','[{"observed_at":"2026-11-06T09:00:00+08:00","air_temperature_c":24.5},{"observed_at":"2026-11-06T15:30:00+08:00","air_temperature_c":27}]'),('ENTRY-REF','2026-11-07','[]')`)
	must(err)
	var site int
	must(tx.QueryRow(ctx, `INSERT INTO site(name_zh,name_en,latitude,longitude,cwa_air_station_id) VALUES('美人洞測試','EnvironmentFixture',22.35,120.38,'ENTRY-REF') RETURNING id`).Scan(&site))
	var actor uuid.UUID
	must(tx.QueryRow(ctx, `INSERT INTO users(email,name,role) VALUES('environment@example.invalid','Fixture','admin') RETURNING id`).Scan(&actor))
	repo := NewReefDataRepository(tx)
	expiry := time.Now().Add(24 * time.Hour)
	activity, err := repo.CreateActivity(ctx, service.ReefCheckActivityInput{Name: "環境測試", StartDate: "2026-11-06", EndDate: "2026-11-07", SiteIDs: []int{site}, ExpiresAt: &expiry}, policy.User{ID: actor, Role: policy.RoleAdmin})
	must(err)
	in := service.ReefEntryEnvironmentInput{ActivityCode: activity.Code, SiteID: site, SurveyDate: "2026-11-06", EventTime: "15:40"}
	out, err := repo.EntryEnvironment(ctx, in)
	must(err)
	if out.AirTempC == nil || *out.AirTempC != 27 || out.ObservedAt == nil || out.StationName == nil || *out.StationName != "測試測站" {
		t.Fatalf("reference lost: %+v", out)
	}
	missingTime := in
	missingTime.EventTime = "na"
	unknown, e := repo.EntryEnvironment(ctx, missingTime)
	must(e)
	if unknown.AirTempC != nil {
		t.Fatal("unknown time invented a temperature")
	}
	sites, err := repo.ListSites(ctx)
	must(err)
	found := false
	for _, s := range sites {
		if s.ID == site {
			found = true
			if s.Latitude == nil || *s.Latitude != 22.35 || s.Longitude == nil || *s.Longitude != 120.38 {
				t.Fatal("coordinates absent from entry sites")
			}
		}
	}
	if !found {
		t.Fatal("site absent")
	}
	in.SurveyDate = "2026-11-07"
	out, err = repo.EntryEnvironment(ctx, in)
	must(err)
	if out.AirTempC != nil {
		t.Fatal("wrong day's temperature used")
	}
	in.SurveyDate = "2026-11-08"
	if _, err = repo.EntryEnvironment(ctx, in); !errors.Is(err, service.ErrValidation) {
		t.Fatal("out of activity date accepted")
	}
	in.SurveyDate = "2026-11-06"
	in.SiteID = site + 10000
	if _, err = repo.EntryEnvironment(ctx, in); !errors.Is(err, service.ErrValidation) {
		t.Fatal("out of activity site accepted")
	}
	in.SiteID = site
	_, err = repo.ChangeActivity(ctx, activity.ID, "disable", policy.User{ID: actor, Role: policy.RoleAdmin})
	must(err)
	if _, err = repo.EntryEnvironment(ctx, in); !errors.Is(err, service.ErrValidation) {
		t.Fatal("disabled code accepted")
	}
}
