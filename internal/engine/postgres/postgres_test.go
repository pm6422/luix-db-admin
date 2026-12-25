package postgres

import (
	"cmp"
	"database/sql"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/testcontainers/testcontainers-go"
	container "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/pm6422/luix-db-admin/internal/engine"
	"github.com/pm6422/luix-db-admin/internal/engine/enginetest"
)

const schema = `
CREATE SCHEMA "S x";
SET search_path = "S x";
CREATE TABLE items (id int PRIMARY KEY, name text, big text, data bytea);
INSERT INTO items (id, name) VALUES (1, 'Alpha'), (2, 'beta'), (3, ''), (4, NULL), (5, '100%_\');
INSERT INTO items VALUES (6, NULL, repeat('表', 10001), decode(repeat('ab', 100), 'hex'));
CREATE TABLE pairs (a int, b int, note text, PRIMARY KEY (a, b));
INSERT INTO pairs VALUES (1, 1, 'x'), (1, 2, 'x'), (2, 1, 'x');
CREATE VIEW items_view AS SELECT * FROM items;
CREATE TABLE keyless (v int);
INSERT INTO keyless VALUES (1), (1);

CREATE TYPE mood AS ENUM ('sad', 'very happy');
CREATE DOMAIN code AS char(4);
CREATE TABLE text (id int PRIMARY KEY, text text, c0 int);
INSERT INTO text VALUES (1, 'b', 1), (2, 'a', 2);
CREATE TABLE child (id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, item int REFERENCES items ON DELETE CASCADE,
  a int, b int DEFAULT 5, twice int GENERATED ALWAYS AS (a * 2) STORED, code varchar(3) NOT NULL UNIQUE, price numeric(10,2) CHECK (price > 0),
  CONSTRAINT "pair fk" FOREIGN KEY (a, b) REFERENCES pairs (a, b));
CREATE UNIQUE INDEX child_part ON child (item) WHERE item > 0;
CREATE INDEX child_expr ON child (abs(a), b);
COMMENT ON TABLE child IS 'It''s a \ child';
COMMENT ON COLUMN child.a IS 'first';
CREATE TABLE parted (id int, day date) PARTITION BY RANGE (day);
CREATE MATERIALIZED VIEW mat AS SELECT 1 AS one;
CREATE VIEW slow AS SELECT 1 AS one WHERE pg_sleep(20)::text = '';
CREATE FUNCTION writes() RETURNS int LANGUAGE sql AS 'INSERT INTO "S x".keyless VALUES (2) RETURNING v';
CREATE VIEW writing AS SELECT "S x".writes();
CREATE TABLE no_columns ();
INSERT INTO no_columns DEFAULT VALUES;
`

