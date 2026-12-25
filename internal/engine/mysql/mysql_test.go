package mysql

import (
	"cmp"
	"database/sql"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	container "github.com/testcontainers/testcontainers-go/modules/mysql"

	"github.com/pm6422/luix-db-admin/internal/engine"
	"github.com/pm6422/luix-db-admin/internal/engine/enginetest"
)

const schema = `
CREATE TABLE items (id int PRIMARY KEY, name text, big mediumtext, data blob);
INSERT INTO items (id, name) VALUES (1, 'Alpha'), (2, 'beta'), (3, ''), (4, NULL), (5, '100%_\\');
INSERT INTO items VALUES (6, NULL, repeat('表', 10001), unhex(repeat('AB', 100)));
CREATE TABLE pairs (a int, b int, note text, PRIMARY KEY (a, b));
INSERT INTO pairs VALUES (1, 1, 'x'), (1, 2, 'x'), (2, 1, 'x');
CREATE VIEW items_view AS SELECT * FROM items;
CREATE TABLE keyless (v int);
INSERT INTO keyless VALUES (1), (1);

CREATE TABLE child (id bigint unsigned AUTO_INCREMENT PRIMARY KEY, item int, a int COMMENT 'first', b int DEFAULT 5,
  twice int AS (a * 2) STORED, code varchar(30) NOT NULL, price decimal(10,2), CONSTRAINT positive CHECK (price > 0),
  UNIQUE KEY code_prefix (code(3)), KEY expr ((abs(a)), b),
  CONSTRAINT item_fk FOREIGN KEY (item) REFERENCES items (id) ON DELETE CASCADE,
  CONSTRAINT pair_fk FOREIGN KEY (a, b) REFERENCES pairs (a, b)) COMMENT 'It''s a child';
CREATE TABLE uuids (v binary(16) PRIMARY KEY, big text);
INSERT INTO uuids VALUES (unhex('00112233445566778899aabbccddeeff'), repeat('x', 10001));
CREATE VIEW slow AS SELECT SLEEP(20) AS s;
`

