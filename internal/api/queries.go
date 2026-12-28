package api

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/pm6422/luix-go/auth"
	"github.com/pm6422/luix-go/web"

	"github.com/pm6422/luix-db-admin/internal/engine"
	"github.com/pm6422/luix-db-admin/internal/service"
)

func (d databases) queryRoutes(r chi.Router) {
	handle := func(method, path string, h handler) { r.Method(method, path, h) }
	handle("POST", "/api/connections/{c}/databases", d.createDatabase)
	handle("DELETE", "/api/connections/{c}/databases", d.dropDatabase)
	handle("GET", "/api/connections/{c}/completion", d.completion)
	handle("POST", "/api/connections/{c}/execute", d.execute)
	handle("POST", "/api/executions/{id}/cancel", d.cancel)
	handle("POST", "/api/connections/{c}/rows/preview", d.previewChanges)
	handle("POST", "/api/connections/{c}/rows/apply", d.applyChanges)
	handle("GET", "/api/connections/{c}/history", d.history)
	handle("DELETE", "/api/connections/{c}/history", d.clearHistory)
	handle("GET", "/api/connections/{c}/tabs", d.tabs)
	handle("PUT", "/api/connections/{c}/tabs", d.saveTabs)
	handle("GET", "/api/saved-queries", d.savedQueries)
	handle("POST", "/api/saved-queries", d.saveQuery)
	handle("PUT", "/api/saved-queries/{id}", d.saveQuery)
	handle("DELETE", "/api/saved-queries/{id}", d.deleteSavedQuery)
}

func user(r *http.Request) string { return auth.UserFromRequest(r).ID }

func (d databases) createDatabase(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Name string `json:"name"`
	}
	if err := readJSON(r, &body); err != nil {
		return err
	}
	if err := d.CreateDatabase(r.Context(), user(r), connection(r), body.Name); err != nil {
		return databaseError{err}
	}
	web.WriteJSON(w, http.StatusCreated, body)
	return nil
}

func (d databases) dropDatabase(w http.ResponseWriter, r *http.Request) error {
	query := r.URL.Query()
	if err := d.DropDatabase(r.Context(), user(r), connection(r), query.Get("name"), query.Get("force") == "true"); err != nil {
		return databaseError{err}
	}
	web.WriteNoContent(w)
	return nil
}

func (d databases) completion(w http.ResponseWriter, r *http.Request) error {
	columns, err := d.Columns(r.Context(), location(r))
	return answer(w, columns, err)
}

// execute answers with one JSON object per line, as soon as each is known.
func (d databases) execute(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		service.Location
		SQL       string `json:"sql"`
		Confirmed bool   `json:"confirmed"`
	}
	if err := readJSON(r, &body); err != nil {
		return err
	}
	body.Connection = connection(r)
	stream := json.NewEncoder(w)
	controller := http.NewResponseController(w)
	started := false
	err := d.Execute(r.Context(), user(r), body.Location, body.SQL, body.Confirmed, func(event any) {
		if !started {
			started = true
			w.Header().Set("Content-Type", "application/x-ndjson")
			w.Header().Set("X-Accel-Buffering", "no") // nginx would keep the answer until its end
		}
		_ = stream.Encode(event) // when the browser has left, the request is cancelled anyway
		_ = controller.Flush()
	})
	if err != nil {
		return databaseError{err}
	}
	return nil
}

func (d databases) cancel(w http.ResponseWriter, r *http.Request) error {
	if err := d.Cancel(user(r), chi.URLParam(r, "id")); err != nil {
		return err
	}
	web.WriteNoContent(w)
	return nil
}

type changesRequest struct {
	service.Location
	Name    string          `json:"name"`
	Changes []engine.Change `json:"changes"`
}

func (d databases) previewChanges(w http.ResponseWriter, r *http.Request) error {
	var body changesRequest
	if err := readJSON(r, &body); err != nil {
		return err
	}
	body.Connection = connection(r)
	statements, err := d.PreviewChanges(r.Context(), body.Location, body.Name, body.Changes)
	return answer(w, statements, err)
}

func (d databases) applyChanges(w http.ResponseWriter, r *http.Request) error {
	var body changesRequest
	if err := readJSON(r, &body); err != nil {
		return err
	}
	body.Connection = connection(r)
	if err := d.ApplyChanges(r.Context(), user(r), body.Location, body.Name, body.Changes); err != nil {
		return databaseError{err}
	}
	web.WriteNoContent(w)
	return nil
}

func (d databases) history(w http.ResponseWriter, r *http.Request) error {
	entries, err := d.History(r.Context(), user(r), connection(r))
	if err != nil {
		return err
	}
	web.WriteJSON(w, http.StatusOK, entries)
	return nil
}

func (d databases) clearHistory(w http.ResponseWriter, r *http.Request) error {
	if err := d.ClearHistory(r.Context(), user(r), connection(r)); err != nil {
		return err
	}
	web.WriteNoContent(w)
	return nil
}

func (d databases) tabs(w http.ResponseWriter, r *http.Request) error {
	tabs, err := d.Tabs(r.Context(), user(r), connection(r))
	if err != nil {
		return err
	}
	web.WriteJSON(w, http.StatusOK, tabs)
	return nil
}

func (d databases) saveTabs(w http.ResponseWriter, r *http.Request) error {
	var tabs []service.Tab
	if err := readJSON(r, &tabs); err != nil {
		return err
	}
	if err := d.SaveTabs(r.Context(), user(r), connection(r), tabs); err != nil {
		return err
	}
	web.WriteNoContent(w)
	return nil
}

func (d databases) savedQueries(w http.ResponseWriter, r *http.Request) error {
	queries, err := d.SavedQueries(r.Context(), user(r))
	if err != nil {
		return err
	}
	web.WriteJSON(w, http.StatusOK, queries)
	return nil
}

func (d databases) saveQuery(w http.ResponseWriter, r *http.Request) error {
	var query service.SavedQuery
	if err := readJSON(r, &query); err != nil {
		return err
	}
	query.ID = chi.URLParam(r, "id") // empty for a new one
	saved, err := d.SaveQuery(r.Context(), user(r), query)
	if err != nil {
		return err
	}
	web.WriteJSON(w, http.StatusOK, saved)
	return nil
}

func (d databases) deleteSavedQuery(w http.ResponseWriter, r *http.Request) error {
	if err := d.DeleteSavedQuery(r.Context(), user(r), chi.URLParam(r, "id")); err != nil {
		return err
	}
	web.WriteNoContent(w)
	return nil
}
