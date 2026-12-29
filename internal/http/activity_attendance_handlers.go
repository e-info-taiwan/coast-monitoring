package httpx

import (
	"coast-monitoring/internal/repository"
	"coast-monitoring/internal/service"
	"context"
	"github.com/go-chi/chi/v5"
	"net/http"
)

type attendanceStore interface {
	AttendanceWorkspace(context.Context) (repository.AttendanceWorkspace, error)
	PreviewAttendance(context.Context, service.AttendanceImport) (repository.AttendanceImportResult, error)
	ImportAttendance(context.Context, service.AttendanceImport, string) (repository.AttendanceImportResult, error)
	ReconcileAttendance(context.Context, string) (repository.AttendanceImportResult, error)
	SaveAttendance(context.Context, service.AttendanceDecision, string) (int, error)
	ReviewAttendance(context.Context, int, service.AttendanceDecision, string) error
	RevokeAttendance(context.Context, int, service.AttendanceDecision, string) error
}

func (h *AdminHandlers) ActivityAttendance(w http.ResponseWriter, r *http.Request) {
	actor, ok := requireReefDataAdmin(w, r, h != nil && h.ReefData != nil)
	if !ok {
		return
	}
	store, ok := h.ReefData.(attendanceStore)
	if !ok {
		writeError(w, 503, "活動出席尚未啟用")
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	if r.Method == http.MethodGet {
		out, e := store.AttendanceWorkspace(r.Context())
		if e != nil {
			writeServiceError(w, e, "")
			return
		}
		writeJSON(w, 200, out)
		return
	}
	action := chi.URLParam(r, "action")
	if action == "reconcile" {
		out, e := store.ReconcileAttendance(r.Context(), actor.ID.String())
		if e != nil {
			writeServiceError(w, e, "")
			return
		}
		writeJSON(w, 200, out)
		return
	}
	if action == "preview" || action == "import" {
		var in service.AttendanceImport
		if !decodeAdminJSON(w, r, &in) {
			return
		}
		var out repository.AttendanceImportResult
		var e error
		if action == "preview" {
			out, e = store.PreviewAttendance(r.Context(), in)
		} else {
			out, e = store.ImportAttendance(r.Context(), in, actor.ID.String())
		}
		if e != nil {
			writeServiceError(w, e, "")
			return
		}
		writeJSON(w, 200, out)
		return
	}
	var in service.AttendanceDecision
	if !decodeAdminJSON(w, r, &in) {
		return
	}
	if r.Method == http.MethodPost {
		id, e := store.SaveAttendance(r.Context(), in, actor.ID.String())
		if e != nil {
			writeServiceError(w, e, "")
			return
		}
		writeJSON(w, 200, map[string]int{"id": id})
		return
	}
	id, ok := reefDataID(w, r)
	if !ok {
		return
	}
	var e error
	if action == "review" {
		e = store.ReviewAttendance(r.Context(), id, in, actor.ID.String())
	} else {
		e = store.RevokeAttendance(r.Context(), id, in, actor.ID.String())
	}
	if e != nil {
		writeServiceError(w, e, "")
		return
	}
	writeJSON(w, 200, map[string]bool{"saved": true})
}
