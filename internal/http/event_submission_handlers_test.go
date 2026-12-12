package httpx

import (
	"coast-monitoring/internal/policy"
	"coast-monitoring/internal/service"
	"context"
	"encoding/json"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"net/http/httptest"
	"testing"
)

type mergeHandlerFake struct {
	dataHandlerStub
	merger uuid.UUID
	action string
	input  service.EventMergeInput
}

func (f *mergeHandlerFake) MergeReview(context.Context, int) (service.EventMergeReview, error) {
	return service.EventMergeReview{Version: "v1", Event: service.ReefDataEvent{ReviewStatus: "merged", MergedBy: &f.merger}}, nil
}
func (f *mergeHandlerFake) MergeEvent(_ context.Context, _ int, in service.EventMergeInput, _ policy.User) error {
	f.action = "merge"
	f.input = in
	return nil
}
func (f *mergeHandlerFake) ConfirmEvent(_ context.Context, _ int, version string, _ policy.User) error {
	f.action = "confirm"
	f.input.Version = version
	return nil
}
func TestEventMergeHandlersAuthorizeAndDispatch(t *testing.T) {
	fake := &mergeHandlerFake{merger: uuid.New()}
	h := &AdminHandlers{ReefData: fake}
	for _, action := range []string{"merge", "confirm"} {
		for _, role := range []policy.Role{policy.RoleVolunteer, policy.RoleAdmin} {
			req := dataHandlerRequest("POST", "/", `{"version":"v1","resolutions":{}}`, role)
			route := chi.NewRouteContext()
			route.URLParams.Add("id", "1")
			route.URLParams.Add("action", action)
			req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, route))
			w := httptest.NewRecorder()
			h.EventMerge(w, req)
			expected := 200
			if role == policy.RoleVolunteer {
				expected = 403
			}
			if w.Code != expected {
				t.Fatalf("%s %s=%d %s", role, action, w.Code, w.Body)
			}
			if role == policy.RoleAdmin && (fake.action != action || fake.input.Version != "v1") {
				t.Fatal("wrong workflow action")
			}
		}
	}
	for _, same := range []bool{false, true} {
		req := dataHandlerRequest("GET", "/", "", policy.RoleAdmin)
		actor, _ := currentUser(req)
		if same {
			fake.merger = actor.ID
		} else {
			fake.merger = uuid.New()
		}
		route := chi.NewRouteContext()
		route.URLParams.Add("id", "1")
		req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, route))
		w := httptest.NewRecorder()
		h.EventMerge(w, req)
		var review service.EventMergeReview
		if err := json.Unmarshal(w.Body.Bytes(), &review); err != nil {
			t.Fatal(err)
		}
		if review.CanConfirm == same {
			t.Fatal("incorrect self-confirm UI permission")
		}
		if w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("review response cached")
		}
	}
}
func TestMergeRoutesRequireAuthentication(t *testing.T) {
	for _, route := range []struct{ method, path string }{{"GET", "/api/admin/reef-check-data/events/1/merge"}, {"POST", "/api/admin/reef-check-data/events/1/merge"}, {"POST", "/api/admin/reef-check-data/events/1/confirm"}} {
		w := httptest.NewRecorder()
		NewRouter(Dependencies{AuthHandlers: testAuthHandlers(), AdminHandlers: &AdminHandlers{ReefData: &mergeHandlerFake{}}}).ServeHTTP(w, httptest.NewRequest(route.method, route.path, nil))
		if w.Code != 401 {
			t.Fatalf("%s=%d", route.path, w.Code)
		}
	}
}

func (f *mergeHandlerFake) StartEventEdit(_ context.Context, _ int, version string, _ policy.User) (int64, error) {
	f.action = "edit"
	f.input.Version = version
	return 9, nil
}
func (f *mergeHandlerFake) EditEventSubmission(_ context.Context, _ int, _ int64, in service.EventSubmissionEdit, _ policy.User) error {
	f.action = "save-submission"
	f.input = service.EventMergeInput{Version: in.Version, Resolutions: in.Resolutions}
	return nil
}
func TestSubmissionEditingRequiresAdminAndDispatches(t *testing.T) {
	for _, method := range []string{"POST", "PATCH"} {
		for _, role := range []policy.Role{policy.RoleVolunteer, policy.RoleAdmin} {
			fake := &mergeHandlerFake{}
			h := &AdminHandlers{ReefData: fake}
			req := dataHandlerRequest(method, "/", `{"version":"v3","resolutions":{}}`, role)
			route := chi.NewRouteContext()
			route.URLParams.Add("id", "7")
			route.URLParams.Add("submission", "9")
			req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, route))
			w := httptest.NewRecorder()
			h.EditEventSubmission(w, req)
			expected := 403
			if role == policy.RoleAdmin {
				expected = 200
				if method == "POST" {
					expected = 201
				}
			}
			if w.Code != expected {
				t.Fatalf("%s %s=%d %s", method, role, w.Code, w.Body)
			}
			if role == policy.RoleVolunteer && fake.action != "" {
				t.Fatal("volunteer wrote an admin draft")
			}
			if role == policy.RoleAdmin && fake.input.Version != "v3" {
				t.Fatal("draft version lost")
			}
		}
	}
}

type reviewedPublicationFake struct {
	prdPublicReefFake
	version string
}

func (f *reviewedPublicationFake) SetReviewedPublication(_ context.Context, _ int, _ string, _ string, version string) error {
	f.version = version
	if version != "review-v3" {
		return service.ErrConflict
	}
	return nil
}
func TestPublicationUsesReviewedVersion(t *testing.T) {
	for _, version := range []string{"", "review-v3"} {
		fake := &reviewedPublicationFake{}
		h := &PublicHandlers{Reef: fake}
		body, _ := json.Marshal(map[string]any{"publication_status": "published", "version": version, "confirm": true})
		req := dataHandlerRequest("PATCH", "/", string(body), policy.RoleAdmin)
		route := chi.NewRouteContext()
		route.URLParams.Add("id", "7")
		req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, route))
		w := httptest.NewRecorder()
		h.Publish(w, req)
		expected := 409
		if version != "" {
			expected = 200
		}
		if w.Code != expected || fake.version != version {
			t.Fatalf("version %q status %d body %s", version, w.Code, w.Body)
		}
	}
}
