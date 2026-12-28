package api

import (
	"bufio"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pm6422/luix-db-admin/internal/config"
)

const preset = "/api/connections/env:preset"

// script runs a script and returns its events.
func (a *app) script(sql string) []fields {
	a.t.Helper()
	var out []fields
	for line := range strings.Lines(a.call("POST", preset+"/execute", fields{"sql": sql, "confirmed": true}, 200)) {
		var event fields
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			a.t.Fatalf("%s: %v", line, err)
		}
		out = append(out, event)
	}
	return out
}

func (a *app) count(where string) string {
	a.t.Helper()
	data, _ := json.Marshal(a.script(`SELECT count(*) FROM "a/b" WHERE ` + where)[1]["sets"].([]any)[0].(fields)["rows"])
	return string(data)
}

func TestExecute(t *testing.T) {
	a := newApp(t)
	events := a.script("-- a\nINSERT INTO \"a/b\" VALUES (1, 'x');\nSELECT * FROM \"a/b\" ORDER BY id;\nSELECT 1;\n\nSELECT *\nFROM absent; SELECT 2")
	if len(events) != 6 || events[0]["statements"] != 5.0 || events[1]["affected"] != 1.0 || events[1]["line"] != 2.0 {
		t.Fatalf("%v", events)
	}
	if e := events[4]; e["index"] != 3.0 || e["line"] != 6.0 || !strings.Contains(e["error"].(fields)["message"].(string), "absent") {
		t.Errorf("%v", e)
	}
	if e := events[5]; e["status"] != "failed" || e["notRun"] != 1.0 || e["rolledBack"] != false {
		t.Errorf("%v", e)
	}
	if end := a.script("BEGIN; DELETE FROM \"a/b\"")[3]; end["rolledBack"] != true || end["status"] != "ok" || a.count("id > 0") != `[["2"]]` {
		t.Errorf("open transaction: %v", end)
	}

	t.Run("confirmation", func(t *testing.T) {
		answer := a.call("POST", preset+"/execute", fields{"sql": "SELECT 1;\nDELETE FROM \"a/b\"; DROP TABLE x"}, 409)
		for _, want := range []string{`"CONFIRM"`, `"line":2`, "DELETE without WHERE", `"DROP"`} {
			if !strings.Contains(answer, want) {
				t.Errorf("%s is missing in %s", want, answer)
			}
		}
		if a.count("id > 0") != `[["2"]]` {
			t.Error("it ran without a confirmation")
		}
	})

	t.Run("invalid", func(t *testing.T) {
		a.call("POST", preset+"/execute", fields{"sql": " -- nothing"}, 400)
		a.call("POST", preset+"/execute", fields{"sql": strings.Repeat("x", 4<<20)}, 400)
		a.call("POST", "/api/connections/none/execute", fields{"sql": "SELECT 1"}, 404)
		a.call("POST", preset+"/databases", fields{"name": "x"}, 400)
		a.call("DELETE", preset+"/databases?name=x", nil, 400)
	})

	t.Run("history", func(t *testing.T) {
		list := a.call("GET", preset+"/history", nil, 200)
		if !strings.Contains(list, `"status":"failed"`) || !strings.Contains(list, "no such table: absent") || !strings.Contains(list, "BEGIN; DELETE") {
			t.Error(list)
		}
		if other := a.call("GET", "/api/connections/other/history", nil, 200); strings.TrimSpace(other) != "[]" {
			t.Error(other)
		}
		a.call("DELETE", preset+"/history", nil, 204)
		if list := a.call("GET", preset+"/history", nil, 200); strings.TrimSpace(list) != "[]" {
			t.Error(list)
		}
	})

	t.Run("completion", func(t *testing.T) {
		if got := strings.TrimSpace(a.call("GET", preset+"/completion", nil, 200)); got != `{"a/b":["id","v"]}` {
			t.Error(got)
		}
	})
}

const endless = "WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n) SELECT max(i) FROM n"

