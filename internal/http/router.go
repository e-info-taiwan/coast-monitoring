package httpx

import (
	"encoding/json"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-chi/chi/v5"
)

func init() {
	_ = mime.AddExtensionType(".mjs", "text/javascript; charset=utf-8")
}

type Dependencies struct {
	PublicHandlers      *PublicHandlers
	AuthHandlers        *AuthHandlers
	AdminHandlers       *AdminHandlers
	AppHandlers         *AppHandlers
	CronHandlers        *CronHandlers
	AdminAllowedOrigins []string
	AppAllowedOrigins   []string
}

func NewRouter(deps Dependencies) http.Handler {
	r := chi.NewRouter()
	healthHandler := func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}
	r.Get("/healthz", healthHandler)
	r.Get("/health", healthHandler)
	r.Get("/api/healthz", healthHandler)
	r.Group(func(r chi.Router) {
		r.Use(deps.CORS(appendOrigins(deps.AdminAllowedOrigins, deps.AppAllowedOrigins)))
		r.Options("/api/session", noContent)
		r.Get("/api/session", deps.AuthHandlers.Session)
		r.Options("/api/auth/password", noContent)
		r.Post("/api/auth/password", deps.AuthHandlers.PasswordLogin)
		r.Options("/api/auth/google/start", noContent)
		r.Get("/api/auth/google/start", deps.AuthHandlers.GoogleStart)
		r.Options("/api/auth/google/callback", noContent)
		r.Get("/api/auth/google/callback", deps.AuthHandlers.GoogleCallback)
		r.Options("/api/auth/logout", noContent)
		r.Post("/api/auth/logout", deps.AuthHandlers.Logout)
	})
	r.Route("/api/admin", func(r chi.Router) {
		r.Use(deps.CORS(deps.AdminAllowedOrigins))
		r.Use(deps.RequireSession)
		r.Use(deps.RequireAdmin)
		r.Get("/public-audit", deps.PublicHandlers.Audit)
		r.Get("/public-content/{kind}", deps.PublicHandlers.Contents)
		r.Post("/public-content/{kind}", deps.PublicHandlers.SaveContent)
		r.Patch("/public-content/{kind}/{id}", deps.PublicHandlers.SaveContent)
		r.Get("/users", deps.AdminHandlers.ListUsers)
		r.Post("/users", deps.AdminHandlers.CreateUser)
		r.Patch("/users/{id}", deps.AdminHandlers.UpdateUser)
		r.Delete("/users/{id}", deps.AdminHandlers.DisableUser)
		r.Get("/locations", deps.AdminHandlers.ListLocations)
		r.Post("/locations", deps.AdminHandlers.CreateLocation)
		r.Patch("/locations/{id}", deps.AdminHandlers.UpdateLocation)
		r.Delete("/locations/{id}", deps.AdminHandlers.DeleteLocation)
		r.Get("/species", deps.AdminHandlers.ListSpecies)
		r.Post("/species", deps.AdminHandlers.CreateSpecies)
		r.Patch("/species/{id}", deps.AdminHandlers.UpdateSpecies)
		r.Delete("/species/{id}", deps.AdminHandlers.DeleteSpecies)
		r.Get("/observations", deps.AdminHandlers.ListObservations)
		r.Patch("/observations/{id}", deps.AdminHandlers.UpdateObservation)
		r.Delete("/observations/{id}", deps.AdminHandlers.DeleteObservation)
		r.Get("/audit-logs", deps.AdminHandlers.ListAuditLogs)
		r.Patch("/reef-check-data/events/{id}/publication", deps.PublicHandlers.Publish)
		r.Post("/reef-check-data/events/{id}/edit", deps.AdminHandlers.EditEventSubmission)
		r.Patch("/reef-check-data/events/{id}/submissions/{submission}", deps.AdminHandlers.EditEventSubmission)
		r.Get("/reef-check-data/events/{id}/merge", deps.AdminHandlers.EventMerge)
		r.Post("/reef-check-data/events/{id}/{action:merge|confirm}", deps.AdminHandlers.EventMerge)
		r.Get("/reef-import/site-matches", deps.AdminHandlers.ReefImportSiteMatches)
		r.Patch("/reef-import/site-matches/{id}", deps.AdminHandlers.ReefImportSiteMatches)
		r.Post("/reef-check-data/events/{id}/identity", deps.AdminHandlers.ReefEventIdentity)
		r.Get("/reef-check-data/backups/{year}", deps.AdminHandlers.ReefAnnualBackup)
		r.Get("/reef-check-data/backups/{year}/archive.zip", deps.AdminHandlers.ReefAnnualBackup)
		r.Get("/reef-check-data/events", deps.AdminHandlers.ListReefDataEvents)
		r.Get("/reef-check-data/reports.xlsx", deps.AdminHandlers.ExportReefReports)
		r.Get("/reef-check-data/reports.zip", deps.AdminHandlers.ExportReefReports)
		r.Get("/reef-check-data/events/{id}/report.xlsx", deps.AdminHandlers.ExportReefReport)
		r.Get("/reef-check-data/events/{id}/report.zip", deps.AdminHandlers.ExportReefReport)
		r.Get("/reef-check-data/activities", deps.AdminHandlers.ReefActivities)
		r.Post("/reef-check-data/activities", deps.AdminHandlers.ReefActivities)
		r.Patch("/reef-check-data/activities/{id}", deps.AdminHandlers.ReefActivities)
		r.Post("/reef-check-data/events", deps.AdminHandlers.CreateReefDataEvent)
		r.Get("/reef-check-data/codes", deps.AdminHandlers.ReefDataCodes)
		r.Get("/reef-check-data/events/{id}", deps.AdminHandlers.GetReefDataEvent)
		r.Delete("/reef-check-data/events/{id}", deps.AdminHandlers.DeleteReefDataEvent)
		r.Patch("/reef-check-data/transects/{id}", deps.AdminHandlers.UpdateReefDataTransect)
		r.Get("/reef-check-data/handboard-photos/{photo}", deps.AdminHandlers.ReefHandboardPhoto)
		r.Get("/reef-check-data/air-temperature", deps.AdminHandlers.ReefAirEnvironment)
		r.Get("/cwa-air/stations", deps.AdminHandlers.ReefAirStations)
		r.Get("/reef-check-data/sites", deps.AdminHandlers.ReefDataSites)
		r.Get("/reef-check-data/users", deps.AdminHandlers.ReefDataUsers)
		r.Get("/reef-check-data/divers", deps.AdminHandlers.ReefDataDivers)
		r.Post("/reef-check-data/transects/{id}/participants", deps.AdminHandlers.AddReefDataParticipant)
		r.Delete("/reef-check-data/participants/{id}", deps.AdminHandlers.RemoveReefDataParticipant)

		r.Get("/divers", deps.AdminHandlers.ListDivers)
		r.Get("/activity-attendance", deps.AdminHandlers.ActivityAttendance)
		r.Post("/activity-attendance", deps.AdminHandlers.ActivityAttendance)
		r.Post("/activity-attendance/{action:preview|import|reconcile}", deps.AdminHandlers.ActivityAttendance)
		r.Patch("/activity-attendance/{action:review}/{id}", deps.AdminHandlers.ActivityAttendance)
		r.Patch("/activity-attendance/{id}", deps.AdminHandlers.ActivityAttendance)
		r.Post("/divers", deps.AdminHandlers.CreateDiver)
		r.Patch("/divers/{id}", deps.AdminHandlers.UpdateDiver)
		r.Delete("/divers/{id}", deps.AdminHandlers.DeleteDiver)

		r.Get("/sites", deps.AdminHandlers.ListSites)
		r.Get("/reef-locations", deps.PublicHandlers.LocationCharts)
		r.Post("/reef-locations", deps.PublicHandlers.LocationCharts)
		r.Patch("/reef-locations/{id}", deps.PublicHandlers.LocationCharts)
		r.Get("/reef-locations/{id}/display", deps.PublicHandlers.LocationCharts)
		r.Patch("/reef-locations/{id}/charts", deps.PublicHandlers.LocationCharts)
		r.Get("/sites/{id}/display", deps.PublicHandlers.SiteDisplay)
		r.Patch("/sites/{id}/charts", deps.PublicHandlers.SaveSiteDisplay)
		r.Patch("/sites/{id}/reports", deps.PublicHandlers.SaveSiteDisplay)
		r.Patch("/sites/{id}/groups", deps.PublicHandlers.SaveSiteDisplay)
		r.Post("/sites", deps.AdminHandlers.CreateSite)
		r.Patch("/sites/{id}", deps.AdminHandlers.UpdateSite)
		r.Delete("/sites/{id}", deps.AdminHandlers.DeleteSite)

		r.Get("/taxa", deps.AdminHandlers.ListTaxa)
		r.Post("/taxa", deps.AdminHandlers.CreateTaxon)
		r.Patch("/taxa/{id}", deps.AdminHandlers.UpdateTaxon)
		r.Delete("/taxa/{id}", deps.AdminHandlers.DeleteTaxon)

		r.Get("/substrate-types", deps.AdminHandlers.ListSubstrateTypes)
		r.Post("/substrate-types", deps.AdminHandlers.CreateSubstrateType)
		r.Patch("/substrate-types/{code}", deps.AdminHandlers.UpdateSubstrateType)
		r.Delete("/substrate-types/{code}", deps.AdminHandlers.DeleteSubstrateType)

		r.Get("/impact-types", deps.AdminHandlers.ListImpactTypes)
		r.Post("/impact-types", deps.AdminHandlers.CreateImpactType)
		r.Patch("/impact-types/{id}", deps.AdminHandlers.UpdateImpactType)
		r.Delete("/impact-types/{id}", deps.AdminHandlers.DeleteImpactType)

		r.Get("/cwa-marine/stations", deps.AdminHandlers.ListCWAMarineStations)
		r.Get("/cwa-marine/sea-temp", deps.AdminHandlers.GetCWAMarineSeaTemp)
		r.Post("/cwa-marine/sync", deps.AdminHandlers.SyncCWAMarine)
		r.Get("/cwa-marine/sync-status", deps.AdminHandlers.CWASyncStatus)
	})
	if deps.CronHandlers != nil {
		r.Post("/api/cron/sync-cwa-marine", deps.CronHandlers.SyncCWAMarine)
		r.Get("/api/cron/sync-cwa-marine", deps.CronHandlers.SyncCWAMarine)
	}
	r.Route("/api/app", func(r chi.Router) {
		r.Use(deps.CORS(deps.AppAllowedOrigins))
		r.Use(deps.RequireSession)
		r.Use(deps.RequireAppUser)
		r.Get("/session", deps.AppHandlers.Session)
		r.Get("/locations", deps.AppHandlers.ListLocations)
		r.Get("/species", deps.AppHandlers.ListSpecies)
		r.Get("/observations", deps.AppHandlers.ListObservations)
		r.Post("/observations", deps.AppHandlers.CreateObservation)
		r.Patch("/observations/{id}", deps.AppHandlers.UpdateObservation)
		r.Delete("/observations/{id}", deps.AppHandlers.DeleteObservation)
		r.Post("/reef-check/surveys", deps.AppHandlers.SubmitAppReefCheckSurvey)
	})
	r.Route("/api/public", func(r chi.Router) {
		r.Use(deps.CORS(appendOrigins(deps.AdminAllowedOrigins, deps.AppAllowedOrigins)))
		r.Use(deps.OptionalSession)
		r.Get("/content/{kind}", deps.PublicHandlers.Contents)
		r.Get("/reef-check/entry-sites", deps.AppHandlers.ListPublicReefCheckSites)
		r.With(newSubmissionLimiter()).Post("/reef-check/activities/verify", deps.AppHandlers.VerifyReefActivity)
		r.With(newSubmissionLimiter()).Post("/reef-check/activities/events", deps.AppHandlers.VerifyReefActivity)
		r.With(newSubmissionLimiter()).Post("/reef-check/handboard-photos", deps.AppHandlers.UploadReefHandboardPhoto)
		r.With(newSubmissionLimiter()).Post("/reef-check/entry-environment", deps.AppHandlers.ReefEntryEnvironment)
		r.Get("/reef-check/locations", deps.PublicHandlers.LocationCharts)
		r.Get("/reef-check/locations/{id}/display", deps.PublicHandlers.LocationCharts)
		r.Get("/reef-check/locations/{id}/series", deps.PublicHandlers.LocationCharts)
		r.Get("/reef-check/locations/{id}/export.csv", deps.PublicHandlers.LocationCharts)
		r.Get("/reef-check/sites", deps.PublicHandlers.Sites)
		r.Get("/reef-check/sites/{id}/display", deps.PublicHandlers.SiteDisplay)
		r.Get("/reef-check/sites/{id}/series", deps.PublicHandlers.Series)
		r.Get("/reef-check/sites/{id}/export.csv", deps.PublicHandlers.Series)
		r.Get("/reef-check/compare", deps.PublicHandlers.Compare)
		r.Get("/reef-check/compare.csv", deps.PublicHandlers.Compare)
		r.Get("/reef-check/config", deps.AppHandlers.GetPublicReefCheckConfig)
		r.With(newSubmissionLimiter()).Post("/reef-check/surveys", deps.AppHandlers.SubmitPublicReefCheckSurvey)
	})
	r.Handle("/site/*", http.StripPrefix("/site/", http.FileServer(http.Dir(staticDir("web/site")))))
	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFile(w, r, filepath.Join(staticDir("web/public/reef-check"), "index.html"))
	})
	for _, path := range []string{"/compare", "/activities"} {
		r.Get(path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-cache")
			http.ServeFile(w, r, filepath.Join(staticDir("web/site"), "index.html"))
		})
	}
	r.Get("/data-entry", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/", http.StatusTemporaryRedirect)
	})
	r.Get("/login", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/admin/", http.StatusTemporaryRedirect)
	})
	r.Handle("/admin/*", http.StripPrefix("/admin/", http.FileServer(http.Dir(staticDir("web/admin")))))
	r.Get("/reef-activities.html", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/admin/reef-activities.html", http.StatusTemporaryRedirect)
	})
	r.Get("/admin", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/admin/", http.StatusTemporaryRedirect)
	})
	r.Handle("/public/*", http.StripPrefix("/public/", http.FileServer(http.Dir(staticDir("web/public")))))
	adminFiles := http.FileServer(http.Dir(staticDir("web/admin")))
	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			http.NotFound(w, r)
			return
		}
		// Legacy absolute admin asset URLs are kept for its existing entry point.
		path := strings.TrimPrefix(r.URL.Path, "/")
		if !strings.Contains(path, "/") && (strings.HasSuffix(path, ".js") || strings.HasSuffix(path, ".mjs") || strings.HasSuffix(path, ".css")) {
			w.Header().Set("Cache-Control", "no-cache, must-revalidate")
			adminFiles.ServeHTTP(w, r)
			return
		}
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`<html lang="zh-Hant"><meta charset="utf-8"><title>找不到頁面</title><h1>找不到頁面</h1><a href="/">回到首頁</a></html>`))
	})
	return r
}

func noContent(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

func appendOrigins(left, right []string) []string {
	merged := make([]string, 0, len(left)+len(right))
	merged = append(merged, left...)
	merged = append(merged, right...)
	return merged
}

func staticDir(path string) string {
	candidates := []string{
		path,
		filepath.Join("..", path),
		filepath.Join("..", "..", path),
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate
		}
	}
	return path
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
