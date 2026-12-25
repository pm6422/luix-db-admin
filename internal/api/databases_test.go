package api

import (
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/pm6422/luix-db-admin/internal/config"
	"github.com/pm6422/luix-db-admin/internal/engine"
)

// app is a running application with a signed-in browser.
type app struct {
	t      *testing.T
	url    string
	client *http.Client
	conn   *sql.DB
	folder string // the only place for SQLite files; contains app.db with table "a/b" (id, v)
}

func newApp(t *testing.T, change ...func(*config.Config)) *app {
	t.Helper()
	a := &app{t: t, conn: openStore(t), folder: filepath.Join(t.TempDir(), "roots")}
	if err := os.Mkdir(a.folder, 0o700); err != nil {
		t.Fatal(err)
	}
	a.makeFile(filepath.Join(a.folder, "app.db"))
	cfg := localConfig()
	cfg.SQLiteRoots, cfg.QueryTimeout, cfg.QueryMaxRows, cfg.HistoryKept = []string{a.folder}, 5e9, 100, 24*time.Hour
	cfg.Connections = []config.Connection{
		{Key: "preset", Name: "Preset", Target: engine.Target{Engine: engine.SQLite, FilePath: filepath.Join(a.folder, "app.db"), Password: "preset-secret"}},
	}
	for _, f := range change {
		f(&cfg)
	}
	srv, client := startApp(t, cfg, a.conn, newJar(t))
	a.url, a.client = srv.URL, client
	expect(t, "sign-in", status(t, client, "POST", srv.URL+"/open-api/auth/login", `{"username":"admin","password":"correct horse"}`), 200)
	return a
}

