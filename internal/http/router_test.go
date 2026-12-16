package httpx

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHealthz(t *testing.T) {
	for _, path := range []string{"/healthz", "/health", "/api/healthz"} {
		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			rec := httptest.NewRecorder()
			NewRouter(Dependencies{}).ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("path %s: status = %d, want %d", path, rec.Code, http.StatusOK)
			}
			if got := rec.Header().Get("Content-Type"); got != "application/json" {
				t.Fatalf("path %s: Content-Type = %q, want application/json", path, got)
			}
			var body map[string]string
			if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
				t.Fatalf("path %s: Decode body error = %v", path, err)
			}
			if body["status"] != "ok" {
				t.Fatalf("path %s: status body = %q, want ok", path, body["status"])
			}
		})
	}
}

func TestAdminCORSUsesAdminAllowedOrigins(t *testing.T) {
	req := httptest.NewRequest(http.MethodOptions, "/api/admin/users", nil)
	req.Header.Set("Origin", "https://admin.example.com")
	req.Header.Set("Access-Control-Request-Method", http.MethodGet)
	rec := httptest.NewRecorder()

	NewRouter(Dependencies{
		AdminAllowedOrigins: []string{"https://admin.example.com"},
		AppAllowedOrigins:   []string{"https://app.example.com"},
	}).ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNoContent)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://admin.example.com" {
		t.Fatalf("Access-Control-Allow-Origin = %q, want admin origin", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Fatalf("Access-Control-Allow-Credentials = %q, want true", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Headers"); got != "Accept, Content-Type, X-CSRF-Token" {
		t.Fatalf("Access-Control-Allow-Headers = %q", got)
	}
}

func TestAdminCORSRejectsAppOrigin(t *testing.T) {
	req := httptest.NewRequest(http.MethodOptions, "/api/admin/users", nil)
	req.Header.Set("Origin", "https://app.example.com")
	req.Header.Set("Access-Control-Request-Method", http.MethodGet)
	rec := httptest.NewRecorder()

	NewRouter(Dependencies{
		AdminAllowedOrigins: []string{"https://admin.example.com"},
		AppAllowedOrigins:   []string{"https://app.example.com"},
	}).ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusForbidden)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("Access-Control-Allow-Origin = %q, want empty", got)
	}
}

func TestAdminCORSDoesNotBypassSession(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/admin/users", nil)
	req.Header.Set("Origin", "https://admin.example.com")
	rec := httptest.NewRecorder()

	NewRouter(Dependencies{
		AdminAllowedOrigins: []string{"https://admin.example.com"},
		AppAllowedOrigins:   []string{"https://app.example.com"},
		AuthHandlers:        testAuthHandlers(),
	}).ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://admin.example.com" {
		t.Fatalf("Access-Control-Allow-Origin = %q, want admin origin", got)
	}
}

func TestAdminCORSActualRequestRejectsAppOriginHeaders(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/admin/users", nil)
	req.Header.Set("Origin", "https://app.example.com")
	rec := httptest.NewRecorder()

	NewRouter(Dependencies{
		AdminAllowedOrigins: []string{"https://admin.example.com"},
		AppAllowedOrigins:   []string{"https://app.example.com"},
		AuthHandlers:        testAuthHandlers(),
	}).ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("Access-Control-Allow-Origin = %q, want empty", got)
	}
}

func TestAppCORSUsesAppAllowedOrigins(t *testing.T) {
	req := httptest.NewRequest(http.MethodOptions, "/api/app/observations", nil)
	req.Header.Set("Origin", "https://app.example.com")
	req.Header.Set("Access-Control-Request-Method", http.MethodPost)
	rec := httptest.NewRecorder()

	NewRouter(Dependencies{
		AdminAllowedOrigins: []string{"https://admin.example.com"},
		AppAllowedOrigins:   []string{"https://app.example.com"},
	}).ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNoContent)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://app.example.com" {
		t.Fatalf("Access-Control-Allow-Origin = %q, want app origin", got)
	}
}

