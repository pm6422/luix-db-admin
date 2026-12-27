package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"runtime"
	"strings"
	"testing"
	"time"
)

// export prepares an export and returns the response of the download.
func (a *app) export(form fields) (string, *http.Response) {
	a.t.Helper()
	var prepared struct{ ID, Name string }
	if err := json.Unmarshal([]byte(a.call("POST", preset+"/export", form, 201)), &prepared); err != nil {
		a.t.Fatal(err)
	}
	resp, err := a.client.Get(a.url + "/api/exports/" + prepared.ID)
	if err != nil {
		a.t.Fatal(err)
	}
	a.t.Cleanup(func() { _ = resp.Body.Close() })
	return prepared.ID, resp
}

func TestExport(t *testing.T) {
	a := newApp(t)
	read := func(form fields) string {
		t.Helper()
		id, resp := a.export(form)
		data, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Disposition"), "attachment; filename") {
			t.Fatalf("%d %v %v", resp.StatusCode, resp.Header, err)
		}
		a.call("GET", "/api/exports/"+id, nil, 404) // only once
		return string(data)
	}
	if got := read(fields{"format": "csv", "name": "a/b", "sort": []fields{{"column": "id", "desc": true}}}); got != "id,v\r\n9007199254740993,<b>\r\n" {
		t.Errorf("%q", got)
	}
	if got := read(fields{"format": "csv", "sql": "SELECT 1 AS one, NULL AS x; -- end", "csv": fields{"delimiter": ";", "bom": true}}); got != "\ufeffone;x\r\n1;\r\n" {
		t.Errorf("%q", got)
	}
	if got := read(fields{"format": "sql", "structure": true, "data": true}); !strings.Contains(got, "CREATE TABLE") || !strings.Contains(got, `INSERT INTO "a/b"`) || !strings.HasSuffix(got, "-- The export is complete.\n") {
		t.Error(got)
	}

	for _, form := range []fields{
		{"format": "csv"}, {"format": "xml", "name": "a/b"}, {"format": "sql", "name": "a/b"}, {"format": "sql", "sql": "SELECT 1", "data": true},
		{"format": "csv", "sql": "SELECT 1; SELECT 2"},
		{"format": "csv", "name": "a/b", "filters": []fields{{"column": "absent", "op": "null"}}}, {"format": "csv", "name": "a/b", "csv": fields{"delimiter": "xx"}},
	} {
		a.call("POST", preset+"/export", form, 400)
	}
	for _, sql := range []string{"SELECT * FROM absent", `DELETE FROM "a/b" RETURNING id`} { // the database refuses
		a.call("POST", preset+"/export", fields{"format": "csv", "sql": sql}, 422)
	}
	a.call("POST", preset+"/export", fields{"format": "csv", "name": "absent"}, 404)
	a.call("POST", "/api/connections/none/export", fields{"format": "csv", "name": "x"}, 404)
	if a.count("id > 0") != `[["1"]]` {
		t.Error("an export has written")
	}
}

// A file that is not complete must not look like a finished download.
func TestExportFails(t *testing.T) {
	a := newApp(t)
	_, resp := a.export(fields{"format": "csv", "sql": "WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 200000) SELECT i, CASE WHEN i = 150000 THEN abs(-9223372036854775807 - 1) END FROM n"})
	if data, err := io.ReadAll(resp.Body); err == nil || !bytes.HasPrefix(data, []byte("i,")) || len(data) < 1000 {
		t.Errorf("%d bytes without an error", len(data))
	}
}

func TestExportStops(t *testing.T) {
	a := newApp(t)
	const large = "WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n) SELECT i, 'some text to fill the buffers' FROM n"
	_, resp := a.export(fields{"format": "csv", "sql": large})
	if _, err := io.CopyN(io.Discard, resp.Body, 1<<20); err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	// While nothing is written yet, the browser can give up as well.
	client := *a.client
	client.Timeout = 300 * time.Millisecond
	body, _ := json.Marshal(fields{"format": "csv", "sql": endless})
	if _, err := client.Post(a.url+preset+"/export", "application/json", bytes.NewReader(body)); err == nil {
		t.Error("the endless query ended")
	}
	a.waitForExports()
}

func stacks() string {
	buffer := make([]byte, 1<<20)
	return string(buffer[:runtime.Stack(buffer, true)])
}

// waitForExports expects that no export is left running.
func (a *app) waitForExports() {
	a.t.Helper()
	for range 100 {
		if !strings.Contains(stacks(), "service.writeExport") {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	a.t.Error("an export is still running")
}
