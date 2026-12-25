package sqlite

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pm6422/luix-db-admin/internal/engine"
	"github.com/pm6422/luix-db-admin/internal/engine/enginetest"
)

const difficult = `
CREATE TABLE counted (id INTEGER PRIMARY KEY AUTOINCREMENT, v REAL);
INSERT INTO counted (v) VALUES (0.1), (9e999), (-9e999), (1e15), (5);
DELETE FROM counted WHERE id = 5;
CREATE TABLE z (id INTEGER PRIMARY KEY, a INT REFERENCES later);
CREATE TABLE later (id INTEGER PRIMARY KEY, v TEXT CHECK (v <> ';'));
INSERT INTO z VALUES (1, 1);
INSERT INTO later VALUES (1, 'a''b;' || char(13, 10) || '-- c');
CREATE TRIGGER log AFTER INSERT ON z BEGIN INSERT INTO later (v) VALUES ('ran'); SELECT 1; END;
CREATE VIEW a_view AS SELECT * FROM b_view;
CREATE VIEW b_view AS SELECT id FROM z;
CREATE TRIGGER into_view INSTEAD OF INSERT ON b_view BEGIN INSERT INTO z (id) VALUES (NEW.id); END;
CREATE VIRTUAL TABLE words USING fts5(word);
INSERT INTO words VALUES ('x');
`

func TestExport(t *testing.T) {
	path := newFile(t)
	run := func(path, script string) {
		t.Helper()
		db, err := sql.Open("sqlite", "file:"+strings.NewReplacer("%", "%25", "#", "%23", " ", "%20").Replace(path))
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if _, err := db.Exec(script); err != nil {
			t.Fatal(err)
		}
	}
	run(path, difficult)
	e := open(t, engine.Target{FilePath: path, ReadOnly: true})
	script := enginetest.Restore(t, e, engine.SQLite, "", func(script string) engine.Engine {
		copied := filepath.Join(t.TempDir(), "copy.db")
		run(copied, script)
		return open(t, engine.Target{FilePath: copied})
	})
	for _, want := range []string{"9e999", "VALUES ('counted', 5)", "The virtual table words is left out", "CAST(x'610062' AS TEXT)", "INSTEAD OF"} {
		if !strings.Contains(script, want) {
			t.Errorf("%s is missing", want)
		}
	}
	if strings.Contains(script, "words_") || strings.Contains(script, "\x00") {
		t.Error("shadow tables or a NUL character")
	}
	enginetest.Exports(t, e, engine.SQLite, "")
	enginetest.Streams(t, e, "", "PRAGMA user_version = 5; SELECT 1", "ATTACH 'x' AS y", "INSERT INTO keyless (v) VALUES (1) RETURNING v")
	session := enginetest.Session(t, e, "", 1)
	var dates []string
	err := session.Stream(t.Context(), "SELECT v FROM dates ORDER BY id -- all", func([]engine.ResultColumn) error { return nil },
		func(v []engine.Value) error { dates = append(dates, v[0].Data); return nil })
	enginetest.Equal(t, "dates", dates, []string{"2026-01-02", "2026-01-02 03:04:05.6", "1700000000", "not a date"})
	if err != nil {
		t.Error(err)
	}
}