func TestAuthCORSUsesAdminAndAppAllowedOrigins(t *testing.T) {
	for _, origin := range []string{"https://admin.example.com", "https://app.example.com"} {
		req := httptest.NewRequest(http.MethodOptions, "/api/session", nil)
		req.Header.Set("Origin", origin)
		req.Header.Set("Access-Control-Request-Method", http.MethodGet)
		rec := httptest.NewRecorder()

		NewRouter(Dependencies{
			AdminAllowedOrigins: []string{"https://admin.example.com"},
			AppAllowedOrigins:   []string{"https://app.example.com"},
		}).ServeHTTP(rec, req)

		if rec.Code != http.StatusNoContent {
			t.Fatalf("origin %s: status = %d, want %d", origin, rec.Code, http.StatusNoContent)
		}
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != origin {
			t.Fatalf("origin %s: Access-Control-Allow-Origin = %q", origin, got)
		}
		if got := rec.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
			t.Fatalf("origin %s: Access-Control-Allow-Credentials = %q, want true", origin, got)
		}
	}
}

func TestAuthCORSRejectsUnknownOrigin(t *testing.T) {
	req := httptest.NewRequest(http.MethodOptions, "/api/session", nil)
	req.Header.Set("Origin", "https://unknown.example.com")
	req.Header.Set("Access-Control-Request-Method", http.MethodGet)
	rec := httptest.NewRecorder()

	NewRouter(Dependencies{
		AdminAllowedOrigins: []string{"https://admin.example.com"},
		AppAllowedOrigins:   []string{"https://app.example.com"},
	}).ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusForbidden)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("Access-Control-Allow-Origin = %q, want empty", got)
	}
}

func TestAdminOPTIONSWithoutOriginRequiresSession(t *testing.T) {
	req := httptest.NewRequest(http.MethodOptions, "/api/admin/users", nil)
	rec := httptest.NewRecorder()

	NewRouter(Dependencies{
		AdminAllowedOrigins: []string{"https://admin.example.com"},
		AuthHandlers:        testAuthHandlers(),
	}).ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestAppOPTIONSWithoutOriginRequiresSession(t *testing.T) {
	req := httptest.NewRequest(http.MethodOptions, "/api/app/observations", nil)
	rec := httptest.NewRecorder()

	NewRouter(Dependencies{
		AppAllowedOrigins: []string{"https://app.example.com"},
		AuthHandlers:      testAuthHandlers(),
	}).ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestReefCheckHomeRoutes(t *testing.T) {
	router := NewRouter(Dependencies{})
	for _, path := range []string{"/", "/public/reef-check/"} {
		t.Run(path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "珊瑚礁體檢｜志工記錄站") {
				t.Fatalf("expected Reef Check form at %s, got status %d", path, rec.Code)
			}
			guard := "/admin/device-access.js"
			guardRec := httptest.NewRecorder()
			router.ServeHTTP(guardRec, httptest.NewRequest(http.MethodGet, guard, nil))
			if !strings.Contains(rec.Body.String(), `src="`+guard+`"`) || guardRec.Code != http.StatusOK || guardRec.Body.Len() == 0 {
				t.Fatal("volunteer entry must serve the shared device guard without authentication")
			}
			for _, asset := range []string{"styles.css", "theme.css", "catalog.js", "app.js"} {
				assetPath := "/public/reef-check/" + asset
				if !strings.Contains(rec.Body.String(), `"`+assetPath+`"`) {
					t.Fatalf("missing absolute asset URL %s", assetPath)
				}
				assetRec := httptest.NewRecorder()
				router.ServeHTTP(assetRec, httptest.NewRequest(http.MethodGet, assetPath, nil))
				if assetRec.Code != http.StatusOK || assetRec.Body.Len() == 0 {
					t.Fatalf("asset %s: status %d, bytes %d", assetPath, assetRec.Code, assetRec.Body.Len())
				}
			}
		})
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/data-entry", nil))
	if rec.Code != http.StatusTemporaryRedirect || rec.Header().Get("Location") != "/" {
		t.Fatalf("data-entry should redirect home: status %d, location %q", rec.Code, rec.Header().Get("Location"))
	}
}
