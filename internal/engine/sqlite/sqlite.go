// Package sqlite reads SQLite files.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"modernc.org/sqlite"

	"github.com/pm6422/luix-db-admin/internal/engine"
)

const driverName = "sqlite-guarded"

func init() {
	guarded := &sqlite.Driver{}
	guarded.RegisterConnectionHook(func(conn sqlite.ExecQuerierContext, _ string) error {
		registerer, ok := conn.(sqlite.AuthorizerRegisterer)
		if !ok {
			return errors.New("sqlite: the driver has no authorizer")
		}
		return registerer.RegisterAuthorizer(authorize)
	})
	sql.Register(driverName, guarded)
}

// authorize denies ATTACH, which would open any file of the server. VACUUM INTO needs it as well.
func authorize(action sqlite.AuthorizerActionCode, _, _, _, _ string) sqlite.AuthorizerReturnCode {
	if action == sqlite.AuthAttach {
		return sqlite.AuthorizerDeny
	}
	return sqlite.AuthorizerOK
}

type database struct {
	engine.Reader
	db     *sql.DB
	conn   engine.Querier // db, or the connection of a snapshot
	target engine.Target
}

func connect(t engine.Target, pragma string) (*sql.DB, error) {
	params := url.Values{"_pragma": {"busy_timeout(5000)", pragma}, "mode": {"rw"}} // never creates a file
	if t.ReadOnly {
		params.Set("mode", "ro")
	}
	return sql.Open(driverName, "file:"+(&url.URL{Path: t.FilePath}).EscapedPath()+"?"+params.Encode())
}

// Open prepares access to an existing file. The caller has checked that the file may be opened.
func Open(t engine.Target) (engine.Engine, error) {
	db, err := connect(t, "query_only(1)")
	if err != nil {
		return nil, err
	}
	engine.LimitPool(db)
	d := &database{db: db, conn: db, target: t}
	d.Reader = engine.Reader{Dialect: dialect{}, Describe: d.Table, Query: d.query}
	return d, nil
}

func (d *database) query(ctx context.Context, query string, args []any, scan func(*sql.Rows) error) error {
	return engine.Each(ctx, d.conn, query, args, scan)
}

func (d *database) Connected() bool { return d.db.Stats().OpenConnections > 0 }

func (d *database) Close() error { return d.db.Close() }

func (d *database) Capabilities() engine.Capabilities { return engine.Capabilities{} }

func (d *database) Version(ctx context.Context) (string, error) {
	var version string
	// Reading the schema fails if the file is not a database.
	err := d.db.QueryRowContext(ctx, "SELECT sqlite_version() FROM (SELECT COUNT(*) FROM sqlite_schema)").Scan(&version)
	return "SQLite " + version, err
}

func (d *database) Databases(context.Context) ([]string, error) { return []string{}, nil }
func (d *database) Schemas(context.Context) ([]string, error)   { return []string{}, nil }

func (d *database) Objects(ctx context.Context, _ string) ([]engine.Object, error) {
	out := []engine.Object{}
	err := d.query(ctx, `SELECT name, CASE type WHEN 'view' THEN 'view' WHEN 'virtual' THEN 'virtual_table' ELSE 'table' END
		FROM pragma_table_list WHERE schema = 'main' AND name NOT LIKE 'sqlite\_%' ESCAPE '\' ORDER BY name COLLATE NOCASE`, nil,
		func(rows *sql.Rows) error {
			var o engine.Object
			if err := rows.Scan(&o.Name, &o.Kind); err != nil {
				return err
			}
			out = append(out, o)
			return nil
		})
	return out, err
}

