package api

import (
	"net/http"
	"net/url"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/pm6422/luix-go/web"

	"github.com/pm6422/luix-db-admin/internal/engine"
	"github.com/pm6422/luix-db-admin/internal/service"
)

type databases struct{ *service.Service }

func (d databases) routes(r chi.Router) {
	handle := func(method, path string, h handler) { r.Method(method, path, h) }
	handle("GET", "/api/connections", d.list)
	handle("POST", "/api/connections", d.create)
	handle("POST", "/api/connections/test", d.test)
	handle("GET", "/api/sqlite-files", d.sqliteFiles)
	handle("PUT", "/api/connections/{c}", d.update)
	handle("DELETE", "/api/connections/{c}", d.delete)
	handle("POST", "/api/connections/{c}/disconnect", d.disconnect)
	handle("GET", "/api/connections/{c}/overview", d.overview)
	handle("GET", "/api/connections/{c}/schemas", d.schemas)
	handle("GET", "/api/connections/{c}/objects", d.objects)
	handle("GET", "/api/connections/{c}/table", d.table)
	handle("POST", "/api/connections/{c}/rows/query", d.rows)
	handle("POST", "/api/connections/{c}/rows/count", d.count)
	handle("POST", "/api/connections/{c}/rows/cell", d.cell)
}

// connection is the key from the path, which chi leaves escaped.
func connection(r *http.Request) string {
	key, err := url.PathUnescape(chi.URLParam(r, "c"))
	if err != nil {
		return ""
	}
	return key
}

func location(r *http.Request) service.Location {
	q := r.URL.Query()
	return service.Location{Connection: connection(r), Database: q.Get("database"), Schema: q.Get("schema")}
}

func (d databases) list(w http.ResponseWriter, r *http.Request) error {
	list, err := d.List(r.Context())
	if err != nil {
		return err
	}
	web.WriteJSON(w, http.StatusOK, list)
	return nil
}

func (d databases) create(w http.ResponseWriter, r *http.Request) error {
	var form service.ConnectionForm
	if err := readJSON(r, &form); err != nil {
		return err
	}
	created, err := d.Create(r.Context(), form)
	if err != nil {
		return err
	}
	web.WriteJSON(w, http.StatusCreated, created)
	return nil
}

func (d databases) update(w http.ResponseWriter, r *http.Request) error {
	var form service.ConnectionForm
	if err := readJSON(r, &form); err != nil {
		return err
	}
	updated, err := d.Update(r.Context(), connection(r), form)
	if err != nil {
		return err
	}
	web.WriteJSON(w, http.StatusOK, updated)
	return nil
}

func (d databases) delete(w http.ResponseWriter, r *http.Request) error {
	if err := d.Delete(r.Context(), connection(r)); err != nil {
		return err
	}
	web.WriteNoContent(w)
	return nil
}

func (d databases) disconnect(w http.ResponseWriter, r *http.Request) error {
	if err := d.Disconnect(r.Context(), connection(r)); err != nil {
		return err
	}
	web.WriteNoContent(w)
	return nil
}

func (d databases) test(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Key string `json:"key"` // empty for a new connection
		service.ConnectionForm
	}
	if err := readJSON(r, &body); err != nil {
		return err
	}
	version, err := d.Test(r.Context(), body.Key, body.ConnectionForm)
	return answer(w, map[string]string{"version": version}, err)
}

func (d databases) sqliteFiles(w http.ResponseWriter, _ *http.Request) error {
	web.WriteJSON(w, http.StatusOK, d.SQLiteFiles())
	return nil
}

func (d databases) overview(w http.ResponseWriter, r *http.Request) error {
	overview, err := d.Overview(r.Context(), connection(r))
	return answer(w, overview, err)
}

func (d databases) schemas(w http.ResponseWriter, r *http.Request) error {
	schemas, err := d.Schemas(r.Context(), location(r))
	return answer(w, schemas, err)
}

func (d databases) objects(w http.ResponseWriter, r *http.Request) error {
	objects, err := d.Objects(r.Context(), location(r))
	return answer(w, objects, err)
}

func (d databases) table(w http.ResponseWriter, r *http.Request) error {
	table, err := d.Table(r.Context(), location(r), r.URL.Query().Get("name"))
	return answer(w, table, err)
}

type rowsRequest struct {
	service.Location
	Name    string          `json:"name"`
	Filters []engine.Filter `json:"filters"`
	Sort    []engine.Sort   `json:"sort"`
	Limit   int             `json:"limit"`
	Offset  int             `json:"offset"`
	Column  string          `json:"column"`
	Key     []string        `json:"key"`
}

func readRowsRequest(r *http.Request) (rowsRequest, error) {
	var body rowsRequest
	err := readJSON(r, &body)
	body.Connection = connection(r)
	return body, err
}

func (d databases) rows(w http.ResponseWriter, r *http.Request) error {
	body, err := readRowsRequest(r)
	if err != nil {
		return err
	}
	rows, err := d.Rows(r.Context(), body.Location, engine.RowQuery{
		Table: engine.TableRef{Name: body.Name}, Filters: body.Filters, Sort: body.Sort, Limit: body.Limit, Offset: body.Offset,
	})
	return answer(w, rows, err)
}

func (d databases) count(w http.ResponseWriter, r *http.Request) error {
	body, err := readRowsRequest(r)
	if err != nil {
		return err
	}
	count, err := d.Count(r.Context(), body.Location, body.Name, body.Filters)
	return answer(w, map[string]int64{"count": count}, err)
}

// cell sends one complete value as it is. It is never displayed by the browser itself.
func (d databases) cell(w http.ResponseWriter, r *http.Request) error {
	body, err := readRowsRequest(r)
	if err != nil {
		return err
	}
	cell, err := d.Cell(r.Context(), body.Location, engine.CellQuery{Table: engine.TableRef{Name: body.Name}, Column: body.Column, Key: body.Key})
	if err != nil {
		return databaseError{err}
	}
	if cell.Null {
		web.WriteNoContent(w)
		return nil
	}
	contentType := "text/plain; charset=utf-8"
	if cell.Binary {
		contentType = "application/octet-stream"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", "attachment")
	w.Header().Set("Content-Length", strconv.Itoa(len(cell.Data)))
	_, _ = w.Write(cell.Data)
	return nil
}
