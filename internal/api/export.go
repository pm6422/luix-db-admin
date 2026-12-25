package api

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/pm6422/luix-go/web"

	"github.com/pm6422/luix-db-admin/internal/service"
)

// maxStall ends a download whose browser does not take any data, because the export keeps a
// transaction open on the database.
const maxStall = 5 * time.Minute

func (d databases) exportRoutes(r chi.Router) {
	r.Method("POST", "/api/connections/{c}/export", handler(d.prepareExport))
	r.Method("GET", "/api/exports/{id}", handler(d.download))
}

func (d databases) prepareExport(w http.ResponseWriter, r *http.Request) error {
	var form service.ExportForm
	if err := readJSON(r, &form); err != nil {
		return err
	}
	form.Connection = connection(r)
	id, name, err := d.PrepareExport(r.Context(), user(r), form)
	if err != nil {
		return databaseError{err}
	}
	web.WriteJSON(w, http.StatusCreated, map[string]string{"id": id, "name": name})
	return nil
}

func (d databases) download(w http.ResponseWriter, r *http.Request) error {
	export, err := d.TakeExport(user(r), chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	defer export.Close()
	defer context.AfterFunc(r.Context(), export.Close)() // the database may be busy when the browser leaves
	h := w.Header()
	h.Set("Content-Type", "application/octet-stream") // never displayed
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": export.Name}))
	h.Set("X-Accel-Buffering", "no")
	controller := http.NewResponseController(w)
	buffer := make([]byte, 64<<10)
	for {
		n, err := export.Read(buffer)
		if n > 0 {
			_ = controller.SetWriteDeadline(time.Now().Add(maxStall))
			if _, err := w.Write(buffer[:n]); err != nil {
				return nil
			}
			_ = controller.Flush()
		}
		switch {
		case errors.Is(err, io.EOF):
			_ = controller.SetWriteDeadline(time.Time{})
			return nil
		case err != nil:
			if !service.IsStopped(err) {
				slog.Error("An export failed after it had started.", "error", err)
			}
			panic(http.ErrAbortHandler) // the browser must not take the file for complete
		}
		if r.Context().Err() != nil {
			return nil
		}
	}
}