func (d *database) Table(ctx context.Context, ref engine.TableRef) (*engine.Table, error) {
	t := &engine.Table{Columns: []engine.Column{}, Indexes: []engine.Index{}, ForeignKeys: []engine.ForeignKey{}, Checks: []engine.Check{}}
	name := []any{ref.Name}
	var withoutRowID bool
	err := d.query(ctx, `SELECT CASE type WHEN 'view' THEN 'view' WHEN 'virtual' THEN 'virtual_table' ELSE 'table' END, wr
		FROM pragma_table_list WHERE schema = 'main' AND name = ?`, name,
		func(rows *sql.Rows) error { return rows.Scan(&t.Kind, &withoutRowID) })
	if err != nil {
		return nil, err
	}
	if t.Kind == "" {
		return nil, engine.ErrNotFound
	}

	primary := map[int]string{}
	taken := map[string]bool{}
	err = d.query(ctx, `SELECT name, type, "notnull", dflt_value, pk, hidden FROM pragma_table_xinfo(?) WHERE hidden <> 1 ORDER BY cid`, name,
		func(rows *sql.Rows) error {
			var c engine.Column
			var notNull bool
			var position, hidden int
			if err := rows.Scan(&c.Name, &c.Type, &notNull, &c.Default, &position, &hidden); err != nil {
				return err
			}
			c.Nullable, c.PrimaryKey, c.Base = !notNull, position > 0, affinity(c.Type)
			c.Extra = map[int]string{2: "GENERATED ALWAYS VIRTUAL", 3: "GENERATED ALWAYS STORED"}[hidden]
			c.ReadOnly, c.Computed = hidden != 0, hidden != 0
			if position > 0 {
				primary[position] = c.Name
			}
			taken[strings.ToLower(c.Name)] = true
			t.Columns = append(t.Columns, c)
			return nil
		})
	if err != nil {
		return nil, err
	}

	type listed struct {
		engine.Index
		origin  string
		partial bool
	}
	var indexes []listed
	err = d.query(ctx, `SELECT name, "unique", origin, partial FROM pragma_index_list(?) ORDER BY origin <> 'pk', name`, name,
		func(rows *sql.Rows) error {
			var i listed
			if err := rows.Scan(&i.Name, &i.Unique, &i.origin, &i.partial); err != nil {
				return err
			}
			indexes = append(indexes, i)
			return nil
		})
	if err != nil {
		return nil, err
	}
	hasPrimaryIndex := false
	for _, i := range indexes {
		i.Primary, i.Identifies = i.origin == "pk", !i.partial
		hasPrimaryIndex = hasPrimaryIndex || i.Primary
		if i.partial {
			i.Where = "partial"
		}
		err := d.query(ctx, `SELECT name FROM pragma_index_xinfo(?) WHERE key = 1 ORDER BY seqno`, []any{i.Name}, func(rows *sql.Rows) error {
			var column *string
			if err := rows.Scan(&column); err != nil {
				return err
			}
			if column == nil {
				i.Identifies = false
				i.Columns = append(i.Columns, "(expression)")
				return nil
			}
			i.Columns = append(i.Columns, *column)
			return nil
		})
		if err != nil {
			return nil, err
		}
		t.Indexes = append(t.Indexes, i.Index)
	}
	if len(primary) > 0 && !hasPrimaryIndex { // INTEGER PRIMARY KEY has no index of its own
		index := engine.Index{Name: "PRIMARY KEY", Primary: true, Unique: true}
		for i := 1; i <= len(primary); i++ {
			index.Columns = append(index.Columns, primary[i])
		}
		t.Indexes = append([]engine.Index{index}, t.Indexes...)
	}

	last := -1
	err = d.query(ctx, `SELECT id, "table", "from", COALESCE("to", ''), on_update, on_delete FROM pragma_foreign_key_list(?) ORDER BY id, seq`, name,
		func(rows *sql.Rows) error {
			var fk engine.ForeignKey
			var id int
			var from, to string
			fk.RefColumns = []string{}
			if err := rows.Scan(&id, &fk.RefTable, &from, &to, &fk.OnUpdate, &fk.OnDelete); err != nil {
				return err
			}
			if id != last {
				t.ForeignKeys = append(t.ForeignKeys, fk)
				last = id
			}
			current := &t.ForeignKeys[len(t.ForeignKeys)-1]
			current.Columns = append(current.Columns, from)
			if to != "" { // otherwise the primary key of the other table
				current.RefColumns = append(current.RefColumns, to)
			}
			return nil
		})
	if err != nil {
		return nil, err
	}

	t.SetKey()
	if t.Kind == engine.KindTable && !withoutRowID { // better than a primary key, which may contain NULL here
		t.Key = nil
		for _, alias := range []string{"rowid", "_rowid_", "oid"} {
			if !taken[alias] {
				t.Key = []engine.Column{{Name: alias, Type: "INTEGER", Base: affinityNumeric}}
				break
			}
		}
	}
	return t, nil
}