func (a *app) makeFile(path string) {
	a.t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		a.t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE "a/b" (id INTEGER PRIMARY KEY, v TEXT); INSERT INTO "a/b" VALUES (9007199254740993, '<b>')`); err != nil {
		a.t.Fatal(err)
	}
}

func (a *app) call(method, path string, body any, want int) string {
	a.t.Helper()
	data, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(a.t.Context(), method, a.url+path, strings.NewReader(string(data)))
	if err != nil {
		a.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.client.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer resp.Body.Close()
	answer, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != want {
		a.t.Errorf("%s %s: got status %d, want %d: %s", method, path, resp.StatusCode, want, answer)
	}
	return string(answer)
}

type fields = map[string]any

func with(base fields, changes ...any) fields {
	out := fields{}
	for k, v := range base {
		out[k] = v
	}
	for i := 0; i < len(changes); i += 2 {
		out[changes[i].(string)] = changes[i+1]
	}
	return out
}

func TestEveryRouteNeedsSignIn(t *testing.T) {
	deps, stop, err := NewAuth(t.Context(), localConfig(), openStore(t))
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	router := NewRouter(deps).(chi.Routes)
	srv, client := startApp(t, localConfig(), openStore(t), nil)
	checked := 0
	err = chi.Walk(router, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if route != "/health" && !strings.HasPrefix(route, "/open-api/") {
			checked++
			expect(t, method+" "+route, status(t, client, method, srv.URL+strings.NewReplacer("{c}", "env:preset", "{id}", "x").Replace(route), "{}"), 401)
		}
		return nil
	})
	if err != nil || checked < 26 {
		t.Errorf("checked %d routes, %v", checked, err)
	}
}

func TestConnections(t *testing.T) {
	a := newApp(t)
	server := fields{"name": "Main", "engine": "postgres", "host": "127.0.0.1", "port": 1, "username": "u", "password": "top-secret", "tlsMode": "require"}
	var created struct{ Key string }
	answer := a.call("POST", "/api/connections", server, 201)
	if err := json.Unmarshal([]byte(answer), &created); err != nil || created.Key == "" {
		t.Fatal(answer, err)
	}
	path := "/api/connections/" + created.Key
	list := a.call("GET", "/api/connections", nil, 200)
	if strings.Contains(answer+list, "secret") || !strings.Contains(list, `"hasPassword":true`) {
		t.Errorf("unexpected passwords: %s", list)
	}
	var stored string
	if err := a.conn.QueryRow("SELECT password_encrypted FROM db_connection").Scan(&stored); err != nil || stored == "" || strings.Contains(stored, "secret") {
		t.Errorf("stored %q, %v", stored, err)
	}

	t.Run("the password stays with its server", func(t *testing.T) {
		keep := with(server, "password", nil, "name", "Renamed", "database", "x")
		a.call("PUT", path, keep, 200)
		for _, change := range [][]any{{"host", "evil.example"}, {"port", 2}, {"username", "v"}, {"tlsMode", "disable"}, {"engine", "mysql"}} {
			a.call("PUT", path, with(keep, change...), 422)
			a.call("POST", "/api/connections/test", with(keep, append(change, "key", created.Key)...), 422)
		}
		a.call("PUT", path, with(keep, "host", "localhost", "password", "new-secret"), 200)
	})

	t.Run("invalid", func(t *testing.T) {
		for _, change := range [][]any{
			{"name", " "}, {"name", "preset"}, {"engine", "oracle"}, {"host", ""}, {"port", 0}, {"port", 70000}, {"color", "url(x)"},
			{"tlsMode", "prefer"}, {"tlsMode", "verify-full", "tlsCa", "no certificate"},
		} {
			a.call("POST", "/api/connections", with(with(server, "name", "Other"), change...), 422)
		}
	})

	t.Run("unreachable server", func(t *testing.T) {
		if answer := a.call("POST", "/api/connections/test", server, 422); strings.Contains(answer, "secret") {
			t.Error(answer)
		}
	})

	t.Run("a new key loses the password only", func(t *testing.T) {
		cfg := localConfig()
		cfg.SecretKey = "another-secret-key"
		srv, client := startApp(t, cfg, a.conn, newJar(t))
		b := &app{t: t, url: srv.URL, client: client}
		b.call("POST", "/open-api/auth/login", fields{"username": "admin", "password": "correct horse"}, 200)
		if list := b.call("GET", "/api/connections", nil, 200); !strings.Contains(list, `"passwordLost":true`) {
			t.Error(list)
		}
		b.call("GET", path+"/overview", nil, 422)
	})

	a.call("DELETE", path, nil, 204)
	a.call("DELETE", path, nil, 404)
	a.call("GET", path+"/overview", nil, 404)
	a.call("DELETE", "/api/connections/env:preset", nil, 403)
	a.call("PUT", "/api/connections/env:preset", server, 403)
}

func TestPresets(t *testing.T) {
	a := newApp(t, func(cfg *config.Config) {
		cfg.Connections = append(cfg.Connections,
			config.Connection{Key: "pg", Name: "Server", Target: engine.Target{Engine: engine.Postgres, Host: "127.0.0.1", Port: 1, Username: "u", Password: "pg-secret", Database: "one", TLSMode: engine.TLSDisable}},
			config.Connection{Key: "fixed", Name: "Fixed", Target: engine.Target{Engine: engine.Postgres, Host: "127.0.0.1", Port: 1, TLSMode: engine.TLSDisable, ReadOnly: true}})
	})
	const path = "/api/connections/env:pg"
	form := fields{"name": "Server", "engine": "postgres", "host": "127.0.0.1", "port": 1, "username": "u", "password": nil, "database": "one", "tlsMode": "disable"}
	find := func(key string) (found struct {
		Name, Database, Color       string
		ReadOnly, Preset, Connected bool
	}) {
		t.Helper()
		var list []json.RawMessage
		if err := json.Unmarshal([]byte(a.call("GET", "/api/connections", nil, 200)), &list); err != nil {
			t.Fatal(err)
		}
		for _, item := range list {
			if strings.Contains(string(item), `"key":"`+key+`"`) {
				_ = json.Unmarshal(item, &found)
			}
		}
		return found
	}

	answer := a.call("PUT", path, with(form, "name", "Mine", "database", "two", "color", "red", "readOnly", true), 200)
	if got := find("env:pg"); strings.Contains(answer, "secret") || got.Name != "Mine" || got.Database != "two" || got.Color != "red" || !got.ReadOnly || !got.Preset {
		t.Errorf("not changed: %+v, %s", got, answer)
	}
	for _, change := range [][]any{{"host", "evil.example"}, {"port", 2}, {"username", "v"}, {"tlsMode", "require"}, {"engine", "mysql"}, {"password", "x"}} {
		a.call("PUT", path, with(form, change...), 403)
		a.call("POST", "/api/connections/test", with(form, append(change, "key", "env:pg")...), 403)
	}
	a.call("PUT", path, with(form, "name", "preset"), 422)
	a.call("PUT", "/api/connections/env:none", form, 404)
	// An empty database is the configured one again.
	a.call("PUT", path, with(form, "database", ""), 200)
	if got := find("env:pg"); got.Name != "Server" || got.Database != "one" || got.ReadOnly {
		t.Errorf("not as configured: %+v", got)
	}

	fixed := with(form, "name", "Fixed", "username", "", "database", "x")
	a.call("PUT", "/api/connections/env:fixed", fixed, 422)
	a.call("PUT", "/api/connections/env:fixed", with(fixed, "readOnly", true), 200)
	if got := find("env:fixed"); !got.ReadOnly || got.Database != "x" {
		t.Errorf("read-only was lost: %+v", got)
	}

	if answer := a.call("POST", "/api/connections/test", fields{"key": "env:preset", "name": "Preset", "engine": "sqlite", "filePath": filepath.Join(a.folder, "app.db")}, 200); !strings.Contains(answer, `"version":"SQLite`) {
		t.Error(answer)
	}

	t.Run("disconnect", func(t *testing.T) {
		if find("env:preset").Connected {
			t.Error("connected before it was used")
		}
		a.call("GET", preset+"/overview", nil, 200)
		if !find("env:preset").Connected {
			t.Error("not connected")
		}
		a.call("POST", preset+"/disconnect", nil, 204)
		if find("env:preset").Connected {
			t.Error("still connected")
		}
		a.call("GET", preset+"/overview", nil, 200)
		a.call("POST", "/api/connections/env:none/disconnect", nil, 404)
	})
}

