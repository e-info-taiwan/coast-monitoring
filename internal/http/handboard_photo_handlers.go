package httpx

import (
	"coast-monitoring/internal/service"
	"context"
	"github.com/go-chi/chi/v5"
	"io"
	"net/http"
	"strconv"
)

func (h *AppHandlers) UploadReefHandboardPhoto(w http.ResponseWriter, r *http.Request) {
	if h == nil {
		writeError(w, 503, "照片上傳未啟用")
		return
	}
	store, ok := h.ReefData.(interface {
		UploadHandboardPhoto(context.Context, service.HandboardPhotoUpload) (service.HandboardPhoto, error)
	})
	if !ok {
		writeError(w, 503, "照片上傳未啟用")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, service.MaxHandboardPhotoBytes+(64<<10))
	if err := r.ParseMultipartForm(service.MaxHandboardPhotoBytes + (64 << 10)); err != nil {
		writeError(w, 400, "照片格式錯誤或超過 5 MB")
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	f, header, err := r.FormFile("photo")
	if err != nil {
		writeError(w, 400, "缺少手板照片")
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, service.MaxHandboardPhotoBytes+1))
	if err != nil {
		writeError(w, 400, "照片讀取失敗")
		return
	}
	site, _ := strconv.Atoi(r.FormValue("site_id"))
	out, err := store.UploadHandboardPhoto(r.Context(), service.HandboardPhotoUpload{OriginalFilename: header.Filename, ActivityCode: r.FormValue("activity_code"), SiteID: site, SurveyDate: r.FormValue("survey_date"), Method: r.FormValue("method"), Bytes: data})
	if err != nil {
		writeServiceError(w, err, "照片上傳失敗")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 201, out)
}
func (h *AdminHandlers) ReefHandboardPhoto(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireReefDataAdmin(w, r, h != nil && h.ReefData != nil); !ok {
		return
	}
	store, ok := h.ReefData.(interface {
		HandboardPhoto(context.Context, string) ([]byte, string, error)
	})
	if !ok {
		writeError(w, 503, "照片讀取未啟用")
		return
	}
	data, kind, err := store.HandboardPhoto(r.Context(), chi.URLParam(r, "photo"))
	if err != nil {
		writeServiceError(w, err, "照片讀取失敗")
		return
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Write(data)
}