func TestCancel(t *testing.T) {
	a := newApp(t)
	run := func(timeLimit time.Duration) (*http.Response, *bufio.Reader) {
		t.Helper()
		body, _ := json.Marshal(fields{"sql": "BEGIN; INSERT INTO \"a/b\" VALUES (5, 'x'); " + endless})
		client := *a.client
		client.Timeout = timeLimit
		resp, err := client.Post(a.url+preset+"/execute", "application/json", strings.NewReader(string(body)))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = resp.Body.Close() })
		return resp, bufio.NewReader(resp.Body)
	}

	start := time.Now()
	_, events := run(0)
	line, _ := events.ReadString('\n') // arrives while the script is running
	var started struct{ ID string }
	if err := json.Unmarshal([]byte(line), &started); err != nil || started.ID == "" {
		t.Fatal(line, err)
	}
	for range 2 {
		_, _ = events.ReadString('\n')
	}
	a.call("POST", "/api/executions/unknown/cancel", nil, 404)
	a.call("POST", "/api/executions/"+started.ID+"/cancel", nil, 204)
	_, _ = events.ReadString('\n')
	if end, _ := events.ReadString('\n'); !strings.Contains(end, `"cancelled"`) || !strings.Contains(end, `"rolledBack":true`) {
		t.Error(end)
	}
	a.call("POST", "/api/executions/"+started.ID+"/cancel", nil, 404)

	_, events = run(0)
	for range 3 {
		_, _ = events.ReadString('\n')
	}
	a.call("POST", preset+"/disconnect", nil, 204)
	_, _ = events.ReadString('\n')
	if end, _ := events.ReadString('\n'); !strings.Contains(end, `"cancelled"`) {
		t.Error("the script goes on without its connection", end)
	}

	run(300 * time.Millisecond) // this browser leaves
	for deadline := time.Now().Add(3 * time.Second); strings.Count(a.call("GET", preset+"/history", nil, 200), `"cancelled"`) < 3; {
		if time.Now().After(deadline) {
			t.Fatal("the script goes on without its browser")
		}
		time.Sleep(50 * time.Millisecond)
	}
	if time.Since(start) > 4*time.Second || a.count("id = 5") != `[["0"]]` {
		t.Error("not cancelled")
	}
}

func TestStatementTimeout(t *testing.T) {
	a := newApp(t, func(c *config.Config) { c.QueryTimeout = 300 * time.Millisecond })
	if events := a.script(endless); !strings.Contains(events[1]["error"].(fields)["message"].(string), "QUERY_TIMEOUT_SEC") || events[2]["status"] != "failed" {
		t.Error(events)
	}
}

func TestChangeRows(t *testing.T) {
	a := newApp(t)
	change := func(changes ...fields) fields { return fields{"name": "a/b", "changes": changes} }
	key := []string{"9007199254740993"}
	update := fields{"kind": "update", "key": key, "old": fields{"v": "<b>"}, "values": fields{"v": "it's secret"}}
	insert := fields{"kind": "insert", "values": fields{"id": "3", "v": nil}}

	preview := a.call("POST", preset+"/rows/preview", change(update, insert), 200)
	if !strings.Contains(preview, "'it''s secret'") || a.count("id > 0") != `[["1"]]` {
		t.Error(preview)
	}
	a.call("POST", preset+"/rows/apply", change(update, insert), 204)
	if a.count("v = 'it''s secret'") != `[["1"]]` || a.count("v IS NULL") != `[["1"]]` {
		t.Error("not applied")
	}
	if answer := a.call("POST", preset+"/rows/apply", change(fields{"kind": "delete", "key": []string{"3"}}, update), 409); !strings.Contains(answer, "CONFLICT") {
		t.Error(answer)
	}
	if answer := a.call("POST", preset+"/rows/apply", change(insert), 422); !strings.Contains(answer, "UNIQUE") {
		t.Error(answer)
	}
	if a.count("id > 0") != `[["2"]]` {
		t.Error("a failed change left something behind")
	}
	a.call("POST", preset+"/rows/apply", change(), 400)
	a.call("POST", preset+"/rows/apply", fields{"name": "none", "changes": []fields{insert}}, 404)
	a.call("POST", preset+"/rows/apply", change(fields{"kind": "insert", "values": fields{"v": 5}}), 400)

	var entries []struct{ Source, SQL, Status string }
	_ = json.Unmarshal([]byte(a.call("GET", preset+"/history", nil, 200)), &entries)
	edits := ""
	for _, e := range entries {
		if e.Source == "row_edit" {
			edits += e.Status + " " + e.SQL + "\n"
		}
	}
	if strings.Count(edits, "failed") != 2 || !strings.Contains(edits, "ok UPDATE") || strings.Contains(edits, "secret") {
		t.Errorf("history: %s", edits)
	}
}

