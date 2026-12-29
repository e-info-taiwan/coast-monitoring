package httpx

import (
	"coast-monitoring/internal/service"
	"context"
	"fmt"
	"github.com/go-chi/chi/v5"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

func (h *AdminHandlers) ReefAnnualBackup(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireReefDataAdmin(w, r, h != nil && h.ReefData != nil); !ok {
		return
	}
	store, ok := h.ReefData.(interface {
		AnnualBackupManifest(context.Context, int) (service.AnnualBackupManifest, error)
		WriteAnnualBackup(context.Context, io.Writer, int, int, int, string) error
	})
	if !ok {
		writeError(w, 503, "年度備份尚未啟用")
		return
	}
	year, err := strconv.Atoi(chi.URLParam(r, "year"))
	if err != nil || year < 1900 || year > 2100 {
		writeError(w, 400, "年度無效")
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	if !strings.HasSuffix(r.URL.Path, ".zip") {
		out, err := store.AnnualBackupManifest(r.Context(), year)
		if err != nil {
			writeServiceError(w, err, "")
			return
		}
		writeJSON(w, 200, out)
		return
	}
	offset, err := strconv.Atoi(r.URL.Query().Get("offset"))
	if err != nil || offset < 0 {
		writeError(w, 400, "批次位置無效")
		return
	}
	file, err := os.CreateTemp("", "reef-annual-*.zip")
	if err != nil {
		writeError(w, 500, "無法建立備份")
		return
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if err = store.WriteAnnualBackup(r.Context(), file, year, offset, 25, r.URL.Query().Get("version")); err != nil {
		writeServiceError(w, err, "備份失敗，未提供部分檔案")
		return
	}
	if _, err = file.Seek(0, io.SeekStart); err != nil {
		writeError(w, 500, "備份讀取失敗")
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="reef-originals-%d-part-%d.zip"`, year, offset/25+1))
	http.ServeContent(w, r, "backup.zip", time.Now(), file)
}