// Values that a conversion would change. The name is the type.
var values = []struct {
	kind string
	sql  string
	want []string
}{
	{"bigint", `(9223372036854775807), (-9223372036854775808), (NULL)`, []string{`"9223372036854775807"`, `"-9223372036854775808"`, `null`}},
	{"bigint unsigned", `(18446744073709551615), (18446744073709551614)`, []string{`"18446744073709551615"`, `"18446744073709551614"`}},
	{"int(5) unsigned zerofill", `(42)`, []string{`"00042"`}},
	{"decimal(65,30)", `(12345678901234567890123456789012345.123456789012345678901234567891)`, []string{`"12345678901234567890123456789012345.123456789012345678901234567891"`}},
	{"decimal(10,2)", `(1.10)`, []string{`"1.10"`}},
	{"double", `(0.1), (1e300)`, []string{`"0.1"`, `"1e300"`}},
	{"tinyint(1)", `(1), (0)`, []string{`"1"`, `"0"`}},
	{"char(4)", `('ab')`, []string{`"ab"`}},
	{"varchar(30) character set latin1", `('é')`, []string{`"é"`}},
	{"date", `('2026-01-02'), ('0000-00-00')`, []string{`"2026-01-02"`, `"0000-00-00"`}},
	{"datetime(6)", `('2026-01-02 03:04:05.123456')`, []string{`"2026-01-02 03:04:05.123456"`}},
	{"time", `('-838:59:59')`, []string{`"-838:59:59"`}},
	{"year", `(2026)`, []string{`"2026"`}},
	{"json", `('{"a": 12345678901234567890}'), ('null'), (NULL)`, []string{`"{\"a\": 12345678901234567890}"`, `"null"`, `null`}},
	{"enum('a b','c')", `('a b')`, []string{`"a b"`}},
	{"set('a','b')", `('a,b')`, []string{`"a,b"`}},
	{"bit(64)", `(b'101'), (18446744073709551615)`, []string{`"5"`, `"18446744073709551615"`}},
	{"varbinary(9)", `(x'00FF')`, []string{`{"hex":"00ff","kind":"binary","size":2}`}},
	{"text", `('😀'), ('a\r\n\tb'), ('a\0b')`, []string{`"😀"`, `"a\r\n\tb"`, `"a\u0000b"`}},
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

func TestMySQL(t *testing.T) {
	image := cmp.Or(os.Getenv("TEST_MYSQL_IMAGE"), "mysql:8.4")
	c, err := container.Run(t.Context(), image, container.WithDatabase("app db"), container.WithUsername("root"), container.WithPassword("p@ss"))
	testcontainers.CleanupContainer(t, c)
	if err != nil {
		t.Fatal(err)
	}
	url, err := c.ConnectionString(t.Context(), "multiStatements=true", "sql_mode=''", "charset=utf8mb4")
	if err != nil {
		t.Fatal(err)
	}
	admin, err := sql.Open("mysql", strings.Replace(url, "app db", "app%20db", 1))
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	exec := func(statement string) {
		t.Helper()
		if _, err := admin.ExecContext(t.Context(), statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	exec(schema)
	var q dialect
	exec("CREATE TABLE " + q.Quote(enginetest.WeirdName) + " (" + q.Quote(enginetest.WeirdName) + " text); INSERT INTO " + q.Quote(enginetest.WeirdName) + " VALUES ('ok')")

	host, _ := c.Host(t.Context())
	port, err := c.MappedPort(t.Context(), "3306/tcp")
	if err != nil {
		t.Fatal(err)
	}
	target := engine.Target{Host: host, Port: int(port.Num()), Username: "root", Password: "p@ss"}
	e := open(t, target)
	ref := func(name string) engine.TableRef { return engine.TableRef{Schema: "app db", Name: name} }

	enginetest.Run(t, e, "app db")

	t.Run("cancelled queries stop on the server", func(t *testing.T) {
		done := make(chan struct{})
		for range 4 { // as many as there are connections
			go func() { enginetest.Cancel(t, e, ref("slow")); done <- struct{}{} }()
		}
		for range 4 {
			<-done
		}
		time.Sleep(200 * time.Millisecond)
		var running int
		if err := admin.QueryRow(`SELECT COUNT(*) FROM information_schema.PROCESSLIST WHERE COMMAND = 'Query' AND ID <> CONNECTION_ID()`).Scan(&running); err != nil || running != 0 {
			t.Errorf("%d still running, %v", running, err)
		}
		enginetest.Read(t, e, engine.RowQuery{Table: ref("items")}) // the pool still works
	})

	t.Run("values", func(t *testing.T) {
		for _, v := range values {
			table := q.Quote("v " + strings.ReplaceAll(v.kind, "'", ""))
			exec("CREATE TABLE " + table + " (id int AUTO_INCREMENT PRIMARY KEY, v " + v.kind + ")")
			exec("INSERT INTO " + table + " (v) VALUES " + v.sql)
			enginetest.Values(t, e, ref("v "+strings.ReplaceAll(v.kind, "'", "")), v.want)
		}
		_, err := e.CountRows(t.Context(), ref("items"), []engine.Filter{{Column: "id", Op: engine.OpEqual, Value: "abc"}})
		if err == nil {
			t.Error("text was accepted as a number")
		}
	})

	enginetest.Writes(t, e, engine.MySQL, "app db")

	t.Run("read-only session", func(t *testing.T) {
		exec("CREATE PROCEDURE commits() BEGIN COMMIT; DELETE FROM items; END")
		locked := target
		locked.ReadOnly = true
		enginetest.ReadOnly(t, open(t, locked), e, engine.MySQL, "app db",
			"TRUNCATE items", "SET SESSION TRANSACTION READ WRITE; DROP TABLE items", "SET SESSION transaction_read_only = 0; DELETE FROM items",
			"CALL commits()", "SET autocommit = 1; DELETE FROM items", "ALTER TABLE items ADD COLUMN x int", "/*!50000 DROP TABLE items */", "RENAME TABLE items TO x")
	})

	t.Run("scripts", func(t *testing.T) {
		s := enginetest.Session(t, e, "app db", 2)
		result := enginetest.Script(t, s, engine.MySQL, `DELIMITER //
CREATE PROCEDURE two() BEGIN SELECT 1; SELECT id FROM items; END//
DELIMITER ;
CALL two();`)
		if len(result.Sets) != 2 || !result.Sets[1].Truncated || len(result.Sets[1].Rows) != 2 {
			t.Errorf("results of a procedure: %+v", result)
		}
		set := enginetest.Script(t, s, engine.MySQL, "SELECT 5e0, 1e300, 1e-7, 0.1e0, 1.10, 18446744073709551615, x'00ff', b'101', DATE '2026-01-02', NULL, '', CAST(0.1 AS FLOAT)").Sets[0]
		var got []string
		for _, c := range set.Rows[0] {
			got = append(got, c.Text)
		}
		enginetest.Equal(t, "values", got, []string{"5", "1e300", "1e-7", "0.1", "1.10", "18446744073709551615", "00ff", "05", "2026-01-02", "", "", "0.1"})
		var failure *engine.StatementError
		if _, err := s.Run(t.Context(), engine.Statement{SQL: "SELECT 1\nFROM WHERE"}); !errors.As(err, &failure) || failure.Line != 2 || !strings.HasPrefix(failure.Code, "1064") {
			t.Errorf("%#v", err)
		}
		var invalid error
		if invalid = enginetest.Apply(t, e, ref("child"), engine.Change{Kind: engine.ChangeInsert, Values: map[string]engine.Value{"code": {Data: strings.Repeat("x", 31)}}}); invalid == nil {
			t.Error("a value that is too long was shortened")
		}
	})

	t.Run("create a database", func(t *testing.T) {
		statement, err := e.CreateDatabase("new `db`")
		if err != nil {
			t.Fatal(err)
		}
		enginetest.Script(t, enginetest.Session(t, e, "", 1), engine.MySQL, statement)
		databases, err := e.Databases(t.Context())
		if err != nil || !slices.Contains(databases, "new `db`") {
			t.Error(databases, err)
		}
		drop, _ := e.DropDatabase("new `db`", false)
		enginetest.Script(t, enginetest.Session(t, e, "", 1), engine.MySQL, drop)
		if databases, _ := e.Databases(t.Context()); slices.Contains(databases, "new `db`") {
			t.Error("still there")
		}
		if _, err := e.DropDatabase("MySQL", false); err == nil {
			t.Error("the server needs this database")
		}
	})

	t.Run("binary key", func(t *testing.T) {
		row := enginetest.Read(t, e, engine.RowQuery{Table: ref("uuids")}).Rows[0]
		full, err := e.ReadCell(t.Context(), engine.CellQuery{Table: ref("uuids"), Column: "big", Key: row.Key})
		if err != nil || len(full.Data) != 10001 {
			t.Errorf("key %v: %v", row.Key, err)
		}
	})

	t.Run("structure", func(t *testing.T) {
		table, err := e.Table(t.Context(), ref("child"))
		if err != nil {
			t.Fatal(err)
		}
		enginetest.Equal(t, "foreign keys", table.ForeignKeys, []engine.ForeignKey{
			{Name: "item_fk", Columns: []string{"item"}, RefSchema: "app db", RefTable: "items", RefColumns: []string{"id"}, OnUpdate: "NO ACTION", OnDelete: "CASCADE"},
			{Name: "pair_fk", Columns: []string{"a", "b"}, RefSchema: "app db", RefTable: "pairs", RefColumns: []string{"a", "b"}, OnUpdate: "NO ACTION", OnDelete: "NO ACTION"},
		})
		enginetest.Equal(t, "indexes", table.Indexes[:2], []engine.Index{
			{Name: "PRIMARY", Columns: []string{"id"}, Primary: true, Unique: true},
			{Name: "code_prefix", Columns: []string{"code(3)"}, Unique: true},
		})
		enginetest.Equal(t, "checks", len(table.Checks), 1)
		enginetest.Equal(t, "comment", table.Columns[2].Comment, "first")
	})

	t.Run("system tables", func(t *testing.T) {
		for _, r := range []engine.TableRef{{Schema: "information_schema", Name: "TABLES"}, {Schema: "mysql", Name: "user"}, {Schema: "performance_schema", Name: "threads"}} {
			if set := enginetest.Read(t, e, engine.RowQuery{Table: r, Limit: 5}); len(set.Rows) == 0 {
				t.Errorf("%v is empty", r)
			}
		}
	})

	t.Run("browsing never writes", func(t *testing.T) {
		for _, statement := range []string{"INSERT INTO `app db`.keyless VALUES (2)", "DROP TABLE `app db`.keyless"} {
			if _, err := e.db.ExecContext(t.Context(), statement); err == nil {
				t.Errorf("%s was executed", statement)
			}
		}
	})

	t.Run("export", func(t *testing.T) { testExport(t, c, target, e) })

	t.Run("wrong password", func(t *testing.T) {
		wrong := target
		wrong.Password = "secret-guess"
		if _, err := open(t, wrong).Version(t.Context()); err == nil || strings.Contains(err.Error(), "secret-guess") {
			t.Errorf("got %v", err)
		}
		encrypted := target
		encrypted.TLSMode = engine.TLSRequire // MySQL creates its own certificate
		if _, err := open(t, encrypted).Version(t.Context()); err != nil {
			t.Errorf("TLS: %v", err)
		}
		encrypted.TLSMode = engine.TLSVerifyFull
		if _, err := open(t, encrypted).Version(t.Context()); err == nil {
			t.Error("an unknown certificate was accepted")
		}
	})
}