func (d *database) DDL(ctx context.Context, ref engine.TableRef) (engine.DDL, error) {
	statements, err := d.Query.Strings(ctx, `SELECT sql FROM sqlite_schema WHERE tbl_name = ? AND sql IS NOT NULL
		ORDER BY CASE type WHEN 'table' THEN 0 WHEN 'view' THEN 0 WHEN 'index' THEN 1 ELSE 2 END, name`, ref.Name)
	if err != nil {
		return engine.DDL{}, err
	}
	if len(statements) == 0 {
		return engine.DDL{}, engine.ErrNotFound
	}
	return engine.DDL{SQL: strings.Join(statements, ";\n\n") + ";\n"}, nil
}

// Column affinities, see https://www.sqlite.org/datatype3.html.
const (
	affinityNumeric = "numeric"
	affinityText    = "text"
	affinityNone    = "none"
)

func affinity(declared string) string {
	declared = strings.ToUpper(declared)
	has := func(parts ...string) bool {
		for _, part := range parts {
			if strings.Contains(declared, part) {
				return true
			}
		}
		return false
	}
	switch {
	case has("INT"):
		return affinityNumeric
	case has("CHAR", "CLOB", "TEXT"):
		return affinityText
	case declared == "" || has("BLOB"):
		return affinityNone
	}
	return affinityNumeric
}

type dialect struct{}

func (dialect) Quote(name string) string { return engine.QuoteWith(`"`, name) }

func (dialect) Placeholder(int) string { return "?" }

// Raw is an expression, not a plain column: the driver turns text in a DATETIME column into a time.
func (q dialect) Raw(c engine.Column) string { return "+t." + q.Quote(c.Name) }

// Preview passes short text whole, because substr stops at a NUL character. Where that happens in
// a long text, the kind says that the value is incomplete.
func (q dialect) Preview(c engine.Column) string {
	name := "t." + q.Quote(c.Name)
	return fmt.Sprintf("CASE WHEN octet_length(%[1]s) <= %[2]d THEN %[1]s WHEN typeof(%[1]s) = 'text' THEN substr(%[1]s, 1, %[3]d) "+
		"WHEN typeof(%[1]s) = 'blob' THEN substr(%[1]s, 1, %[2]d) ELSE %[1]s END, octet_length(%[1]s), "+
		"CASE WHEN typeof(%[1]s) = 'text' AND octet_length(%[1]s) > %[2]d AND instr(%[1]s, char(0)) > 0 THEN '%[4]s' ELSE typeof(%[1]s) END",
		name, engine.MaxBinary, engine.MaxText+1, engine.KindCut)
}

func (q dialect) Compare(c engine.Column, op, value string, arg func(any) string) (string, error) {
	name := "t." + q.Quote(c.Name)
	if op == engine.OpContains {
		return "instr(lower(" + name + "), lower(" + arg(value) + ")) > 0", nil
	}
	operator := " " + engine.Operators[op] + " "
	if c.Base != affinityNone { // SQLite converts the value like one that is stored in the column
		return name + operator + arg(value), nil
	}
	// Here it converts nothing, so 1, '1' and x'31' are three different values.
	if strings.HasPrefix(value, `\x`) {
		data, err := engine.ParseBinary(value)
		if err != nil {
			return "", err
		}
		return name + operator + arg(data), nil
	}
	number := parseNumber(value)
	switch {
	case number == nil:
		return name + operator + arg(value), nil
	case op == engine.OpEqual:
		return name + " IN (" + arg(number) + ", " + arg(value) + ")", nil
	case op == engine.OpNotEqual:
		return name + " NOT IN (" + arg(number) + ", " + arg(value) + ")", nil
	}
	return name + operator + arg(number), nil
}

