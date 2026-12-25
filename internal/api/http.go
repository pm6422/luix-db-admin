package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/pm6422/luix-go/web"

	"github.com/pm6422/luix-db-admin/internal/engine"
	"github.com/pm6422/luix-db-admin/internal/service"
)

const maxBody = 4<<20 - 1 // just below the limit of web.DecodeJSON, which would cut the rest off

// databaseError marks a failure of a target database, whose message is meant for the user.
type databaseError struct{ error }

func (e databaseError) Unwrap() error { return e.error }

// handler reports failures as an error. It must not return one after it has started to answer.
type handler func(w http.ResponseWriter, r *http.Request) error

func (h handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	err := h(w, r)
	if err == nil || r.Context().Err() != nil { // the browser left
		return
	}
	var invalid *engine.InvalidError
	var database databaseError
	var statement *engine.StatementError
	var confirm *service.ConfirmError
	switch {
	case errors.As(err, &invalid):
		web.WriteError(w, http.StatusUnprocessableEntity, "INVALID", invalid.Message)
	case errors.As(err, &confirm):
		web.WriteJSON(w, http.StatusConflict, map[string]any{"error": "CONFIRM", "message": "Please confirm these statements", "statements": confirm.Statements})
	case errors.Is(err, engine.ErrConflict):
		web.WriteError(w, http.StatusConflict, "CONFLICT", "Someone else has changed or deleted one of the rows. Nothing was saved. Reload the rows to see their current values.")
	case errors.Is(err, service.ErrReadOnly):
		web.WriteError(w, http.StatusForbidden, "READ_ONLY", "This connection is read-only")
	case errors.Is(err, service.ErrLocked):
		web.WriteError(w, http.StatusForbidden, "LOCKED", "This connection is configured in the environment and cannot be changed here")
	case errors.Is(err, engine.ErrNotFound):
		web.WriteError(w, http.StatusNotFound, "NOT_FOUND", "It does not exist any more")
	// Not 502 or 504: proxies replace such answers by their own error page.
	case errors.Is(err, context.DeadlineExceeded):
		web.WriteError(w, http.StatusUnprocessableEntity, "TIMEOUT", "The database did not answer in time")
	case errors.As(err, &statement) && statement.Code == "55006": // PostgreSQL: object_in_use
		web.WriteError(w, http.StatusConflict, "IN_USE", statement.Error())
	case errors.As(err, &database):
		web.WriteError(w, http.StatusUnprocessableEntity, "DATABASE_ERROR", database.Error())
	default:
		slog.Error("Failed to handle a request.", "method", r.Method, "path", r.URL.Path, "error", err)
		web.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Something went wrong, see the server log")
	}
}

func readJSON(r *http.Request, dst any) error {
	if err := web.DecodeJSON(r, dst); err != nil {
		var large *http.MaxBytesError
		if errors.As(err, &large) {
			return engine.Invalid("This is too much at once: the limit is 4 MB")
		}
		return engine.Invalid("The request is not valid")
	}
	return nil
}

// answer writes the result of a query on a target database.
func answer[T any](w http.ResponseWriter, result T, err error) error {
	if err != nil {
		return databaseError{err}
	}
	web.WriteJSON(w, http.StatusOK, result)
	return nil
}