// Values that a conversion would change. The name is the type.
var values = []struct {
	kind string
	sql  string
	want []string
}{
	{"bigint", `(9223372036854775807), (-9223372036854775808), (NULL)`, []string{`"9223372036854775807"`, `"-9223372036854775808"`, `null`}},
	{"numeric", `(1.10), (123456789012345678901234567890.123456789), ('NaN')`, []string{`"1.10"`, `"123456789012345678901234567890.123456789"`, `"NaN"`}},
	{"double precision", `(0.1), (1e300), ('-Infinity')`, []string{`"0.1"`, `"1e+300"`, `"-Infinity"`}},
	{"boolean", `(true), (false)`, []string{`"true"`, `"false"`}},
	{"char(4)", `('ab'), ('')`, []string{`"ab  "`, `"    "`}},
	{"code", `('ab')`, []string{`"ab  "`}},
	{"varchar(3)", `('abc')`, []string{`"abc"`}},
	{"date", `('2026-01-02'), ('0044-03-15 BC'), ('infinity')`, []string{`"2026-01-02"`, `"0044-03-15 BC"`, `"infinity"`}},
	{"timestamp", `('2026-01-02 03:04:05.123456')`, []string{`"2026-01-02 03:04:05.123456"`}},
	{"timestamptz", `('2026-01-02 03:04:05+05')`, []string{`"2026-01-01 22:04:05+00"`}},
	{"interval", `('1 mon 2 days 03:00')`, []string{`"1 mon 2 days 03:00:00"`}},
	{"uuid", `('6ba7b810-9dad-11d1-80b4-00c04fd430c8')`, []string{`"6ba7b810-9dad-11d1-80b4-00c04fd430c8"`}},
	{"jsonb", `('{"a": 12345678901234567890}'), ('null'), (NULL)`, []string{`"{\"a\": 12345678901234567890}"`, `"null"`, `null`}},
	{"text[]", `('{a,NULL,"b c"}')`, []string{`"{a,NULL,\"b c\"}"`}},
	{"mood", `('very happy')`, []string{`"very happy"`}},
	{"bytea", `('\x00ff')`, []string{`{"hex":"00ff","kind":"binary","size":2}`}},
	{"pairs", `(ROW(1,2,'x')), (ROW(NULL,NULL,NULL))`, []string{`"(1,2,x)"`, `"(,,)"`}},
	{"inet", `('10.0.0.1/8')`, []string{`"10.0.0.1/8"`}},
	{"bit(5)", `(B'10101')`, []string{`"10101"`}},
	{"text", `('😀'), (E'a\r\n\tb'), ('<script>')`, []string{`"😀"`, `"a\r\n\tb"`, `"\u003cscript\u003e"`}},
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

func TestPostgres(t *testing.T) {
	image := cmp.Or(os.Getenv("TEST_POSTGRES_IMAGE"), "postgres:18-alpine")
	c, err := container.Run(t.Context(), image, container.WithDatabase("app"), container.WithUsername("app"), container.WithPassword("p@ss"),
		container.BasicWaitStrategies())
	testcontainers.CleanupContainer(t, c)
	if err != nil {
		t.Fatal(err)
	}
	url, err := c.ConnectionString(t.Context(), "sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	url = strings.Replace(url, "p@ss", "p%40ss", 1) // the module does not escape it
	admin, err := sql.Open("pgx", url)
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
	admin.SetMaxOpenConns(1) // keeps the search path
	// Several statements in one call need the simple protocol.
	conn, err := pgconn.Connect(t.Context(), url)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(t.Context(), schema).ReadAll(); err != nil {
		t.Fatal(err)
	}
	_ = conn.Close(t.Context())
	exec(`SET search_path = "S x"`)
	var q dialect
	exec("CREATE TABLE " + q.Quote(enginetest.WeirdName) + " (" + q.Quote(enginetest.WeirdName) + " text)")
	exec("INSERT INTO " + q.Quote(enginetest.WeirdName) + " VALUES ('ok')")

	host, _ := c.Host(t.Context())
	port, err := c.MappedPort(t.Context(), "5432/tcp")
	if err != nil {
		t.Fatal(err)
	}
	target := engine.Target{Host: host, Port: int(port.Num()), Username: "app", Password: "p@ss", Database: "app"}
	e := open(t, target)
	ref := func(name string) engine.TableRef { return engine.TableRef{Schema: "S x", Name: name} }

	enginetest.Run(t, e, "S x")
	enginetest.Cancel(t, e, ref("slow"))

	t.Run("a cancelled query stops on the server", func(t *testing.T) {
		time.Sleep(200 * time.Millisecond)
		var running int
		if err := admin.QueryRow(`SELECT count(*) FROM pg_stat_activity WHERE state = 'active' AND application_name = 'luix-db-admin'`).Scan(&running); err != nil || running != 0 {
			t.Errorf("%d still running, %v", running, err)
		}
	})

	t.Run("values", func(t *testing.T) {
		for _, v := range values {
			table := q.Quote("v " + v.kind)
			exec("CREATE TABLE " + table + " (id int GENERATED ALWAYS AS IDENTITY PRIMARY KEY, v " + v.kind + ")")
			exec("INSERT INTO " + table + " (v) VALUES " + v.sql)
			if v.kind == "pairs" { // its literal form is not one for comparisons of rows with NULL
				set := enginetest.Read(t, e, engine.RowQuery{Table: ref("v pairs")})
				enginetest.Equal(t, v.kind, enginetest.Column(t, set, "v"), v.want)
				continue
			}
			enginetest.Values(t, e, ref("v "+v.kind), v.want)
		}
	})

	enginetest.Writes(t, e, engine.Postgres, "S x")

	t.Run("read-only session", func(t *testing.T) {
		locked := target
		locked.ReadOnly = true
		enginetest.ReadOnly(t, open(t, locked), e, engine.Postgres, "S x",
			"TRUNCATE items CASCADE", "SET default_transaction_read_only = off; DELETE FROM items", "SET TRANSACTION READ WRITE; DELETE FROM items",
			"SET SESSION CHARACTERISTICS AS TRANSACTION READ WRITE; DELETE FROM items", "DO $$ BEGIN COMMIT; DELETE FROM items; END $$",
			"SELECT writes()", "ALTER TABLE items ADD COLUMN x int", "WITH d AS (DELETE FROM items RETURNING *) SELECT * FROM d",
			"PREPARE p AS DELETE FROM items; EXECUTE p", "COMMIT AND CHAIN; DELETE FROM items")
	})

	t.Run("scripts", func(t *testing.T) {
		s := enginetest.Session(t, e, "S x", 2)
		result := enginetest.Script(t, s, engine.Postgres, `CREATE FUNCTION notes() RETURNS int LANGUAGE plpgsql AS $x$ BEGIN RAISE NOTICE 'hello;'; RETURN 1; END $x$;
CREATE FUNCTION atomic(a int) RETURNS int BEGIN ATOMIC SELECT CASE WHEN a > 1 THEN 1 ELSE 2 END; SELECT 5; END;
SELECT notes(), atomic(1), '\x00ff'::bytea, 0.1::float8, true, NULL, '', 1.10, 'sad'::mood, now()::date - now()::date`)
		var got []string
		for _, c := range result.Sets[0].Rows[0] {
			got = append(got, c.Text)
		}
		enginetest.Equal(t, "values", got, []string{"1", "5", "00ff", "0.1", "true", "", "", "1.10", "sad", "0"})
		enginetest.Equal(t, "notices", result.Notices, []string{"NOTICE: hello;"})
		enginetest.Equal(t, "type", result.Sets[0].Columns[8].Type, `mood`)

		// Reading stops early, the statement does not.
		result = enginetest.Script(t, s, engine.Postgres, "UPDATE items SET big = big RETURNING id; INSERT INTO keyless SELECT 7 FROM generate_series(1, 50) RETURNING v; SELECT count(*) FROM keyless WHERE v = 7")
		enginetest.Equal(t, "written", result.Sets[0].Rows[0][0].Text, "50")
		start := time.Now()
		enginetest.Script(t, s, engine.Postgres, "SELECT generate_series(1, 1000000000000)")
		if time.Since(start) > 5*time.Second {
			t.Error("all rows were read")
		}
		var failure *engine.StatementError
		if _, err := s.Run(t.Context(), engine.Statement{SQL: "SELECT '😀',\n nope"}); !errors.As(err, &failure) || failure.Line != 2 || failure.Code != "42703" {
			t.Errorf("%#v", err)
		}
		var invalid *engine.InvalidError
		for _, statement := range []string{"COPY items FROM STDIN", "COPY items TO STDOUT", "SELECT 1; SELECT 2"} {
			_, err := s.Run(t.Context(), engine.Statement{SQL: statement})
			if !errors.As(err, &invalid) && !errors.As(err, &failure) {
				t.Errorf("%s: %v", statement, err)
			}
		}
		enginetest.Script(t, s, engine.Postgres, "SELECT 1; VACUUM keyless; BEGIN; SELECT 1/1")
		if _, err := s.Run(t.Context(), engine.Statement{SQL: "SELECT 1/0"}); err == nil || !s.InTransaction(t.Context()) {
			t.Error("a failed transaction is still open")
		}
		if err := enginetest.Apply(t, e, ref("child"), engine.Change{Kind: engine.ChangeInsert, Values: map[string]engine.Value{"code": {Data: "long"}}}); err == nil {
			t.Error("a value that is too long was shortened")
		}
	})

	t.Run("create a database", func(t *testing.T) {
		statement, err := e.CreateDatabase(`new "db"`)
		if err != nil {
			t.Fatal(err)
		}
		s := enginetest.Session(t, e, "", 1)
		enginetest.Script(t, s, engine.Postgres, statement)
		databases, err := e.Databases(t.Context())
		if err != nil || !slices.Contains(databases, `new "db"`) {
			t.Error(databases, err)
		}
		connected := target
		connected.Database = `new "db"`
		other, err := Open(connected)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = other.Close() }()
		if _, err := other.Version(t.Context()); err != nil { // stays connected
			t.Fatal(err)
		}
		drop, _ := e.DropDatabase(`new "db"`, false)
		var failure *engine.StatementError
		if _, err := s.Run(t.Context(), engine.Statement{SQL: drop}); !errors.As(err, &failure) || failure.Code != "55006" {
			t.Errorf("%v", err)
		}
		drop, _ = e.DropDatabase(`new "db"`, true)
		enginetest.Script(t, s, engine.Postgres, drop)
		if databases, _ := e.Databases(t.Context()); slices.Contains(databases, `new "db"`) {
			t.Error("still there")
		}
	})

	t.Run("sorting is not confused by names of the result", func(t *testing.T) {
		set := enginetest.Read(t, e, engine.RowQuery{Table: ref("text"), Sort: []engine.Sort{{Column: "text"}}})
		enginetest.Equal(t, "ids", enginetest.Column(t, set, "id"), []string{`"2"`, `"1"`})
	})

	t.Run("structure", func(t *testing.T) {
		table, err := e.Table(t.Context(), ref("child"))
		if err != nil {
			t.Fatal(err)
		}
		enginetest.Equal(t, "foreign keys", table.ForeignKeys, []engine.ForeignKey{
			{Name: "child_item_fkey", Columns: []string{"item"}, RefSchema: "S x", RefTable: "items", RefColumns: []string{"id"}, OnUpdate: "NO ACTION", OnDelete: "CASCADE"},
			{Name: "pair fk", Columns: []string{"a", "b"}, RefSchema: "S x", RefTable: "pairs", RefColumns: []string{"a", "b"}, OnUpdate: "NO ACTION", OnDelete: "NO ACTION"},
		})
		enginetest.Equal(t, "indexes", table.Indexes, []engine.Index{
			{Name: "child_pkey", Columns: []string{"id"}, Primary: true, Unique: true},
			{Name: "child_code_key", Columns: []string{"code"}, Unique: true},
			{Name: "child_expr", Columns: []string{"abs(a)", "b"}},
			{Name: "child_part", Columns: []string{"item"}, Unique: true, Where: "(item > 0)"},
		})
		enginetest.Equal(t, "generated", table.Columns[4].Extra, "GENERATED ALWAYS AS ((a * 2)) STORED")

		// The statement must be able to recreate the table.
		ddl, err := e.DDL(t.Context(), ref("child"))
		if err != nil {
			t.Fatal(err)
		}
		exec(`DROP TABLE child`)
		for _, statement := range strings.Split(strings.TrimSuffix(strings.TrimSpace(ddl.SQL), ";"), ";\n") {
			exec(statement)
		}
		again, err := e.DDL(t.Context(), ref("child"))
		if err != nil || again.SQL != ddl.SQL {
			t.Errorf("recreated differently:\n%s\n%s\n%v", ddl.SQL, again.SQL, err)
		}
		for name, want := range map[string]string{"parted": "PARTITION BY RANGE (day)", "mat": "CREATE MATERIALIZED VIEW"} {
			if ddl, err := e.DDL(t.Context(), ref(name)); err != nil || !strings.Contains(ddl.SQL, want) {
				t.Errorf("%s: %s, %v", name, ddl.SQL, err)
			}
		}
	})

	t.Run("system tables", func(t *testing.T) {
		for _, name := range []string{"pg_class", "pg_statistic", "pg_type", "pg_proc", "pg_stat_activity"} {
			enginetestRead(t, e, engine.TableRef{Schema: "pg_catalog", Name: name})
		}
		enginetestRead(t, e, ref("no_columns"))
	})

	t.Run("browsing never writes", func(t *testing.T) {
		if _, err := e.ReadRows(t.Context(), engine.RowQuery{Table: ref("writing"), Limit: 1}); err == nil || !strings.Contains(err.Error(), "read-only") {
			t.Errorf("got %v", err)
		}
	})

	t.Run("lists", func(t *testing.T) {
		databases, err := e.Databases(t.Context())
		enginetest.Equal(t, "databases", databases, []string{"app", "postgres"})
		schemas, err2 := e.Schemas(t.Context())
		enginetest.Equal(t, "schemas", schemas, []string{"public", "S x", "information_schema", "pg_catalog"})
		if err != nil || err2 != nil {
			t.Error(err, err2)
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
		encrypted.TLSMode = engine.TLSRequire
		if _, err := open(t, encrypted).Version(t.Context()); err == nil {
			t.Error("connected without TLS although it is required")
		}
	})
}

func enginetestRead(t *testing.T, e engine.Engine, ref engine.TableRef) {
	t.Helper()
	if set := enginetest.Read(t, e, engine.RowQuery{Table: ref, Limit: 5}); len(set.Rows) == 0 && len(set.Columns) > 0 && ref.Name != "pg_statistic" {
		t.Errorf("%s is empty", ref.Name)
	}
}