// parseNumber returns an int64, a float64, or nil when the text is not a number.
func parseNumber(value string) any {
	if n, err := strconv.ParseInt(value, 10, 64); err == nil {
		return n
	}
	if n, err := strconv.ParseFloat(value, 64); err == nil {
		return n
	}
	return nil
}

// Assign lets SQLite convert the text as the column asks for. A column without a type stores what
// it is given, so there a number has to be recognised here.
func (dialect) Assign(c engine.Column, v engine.Value, arg func(any) string) (string, error) {
	if v.Binary {
		return arg([]byte(v.Data)), nil
	}
	if number := parseNumber(v.Data); c.Base == affinityNone && number != nil && engine.ValueCell(number, false).Text == v.Data {
		return arg(number), nil
	}
	return arg(v.Data), nil
}

func (dialect) Insert(names, values []string) string { return engine.Insert(names, values) }

func (q dialect) Identify(c engine.Column, key string, arg func(any) string) (string, error) {
	return q.Compare(c, engine.OpEqual, key, arg)
}

// Same has to consider that any column can hold a number or a text that look the same.
func (q dialect) Same(c engine.Column, v engine.Value, arg func(any) string) string {
	if v.Binary {
		return "CAST(t." + q.Quote(c.Name) + " AS BLOB) = " + arg([]byte(v.Data))
	}
	name := "+t." + q.Quote(c.Name) + " COLLATE BINARY"
	if number := parseNumber(v.Data); number != nil {
		return name + " IN (" + arg(number) + ", " + arg(v.Data) + ")"
	}
	return name + " = " + arg(v.Data)
}

func (q dialect) Exact(c engine.Column) string { return q.Raw(c) }

// Write follows the type of the value, not of the column, because SQLite stores any type anywhere.
func (q dialect) Write(_ engine.Column, v any) string {
	switch v := v.(type) {
	case string:
		if strings.ContainsRune(v, 0) || !utf8.ValidString(v) { // ends a script, or is changed by editors
			return fmt.Sprintf("CAST(x'%x' AS TEXT)", v)
		}
	case float64:
		if math.IsInf(v, 0) {
			return map[bool]string{true: "9e999", false: "-9e999"}[v > 0]
		}
	}
	return q.Literal(v)
}

func (dialect) IsBinary(_ engine.Column, v any) bool {
	_, binary := v.([]byte)
	return binary
}

func (dialect) Literal(v any) string {
	switch v := v.(type) {
	case string:
		return engine.QuoteWith("'", v)
	case []byte:
		return fmt.Sprintf("x'%x'", v)
	}
	return engine.ValueCell(v, false).Text
}

// Columns lists the column names of all tables and views.
func (d *database) Columns(ctx context.Context, _ string) (map[string][]string, error) {
	return d.Query.Names(ctx, `SELECT l.name, c.name FROM pragma_table_list l JOIN pragma_table_xinfo(l.name) c
		WHERE l.schema = 'main' AND l.name NOT LIKE 'sqlite\_%' ESCAPE '\' AND c.hidden <> 1 ORDER BY l.name, c.cid`)
}

func (d *database) CreateDatabase(string) (string, error) {
	return "", engine.Invalid("A SQLite database is a file. Add a connection to create one.")
}

func (d *database) DropDatabase(string, bool) (string, error) {
	return "", engine.Invalid("A SQLite database is a file. Delete the file to delete the database.")
}

// IsReadOnly tells the tests whether sessions can write.
func (d *database) IsReadOnly() bool { return d.target.ReadOnly }
