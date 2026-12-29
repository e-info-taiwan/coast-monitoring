package httpx

import (
	"coast-monitoring/internal/policy"
	"coast-monitoring/internal/repository"
	"coast-monitoring/internal/service"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

type attendanceFake struct {
	dataHandlerStub
	reads int
}

func (f *attendanceFake) AttendanceWorkspace(context.Context) (repository.AttendanceWorkspace, error) {
	f.reads++
	return repository.AttendanceWorkspace{}, nil
}
func (f *attendanceFake) PreviewAttendance(context.Context, service.AttendanceImport) (repository.AttendanceImportResult, error) {
	return repository.AttendanceImportResult{}, nil
}
func (f *attendanceFake) ImportAttendance(context.Context, service.AttendanceImport, string) (repository.AttendanceImportResult, error) {
	return repository.AttendanceImportResult{}, nil
}
func (f *attendanceFake) ReconcileAttendance(context.Context, string) (repository.AttendanceImportResult, error) {
	return repository.AttendanceImportResult{}, nil
}
func (f *attendanceFake) SaveAttendance(context.Context, service.AttendanceDecision, string) (int, error) {
	return 1, nil
}
func (f *attendanceFake) ReviewAttendance(context.Context, int, service.AttendanceDecision, string) error {
	return nil
}
func (f *attendanceFake) RevokeAttendance(context.Context, int, service.AttendanceDecision, string) error {
	return nil
}
func TestAttendanceHandlersAreAdminOnlyAndPrivate(t *testing.T) {
	fake := &attendanceFake{}
	h := &AdminHandlers{ReefData: fake}
	for _, role := range []policy.Role{policy.RoleVolunteer, policy.RoleAdmin} {
		w := httptest.NewRecorder()
		h.ActivityAttendance(w, dataHandlerRequest("GET", "/", "", role))
		want := 403
		if role == policy.RoleAdmin {
			want = 200
		}
		if w.Code != want {
			t.Fatal(w.Code, w.Body)
		}
		if want == 200 && w.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatal("private data may be cached")
		}
	}
	if fake.reads != 1 {
		t.Fatal("volunteer accessed attendance")
	}
	router := NewRouter(Dependencies{AuthHandlers: testAuthHandlers(), AdminHandlers: h})
	for _, tc := range []struct{ method, path string }{{"GET", "/api/admin/activity-attendance"}, {"POST", "/api/admin/activity-attendance"}, {"POST", "/api/admin/activity-attendance/preview"}, {"POST", "/api/admin/activity-attendance/import"}, {"POST", "/api/admin/activity-attendance/reconcile"}, {"PATCH", "/api/admin/activity-attendance/review/1"}, {"PATCH", "/api/admin/activity-attendance/1"}} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("unprotected %s: %d", tc.path, w.Code)
		}
	}
}