func TestReadOnlyConnection(t *testing.T) {
	a := newApp(t, func(c *config.Config) { c.Connections[0].ReadOnly = true })
	insert := fields{"name": "a/b", "changes": []fields{{"kind": "insert"}}}
	a.call("POST", preset+"/rows/preview", insert, 403)
	a.call("POST", preset+"/rows/apply", insert, 403)
	for _, sql := range []string{`DELETE FROM "a/b"`, `COMMIT; PRAGMA query_only = 0; DROP TABLE "a/b"`} {
		if events := a.script(sql); events[1]["error"] == nil {
			t.Error(events)
		}
	}
	if a.count("id > 0") != `[["1"]]` {
		t.Error("changed")
	}
}

func TestNoHistory(t *testing.T) {
	a := newApp(t, func(c *config.Config) { c.HistoryKept = 0 })
	a.script("SELECT 'private'")
	if list := a.call("GET", preset+"/history", nil, 200); strings.TrimSpace(list) != "[]" {
		t.Error(list)
	}
	b := newApp(t)
	b.script("SELECT 'old'")
	if _, err := b.conn.Exec("UPDATE query_history SET created_at = '2020-01-01T00:00:00.000Z'"); err != nil {
		t.Fatal(err)
	}
	b.script("SELECT 'new'")
	if list := b.call("GET", preset+"/history", nil, 200); strings.Contains(list, "old") || !strings.Contains(list, "new") {
		t.Error(list)
	}
}

func TestSavedQueries(t *testing.T) {
	a := newApp(t)
	query := fields{"name": " Totals ", "engine": "sqlite", "sql": "SELECT 1"}
	var saved struct{ ID, Name string }
	if err := json.Unmarshal([]byte(a.call("POST", "/api/saved-queries", query, 200)), &saved); err != nil || saved.ID == "" || saved.Name != "Totals" {
		t.Fatal(saved, err)
	}
	path := "/api/saved-queries/" + saved.ID
	a.call("PUT", path, with(query, "sql", "SELECT 2"), 200)
	if list := a.call("GET", "/api/saved-queries", nil, 200); !strings.Contains(list, "SELECT 2") || strings.Contains(list, "SELECT 1") {
		t.Error(list)
	}
	for _, change := range [][]any{{"name", ""}, {"sql", " "}, {"engine", "oracle"}, {"sql", strings.Repeat("x", 100_001)}} {
		a.call("POST", "/api/saved-queries", with(query, change...), 400)
	}
	// Nobody else can use it, nor cancel what somebody runs.
	if _, err := a.conn.Exec(`INSERT INTO app_user (id, oidc_sub, created_at, updated_at) VALUES ('other', 'other', '', ''); UPDATE saved_query SET user_id = 'other'`); err != nil {
		t.Fatal(err)
	}
	a.call("PUT", path, query, 404)
	a.call("DELETE", path, nil, 404)
	if list := a.call("GET", "/api/saved-queries", nil, 200); strings.TrimSpace(list) != "[]" {
		t.Error(list)
	}
	if _, err := a.conn.Exec(`UPDATE saved_query SET user_id = (SELECT id FROM app_user WHERE id <> 'other')`); err != nil {
		t.Fatal(err)
	}
	a.call("DELETE", path, nil, 204)
}

