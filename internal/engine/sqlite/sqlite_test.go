package sqlite

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pm6422/luix-db-admin/internal/engine"
	"github.com/pm6422/luix-db-admin/internal/engine/enginetest"
)

const schema = `
CREATE TABLE items (id INTEGER PRIMARY KEY, name TEXT, big TEXT, data BLOB);
INSERT INTO items (id, name) VALUES (1, 'Alpha'), (2, 'beta'), (3, ''), (4, NULL), (5, '100%_\');
INSERT INTO items VALUES (6, NULL, replace(hex(zeroblob(10001)), '00', '表'), unhex(replace(hex(zeroblob(100)), '00', 'AB')));
CREATE TABLE pairs (a INT, b INT, note TEXT, PRIMARY KEY (a, b)) WITHOUT ROWID;
INSERT INTO pairs VALUES (1, 1, 'x'), (1, 2, 'x'), (2, 1, 'x');
CREATE VIEW items_view AS SELECT * FROM items;
CREATE TABLE keyless (v INT, rowid TEXT, _rowid_ TEXT, oid TEXT);
INSERT INTO keyless (v) VALUES (1), (1);

CREATE TABLE mixed (id INTEGER PRIMARY KEY, v);
INSERT INTO mixed (v) VALUES (1), ('1'), (1.0), (1.5e300), (9223372036854775807), (NULL), (''), (x'00FF'), ('a' || char(0) || 'b'), (CAST(x'FF41' AS TEXT)), ('😀');
CREATE TABLE cut (id INTEGER PRIMARY KEY, v TEXT);
INSERT INTO cut (v) VALUES ('a' || char(0) || replace(hex(zeroblob(100)), '00', 'x'));
CREATE TABLE dates (id INTEGER PRIMARY KEY, v DATETIME);
INSERT INTO dates (v) VALUES ('2026-01-02'), ('2026-01-02 03:04:05.6'), (1700000000), ('not a date');
CREATE TABLE child (id INTEGER PRIMARY KEY, item INT REFERENCES items ON DELETE CASCADE, a INT, b INT, twice INT AS (a * 2) STORED,
  FOREIGN KEY (a, b) REFERENCES pairs (a, b));
CREATE UNIQUE INDEX child_part ON child (item) WHERE item > 0;
CREATE INDEX child_expr ON child (abs(a), b);
CREATE VIEW slow AS WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n) SELECT i FROM n;
`

func newFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "a #1%.db")
	db, err := sql.Open("sqlite", "file:"+strings.NewReplacer("%", "%25", "#", "%23", " ", "%20").Replace(path)+"?_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var q dialect
	weird := q.Quote(enginetest.WeirdName)
	if _, err := db.Exec(schema + "CREATE TABLE " + weird + " (" + weird + " TEXT); INSERT INTO " + weird + " VALUES ('ok');"); err != nil {
		t.Fatal(err)
	}
	return path
}

func open(t *testing.T, target engine.Target) *database {
	t.Helper()
	e, err := Open(target)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Close() })
	return e.(*database)
}

func TestSQLite(t *testing.T) {
	for name, readOnly := range map[string]bool{"writable": false, "read-only": true} {
		t.Run(name, func(t *testing.T) {
			e := open(t, engine.Target{FilePath: newFile(t), ReadOnly: readOnly})
			enginetest.Run(t, e, "")
			enginetest.Values(t, e, engine.TableRef{Name: "mixed"}, []string{
				`"1"`, `"1"`, `"1.0"`, `"1.5e+300"`, `"9223372036854775807"`, `null`, `""`, `{"hex":"00ff","kind":"binary","size":2}`,
				`"a\u0000b"`, `{"hex":"ff41","kind":"binary","size":2}`, `"😀"`,
			})
			enginetest.Values(t, e, engine.TableRef{Name: "dates"}, []string{
				`"2026-01-02"`, `"2026-01-02 03:04:05.6"`, `"1700000000"`, `"not a date"`,
			})
			enginetest.Cancel(t, e, engine.TableRef{Name: "slow"})
			if !readOnly {
				enginetest.Writes(t, e, engine.SQLite, "")
			}
		})
	}
}

func TestStructure(t *testing.T) {
	e := open(t, engine.Target{FilePath: newFile(t)})
	table, err := e.Table(t.Context(), engine.TableRef{Name: "child"})
	if err != nil {
		t.Fatal(err)
	}
	enginetest.Equal(t, "foreign keys", table.ForeignKeys, []engine.ForeignKey{
		{Columns: []string{"a", "b"}, RefTable: "pairs", RefColumns: []string{"a", "b"}, OnUpdate: "NO ACTION", OnDelete: "NO ACTION"},
		{Columns: []string{"item"}, RefTable: "items", RefColumns: []string{}, OnUpdate: "NO ACTION", OnDelete: "CASCADE"},
	})
	enginetest.Equal(t, "indexes", table.Indexes, []engine.Index{
		{Name: "PRIMARY KEY", Columns: []string{"id"}, Primary: true, Unique: true},
		{Name: "child_expr", Columns: []string{"(expression)", "b"}},
		{Name: "child_part", Columns: []string{"item"}, Unique: true, Where: "partial"},
	})
	enginetest.Equal(t, "generated column", table.Columns[4].Extra, "GENERATED ALWAYS STORED")
	ddl, err := e.DDL(t.Context(), engine.TableRef{Name: "child"})
	if err != nil || strings.Count(ddl.SQL, "CREATE") != 3 {
		t.Errorf("DDL: %s, %v", ddl.SQL, err)
	}
}