func TestSQLiteFiles(t *testing.T) {
	a := newApp(t)
	outside := filepath.Join(t.TempDir(), "outside.db")
	a.makeFile(outside)
	link := filepath.Join(a.folder, "link.db")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(a.folder, "notes.txt"), []byte("text"), 0o600); err != nil {
		t.Fatal(err)
	}
	form := func(path string) fields { return fields{"name": "File", "engine": "sqlite", "filePath": path} }
	for _, path := range []string{
		"", "app.db", outside, link, a.folder, a.folder + "/../roots", a.folder + "/missing.db", a.folder + "x/app.db", a.folder + "/../" + filepath.Base(outside), "/etc/passwd",
	} {
		a.call("POST", "/api/connections", form(path), 422)
		a.call("POST", "/api/connections/test", form(path), 422)
	}
	a.call("POST", "/api/connections/test", form(a.folder+"/notes.txt"), 422)
	if version := a.call("POST", "/api/connections/test", form(a.folder+"/app.db"), 200); !strings.Contains(version, "SQLite 3") {
		t.Error(version)
	}
	if got, want := strings.TrimSpace(a.call("GET", "/api/sqlite-files", nil, 200)), `["`+a.folder+`/app.db"]`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestOwnDatabaseIsNotOffered(t *testing.T) {
	conn := openStore(t)
	var own string
	if err := conn.QueryRow("SELECT file FROM pragma_database_list WHERE name = 'main'").Scan(&own); err != nil {
		t.Fatal(err)
	}
	cfg := localConfig()
	cfg.DBPath, cfg.SQLiteRoots = own, []string{filepath.Dir(own)}
	srv, client := startApp(t, cfg, conn, newJar(t))
	a := &app{t: t, url: srv.URL, client: client}
	a.call("POST", "/open-api/auth/login", fields{"username": "admin", "password": "correct horse"}, 200)
	a.call("POST", "/api/connections", fields{"name": "Own", "engine": "sqlite", "filePath": own}, 422)
	if files := a.call("GET", "/api/sqlite-files", nil, 200); strings.TrimSpace(files) != "[]" {
		t.Error(files)
	}
}

func TestBrowse(t *testing.T) {
	a := newApp(t)
	base := "/api/connections/env%3Apreset"
	if o := a.call("GET", base+"/overview", nil, 200); !strings.Contains(o, `"databases":false`) {
		t.Error(o)
	}
	if o := a.call("GET", base+"/objects", nil, 200); !strings.Contains(o, `"name":"a/b"`) {
		t.Error(o)
	}
	if o := a.call("GET", base+"/table?name=a%2Fb", nil, 200); !strings.Contains(o, "CREATE TABLE") || !strings.Contains(o, `"primaryKey":true`) {
		t.Error(o)
	}
	a.call("GET", base+"/table?name=missing", nil, 404)
	rows := a.call("POST", base+"/rows/query", fields{"name": "a/b", "limit": 10}, 200)
	if !strings.Contains(rows, `["9007199254740993","\u003cb\u003e"]`) { // too large for a JavaScript number
		t.Error(rows)
	}
	a.call("POST", base+"/rows/query", fields{"name": "a/b", "limit": 501}, 422)
	if count := a.call("POST", base+"/rows/count", fields{"name": "a/b"}, 200); !strings.Contains(count, `"count":1`) {
		t.Error(count)
	}
	if cell := a.call("POST", base+"/rows/cell", fields{"name": "a/b", "column": "v", "key": []string{"9007199254740993"}}, 200); cell != "<b>" {
		t.Error(cell)
	}
}