func TestTabs(t *testing.T) {
	a := newApp(t)
	open := func(path string) string { return strings.TrimSpace(a.call("GET", path+"/tabs", nil, 200)) }
	if got := open(preset); got != "[]" {
		t.Error(got)
	}
	tabs := `[{"database":"","schema":"","name":"a/b"},{"database":"","schema":"","name":"Query 1","query":"q1","sql":"SELECT 1","unsaved":true}]`
	a.call("PUT", preset+"/tabs", json.RawMessage(tabs), 204)
	if got := open(preset); got != tabs {
		t.Error(got)
	}
	a.call("PUT", preset+"/tabs", fields{"no": "list"}, 400)
	a.call("PUT", preset+"/tabs", []fields{{"name": "Query 1", "query": "q1", "sql": strings.Repeat("x", 4<<20)}}, 400)
	a.call("PUT", "/api/connections/none/tabs", []fields{}, 404)
	if got := open(preset); got != tabs {
		t.Error("a refused request changed the tabs", got)
	}

	// Everybody has their own.
	if _, err := a.conn.Exec(`INSERT INTO app_user (id, oidc_sub, created_at, updated_at) VALUES ('other', 'other', '', ''); UPDATE workspace SET user_id = 'other'`); err != nil {
		t.Fatal(err)
	}
	if got := open(preset); got != "[]" {
		t.Error(got)
	}
	a.call("PUT", preset+"/tabs", []fields{}, 204)

	// They go together with the connection.
	var created struct{ Key string }
	form := fields{"name": "Mine", "engine": "sqlite", "filePath": a.folder + "/app.db"}
	_ = json.Unmarshal([]byte(a.call("POST", "/api/connections", form, 201)), &created)
	path := "/api/connections/" + created.Key
	a.call("PUT", path+"/tabs", json.RawMessage(tabs), 204)
	a.call("DELETE", path, nil, 204)
	var left int
	if err := a.conn.QueryRow("SELECT count(*) FROM workspace").Scan(&left); err != nil || left != 2 {
		t.Error("tabs left:", left, err)
	}
}

func TestCreateFile(t *testing.T) {
	a := newApp(t)
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(a.folder, "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "target.db"), filepath.Join(a.folder, "dangling.db")); err != nil {
		t.Fatal(err)
	}
	form := func(path string) fields {
		return fields{"name": filepath.Base(path), "engine": "sqlite", "filePath": path, "createFile": true}
	}
	for _, path := range []string{
		"new.db", outside + "/new.db", a.folder + "/link/new.db", a.folder + "/dangling.db", a.folder + "/missing/new.db", a.folder + "/../new.db", a.folder, a.folder + "/link",
	} {
		a.call("POST", "/api/connections", form(path), 400)
	}
	path := a.folder + "/new.db"
	a.call("POST", "/api/connections", with(form(path), "createFile", false), 400)
	a.call("POST", "/api/connections", with(form(path), "color", "pink"), 400)
	a.call("POST", "/api/connections/test", form(path), 400)
	entries, _ := os.ReadDir(outside)
	if _, err := os.Stat(path); err == nil || len(entries) > 0 {
		t.Fatal("a file was created", entries)
	}
	var created struct{ Key string }
	_ = json.Unmarshal([]byte(a.call("POST", "/api/connections", form(path), 201)), &created)
	a.call("POST", "/api/connections/"+created.Key+"/execute", fields{"sql": "CREATE TABLE t (a); INSERT INTO t VALUES (1)"}, 200)
	a.call("DELETE", "/api/connections/"+created.Key, nil, 204)
	a.call("POST", "/api/connections", form(path), 201) // the existing file is kept
	if info, err := os.Stat(path); err != nil || info.Size() == 0 {
		t.Error("the file was emptied", err)
	}
}