func TestLongTextWithNUL(t *testing.T) {
	e := open(t, engine.Target{FilePath: newFile(t)})
	ref := engine.TableRef{Name: "cut"}
	row := enginetest.Read(t, e, engine.RowQuery{Table: ref}).Rows[0]
	if !row.Cells[1].Truncated {
		t.Errorf("not marked as incomplete: %+v", row.Cells[1])
	}
	full, err := e.ReadCell(t.Context(), engine.CellQuery{Table: ref, Column: "v", Key: row.Key})
	if err != nil || len(full.Data) != 102 {
		t.Errorf("full value: %+v, %v", full, err)
	}
}

func TestNoAccessToOtherFiles(t *testing.T) {
	path := newFile(t)
	for name, readOnly := range map[string]bool{"writable": false, "read-only": true} {
		t.Run(name, func(t *testing.T) {
			e := open(t, engine.Target{FilePath: path, ReadOnly: readOnly})
			other := filepath.Join(t.TempDir(), "other.db")
			for _, statement := range []string{
				"ATTACH '" + other + "' AS x", "VACUUM INTO '" + other + "'", "DELETE FROM items", "CREATE TABLE x (a)",
			} {
				if _, err := e.db.ExecContext(context.Background(), statement); err == nil {
					t.Errorf("%s was executed", statement)
				}
			}
			if _, err := os.Stat(other); !os.IsNotExist(err) {
				t.Errorf("a file was created: %v", err)
			}
		})
	}
}

func TestNeverCreatesFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.db")
	if _, err := open(t, engine.Target{FilePath: path}).Version(t.Context()); err == nil {
		t.Error("a missing file was opened")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("the file was created")
	}
	text := filepath.Join(t.TempDir(), "text.db")
	if err := os.WriteFile(text, []byte(strings.Repeat("no database ", 100)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := open(t, engine.Target{FilePath: text}).Version(t.Context()); err == nil {
		t.Error("a text file was opened")
	}
}

func TestReadOnlySession(t *testing.T) {
	path := newFile(t)
	other := filepath.Join(t.TempDir(), "other.db")
	enginetest.ReadOnly(t, open(t, engine.Target{FilePath: path, ReadOnly: true}), open(t, engine.Target{FilePath: path}), engine.SQLite, "",
		"PRAGMA query_only = 0; DELETE FROM items", "PRAGMA writable_schema = 1; DELETE FROM sqlite_schema", "PRAGMA journal_mode = DELETE; DELETE FROM items",
		"ATTACH '"+other+"' AS x; CREATE TABLE x.y (a)", "VACUUM INTO '"+other+"'", "SELECT load_extension('x'); DELETE FROM items")
	if _, err := os.Stat(other); !os.IsNotExist(err) {
		t.Errorf("a file was created: %v", err)
	}
}

func TestSessionDates(t *testing.T) {
	for script, want := range map[string][]string{
		"SELECT v, v AS v, id FROM dates ORDER BY id DESC -- comment":                      {"not a date", "1700000000", "2026-01-02 03:04:05.6", "2026-01-02"},
		"WITH a AS (SELECT * FROM dates) SELECT v FROM a ORDER BY id":                      {"2026-01-02", "2026-01-02 03:04:05.6", "1700000000", "not a date"},
		"INSERT INTO dates (v) VALUES ('2026-01-03'), ('2026-01-04 05:06:07') RETURNING v": {"2026-01-03 00:00:00Z", "2026-01-04 05:06:07Z"},
	} {
		s := enginetest.Session(t, open(t, engine.Target{FilePath: newFile(t)}), "", 10)
		set := enginetest.Script(t, s, engine.SQLite, script).Sets[0]
		var got []string
		for _, row := range set.Rows {
			got = append(got, row[0].Text)
		}
		enginetest.Equal(t, script, got, want)
	}
	// Only the first rows are read, but all are written.
	short := enginetest.Session(t, open(t, engine.Target{FilePath: newFile(t)}), "", 1)
	set := enginetest.Script(t, short, engine.SQLite, "UPDATE items SET name = 'r' RETURNING id").Sets[0]
	count := enginetest.Script(t, short, engine.SQLite, "SELECT count(*) FROM items WHERE name = 'r'").Sets[0]
	enginetest.Equal(t, "returning", []string{count.Rows[0][0].Text, set.Rows[0][0].Text}, []string{"6", "1"})
	trigger := "CREATE TRIGGER tr AFTER INSERT ON pairs BEGIN UPDATE items SET name = 'a;b'; DELETE FROM keyless; END; SELECT 1"
	enginetest.Script(t, short, engine.SQLite, trigger)
}
