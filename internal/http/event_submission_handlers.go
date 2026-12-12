package httpx

import (
	"coast-monitoring/internal/policy"
	"coast-monitoring/internal/service"
	"context"
	"github.com/go-chi/chi/v5"
	"net/http"
	"strconv"
)

type eventMergeStore interface {
	MergeReview(context.Context, int) (service.EventMergeReview, error)
	MergeEvent(context.Context, int, service.EventMergeInput, policy.User) error
	ConfirmEvent(context.Context, int, string, policy.User) error
}

func (h *AdminHandlers) EventMerge(w http.ResponseWriter, r *http.Request) {
	actor, ok := requireReefDataAdmin(w, r, h != nil && h.ReefData != nil)
	if !ok {
		return
	}
	store, ok := h.ReefData.(eventMergeStore)
	if !ok {
		writeError(w, 503, "合併流程未啟用")
		return
	}
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil || id <= 0 {
		writeError(w, 400, "場次識別無效")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodGet {
		review, e := store.MergeReview(r.Context(), id)
		if e != nil {
			writeServiceError(w, e, "無法載入合併資料")
			return
		}
		review.CanConfirm = review.Event.ReviewStatus == "merged" && review.Event.MergedBy != nil && *review.Event.MergedBy != actor.ID
		writeJSON(w, 200, review)
		return
	}
	var in service.EventMergeInput
	if !decodeAdminJSON(w, r, &in) {
		return
	}
	if chi.URLParam(r, "action") == "confirm" {
		err = store.ConfirmEvent(r.Context(), id, in.Version, actor)
	} else {
		err = store.MergeEvent(r.Context(), id, in, actor)
	}
	if err != nil {
		writeServiceError(w, err, "審核操作失敗")
		return
	}
	writeJSON(w, 200, map[string]string{"status": "ok"})
}

type eventSubmissionEditor interface {
	StartEventEdit(context.Context, int, string, policy.User) (int64, error)
	EditEventSubmission(context.Context, int, int64, service.EventSubmissionEdit, policy.User) error
}

func (h *AdminHandlers) EditEventSubmission(w http.ResponseWriter, r *http.Request) {
	actor, ok := requireReefDataAdmin(w, r, h != nil && h.ReefData != nil)
	if !ok {
		return
	}
	store, ok := h.ReefData.(eventSubmissionEditor)
	if !ok {
		writeError(w, 503, "草稿修改未啟用")
		return
	}
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil || id <= 0 {
		writeError(w, 400, "場次識別無效")
		return
	}
	var in service.EventSubmissionEdit
	if !decodeAdminJSON(w, r, &in) {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodPost {
		sid, e := store.StartEventEdit(r.Context(), id, in.Version, actor)
		if e != nil {
			writeServiceError(w, e, "無法建立修改草稿")
			return
		}
		writeJSON(w, 201, map[string]any{"submission_id": sid})
		return
	}
	sid, err := strconv.ParseInt(chi.URLParam(r, "submission"), 10, 64)
	if err != nil || sid <= 0 {
		writeError(w, 400, "紀錄識別無效")
		return
	}
	if err = store.EditEventSubmission(r.Context(), id, sid, in, actor); err != nil {
		writeServiceError(w, err, "無法儲存草稿")
		return
	}
	writeJSON(w, 200, map[string]string{"status": "saved"})
}
