package httpx

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReefActivitiesPageAndAssets(t *testing.T) {
	router := NewRouter(Dependencies{})
	for _, path := range []string{"/admin/reef-activities.html", "/admin/reef-activities.js", "/admin/styles.css"} {
		t.Run(path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
			}
			if strings.HasSuffix(path, ".html") {
				if strings.Contains(rec.Body.String(), `http-equiv="refresh"`) {
					t.Fatal("unguarded redirect bypasses phone restriction")
				}
				for _, marker := range []string{`src="/admin/device-access.js"`, `if (!window.adminDeviceBlocked) window.location.replace`, `href="/admin/#public_content:activity"`, `href="./styles.css"`} {
					if !strings.Contains(rec.Body.String(), marker) {
						t.Fatalf("activity page missing %s", marker)
					}
				}
			}
		})
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/reef-activities.html", nil))
	if rec.Code != http.StatusTemporaryRedirect || rec.Header().Get("Location") != "/admin/reef-activities.html" {
		t.Fatalf("legacy activity URL: status=%d location=%s", rec.Code, rec.Header().Get("Location"))
	}
}

func TestRootServesReefCheckHTML(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	NewRouter(Dependencies{}).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Content-Type"); !strings.Contains(got, "text/html") {
		t.Fatalf("Content-Type = %q, want text/html", got)
	}
	if body := rec.Body.String(); !strings.Contains(body, `import("/public/reef-check/app.js")`) {
		t.Fatalf("body does not look like Reef Check HTML")
	}
}

func TestPublicStaticRouteServesPublicHTML(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/public/species.html", nil)
	rec := httptest.NewRecorder()

	NewRouter(Dependencies{}).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Content-Type"); !strings.Contains(got, "text/html") {
		t.Fatalf("Content-Type = %q, want text/html", got)
	}
	if body := rec.Body.String(); !strings.Contains(body, `src="/public/species.js"`) {
		t.Fatalf("body does not look like public species HTML")
	}
}

func TestPublicStaticRouteServesReefCheckVolunteerForm(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/public/reef-check/", nil)
	rec := httptest.NewRecorder()

	NewRouter(Dependencies{}).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Content-Type"); !strings.Contains(got, "text/html") {
		t.Fatalf("Content-Type = %q, want text/html", got)
	}
	body := rec.Body.String()
	for _, want := range []string{`<title>珊瑚礁體檢｜志工記錄站</title>`, `src="/admin/device-access.js"`, `if (!window.adminDeviceBlocked)`, `import("/public/reef-check/app.js")`, `href="/public/reef-check/theme.css"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("reef check volunteer form missing marker %q", want)
		}
	}
}

func TestUnknownAPIRouteDoesNotServeAdminHTML(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/unknown", nil)
	rec := httptest.NewRecorder()

	NewRouter(Dependencies{}).ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
	if body := rec.Body.String(); strings.Contains(body, `src="/site/app.js?v=20261003"`) {
		t.Fatalf("unknown API route served admin HTML")
	}
}

func TestAdminStaticAssetsDoNotExposeDefaultCredentials(t *testing.T) {
	adminDir := staticDir("web/admin")
	for _, name := range []string{"index.html", "app.js"} {
		path := filepath.Join(adminDir, name)
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("ReadFile(%s) error = %v", path, err)
		}
		text := string(body)
		for _, forbidden := range []string{"hcchien@gmail.com", "Test1234!"} {
			if strings.Contains(text, forbidden) {
				t.Fatalf("%s exposes default credential hint %q", path, forbidden)
			}
		}
	}
}

func TestObservationDateChoicesDoNotOfferTomorrow(t *testing.T) {
	body, err := os.ReadFile(filepath.Join(staticDir("web/admin"), "app.js"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	for _, forbidden := range []string{`key: "tomorrow"`, "明天"} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("admin app exposes future observation date choice %q", forbidden)
		}
	}
	for _, want := range []string{`key: "yesterday"`, `key: "today"`, "昨天", "今天"} {
		if !strings.Contains(text, want) {
			t.Fatalf("admin app missing date choice %q", want)
		}
	}
}

func TestReefDataUIHasExpectedFeatures(t *testing.T) {
	body, err := os.ReadFile(filepath.Join(staticDir("web/admin"), "reef-data.js"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	for _, want := range []string{
		"createReefData",
		"rd-create-event",
		"rd-delete-event",
		"rd-add-participant-btn",
		"rd-remove-participant",
		"/admin/reef-check-data/events",
		"/admin/reef-check-data/participants",
		"rd-user-badge",
		"methods",
		"roles",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("reef-data.js missing modern Reef Check marker %q", want)
		}
	}
}

func TestVolunteerFormUsesV18EntryRules(t *testing.T) {
	dir := staticDir("web/public/reef-check")
	appBody, err := os.ReadFile(filepath.Join(dir, "app.js"))
	if err != nil {
		t.Fatal(err)
	}
	catalogBody, err := os.ReadFile(filepath.Join(dir, "catalog.js"))
	if err != nil {
		t.Fatal(err)
	}
	app := string(appBody)
	catalog := string(catalogBody)
	for _, want := range []string{
		"if(t==='0'||t==='10')return 'OT';",
		"HC-${t.toLowerCase()}",
		"fish_length_mode:k==='fish'&&state.fishLengthMode?state.fishLengthMode:undefined",
		"r.group==='trash'||r.group==='coral_damage'",
		"control('toggle-bleach-point',",
		"health_status:status",
		"health_reviewed:isBleachableCode(code)",
		"disease_status:isBleachableCode(code)",
		"點選標記白化",
		"new URLSearchParams(window.location.search).get('debug')==='1'",
		"測試模式，未送出資料。",
	} {
		if !strings.Contains(app, want) {
			t.Fatalf("volunteer app missing v1.8 rule %q", want)
		}
	}
	for _, want := range []string{"['HC-a'", "['HC-b'", "['HC-c'", "'count','coral_damage'", "'count','trash'"} {
		if !strings.Contains(catalog, want) {
			t.Fatalf("volunteer catalog missing v1.8 rule %q", want)
		}
	}
}
