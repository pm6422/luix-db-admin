// Package mysql reads MySQL databases.
package mysql

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"net"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"

	"github.com/pm6422/luix-db-admin/internal/engine"
)

type database struct {
	engine.Reader
	db *sql.DB
	// Separate, because all connections of db may be busy with the queries to stop.
	killer *sql.DB
	target engine.Target
	// The connection of a snapshot, instead of one from db.
	conn *sql.Conn
	id   int64
}

func configure(t engine.Target) (*mysql.Config, error) {
	tlsConfig, err := t.TLSConfig()
	if err != nil {
		return nil, err
	}
	config := mysql.NewConfig()
	config.Net, config.Addr = "tcp", net.JoinHostPort(t.Host, strconv.Itoa(t.Port))
	config.User, config.Passwd, config.DBName = t.Username, t.Password, t.Database
	config.Timeout = engine.ConnectTimeout
	config.TLS = tlsConfig
	return config, nil
}

// Open prepares a connection pool; it does not connect yet.
func Open(t engine.Target) (engine.Engine, error) {
	config, err := configure(t)
	if err != nil {
		return nil, err
	}
	config.Params = map[string]string{"transaction_read_only": "1"} // browsing never writes
	connector, err := mysql.NewConnector(config)
	if err != nil {
		return nil, err
	}
	db := sql.OpenDB(connector)
	engine.LimitPool(db)
	killer := sql.OpenDB(connector)
	killer.SetMaxIdleConns(-1)
	d := &database{db: db, killer: killer, target: t}
	d.Reader = engine.Reader{Dialect: dialect{}, Describe: d.Table, Query: d.query}
	return d, nil
}

// query also stops the query on the server when ctx ends: the driver only drops the connection,
// after which MySQL would carry on.
func (d *database) query(ctx context.Context, query string, args []any, scan func(*sql.Rows) error) error {
	if d.conn != nil {
		_, err := d.stoppable(ctx, d.id, func() error { return engine.Each(ctx, d.conn, query, args, scan) })
		return err
	}
	conn, err := d.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	var id int64
	if err := conn.QueryRowContext(ctx, "SELECT CONNECTION_ID()").Scan(&id); err != nil {
		return err
	}
	clean, err := d.stoppable(ctx, id, func() error { return engine.Each(ctx, conn, query, args, scan) })
	if !clean {
		_ = conn.Raw(func(any) error { return driver.ErrBadConn })
	}
	return err
}

// stoppable runs f and kills its query when ctx ends. After that the connection is not clean: the
// kill may have come after the query, and would then hit the next one.
func (d *database) stoppable(ctx context.Context, id int64, f func() error) (clean bool, err error) {
	killed := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		defer close(killed)
		killCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), engine.ConnectTimeout)
		defer cancel()
		_, _ = d.killer.ExecContext(killCtx, "KILL QUERY "+strconv.FormatInt(id, 10))
	})
	err = f()
	if stop() {
		return true, err
	}
	<-killed
	if err == nil {
		err = ctx.Err()
	}
	return false, err
}

func (d *database) Connected() bool { return d.db.Stats().OpenConnections > 0 }

func (d *database) Close() error { return errors.Join(d.db.Close(), d.killer.Close()) }

func (d *database) Capabilities() engine.Capabilities { return engine.Capabilities{Databases: true} }

func (d *database) Version(ctx context.Context) (string, error) {
	var version string
	err := d.db.QueryRowContext(ctx, "SELECT VERSION()").Scan(&version)
	return "MySQL " + version, err
}

func (d *database) Databases(ctx context.Context) ([]string, error) {
	return d.Query.Strings(ctx, `SELECT SCHEMA_NAME FROM information_schema.SCHEMATA
		ORDER BY SCHEMA_NAME IN ('information_schema', 'mysql', 'performance_schema', 'sys'), SCHEMA_NAME`)
}

func (d *database) Schemas(context.Context) ([]string, error) { return []string{}, nil }

func (d *database) Objects(ctx context.Context, schema string) ([]engine.Object, error) {
	out := []engine.Object{}
	err := d.query(ctx, `SELECT TABLE_NAME, IF(TABLE_TYPE LIKE '%VIEW', 'view', 'table'), TABLE_ROWS,
			IF(TABLE_TYPE LIKE '%VIEW', '', TABLE_COMMENT)
		FROM information_schema.TABLES WHERE TABLE_SCHEMA = ? ORDER BY TABLE_NAME`, []any{schema},
		func(rows *sql.Rows) error {
			var o engine.Object
			if err := rows.Scan(&o.Name, &o.Kind, &o.EstimatedRows, &o.Comment); err != nil {
				return err
			}
			out = append(out, o)
			return nil
		})
	return out, err
}

func (d *database) Table(ctx context.Context, ref engine.TableRef) (*engine.Table, error) {
	t := &engine.Table{Columns: []engine.Column{}, Indexes: []engine.Index{}, ForeignKeys: []engine.ForeignKey{}, Checks: []engine.Check{}}
	where := []any{ref.Schema, ref.Name}
	err := d.query(ctx, `SELECT IF(TABLE_TYPE LIKE '%VIEW', 'view', 'table'), IF(TABLE_TYPE LIKE '%VIEW', '', TABLE_COMMENT)
		FROM information_schema.TABLES WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ?`, where,
		func(rows *sql.Rows) error { return rows.Scan(&t.Kind, &t.Comment) })
	if err != nil {
		return nil, err
	}
	if t.Kind == "" {
		return nil, engine.ErrNotFound
	}

	err = d.query(ctx, `SELECT COLUMN_NAME, COLUMN_TYPE, DATA_TYPE, IS_NULLABLE = 'YES', COLUMN_DEFAULT, EXTRA,
			COALESCE(GENERATION_EXPRESSION, ''), COLUMN_COMMENT, COLUMN_KEY = 'PRI'
		FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ? ORDER BY ORDINAL_POSITION`, where,
		func(rows *sql.Rows) error {
			var c engine.Column
			var generation string
			if err := rows.Scan(&c.Name, &c.Type, &c.Base, &c.Nullable, &c.Default, &c.Extra, &generation, &c.Comment, &c.PrimaryKey); err != nil {
				return err
			}
			c.Base = strings.ToLower(c.Base)
			c.Binary = strings.HasSuffix(c.Base, "blob") || strings.HasSuffix(c.Base, "binary")
			c.Extra = strings.TrimSpace(strings.ReplaceAll(c.Extra, "DEFAULT_GENERATED", ""))
			if generation != "" {
				c.Extra += " AS (" + generation + ")"
			}
			c.Computed = generation != ""
			c.ReadOnly = generation != "" || isGeometry(c.Base) // the text of a geometry lacks its reference system
			t.Columns = append(t.Columns, c)
			return nil
		})
	if err != nil {
		return nil, err
	}

	err = d.query(ctx, `SELECT INDEX_NAME, NON_UNIQUE = 0, COLUMN_NAME, EXPRESSION, SUB_PART
		FROM information_schema.STATISTICS WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ?
		ORDER BY INDEX_NAME <> 'PRIMARY', INDEX_NAME, SEQ_IN_INDEX`, where,
		func(rows *sql.Rows) error {
			var name string
			var unique bool
			var column, expression *string
			var prefix *int64
			if err := rows.Scan(&name, &unique, &column, &expression, &prefix); err != nil {
				return err
			}
			if n := len(t.Indexes); n == 0 || t.Indexes[n-1].Name != name {
				t.Indexes = append(t.Indexes, engine.Index{Name: name, Primary: name == "PRIMARY", Unique: unique, Identifies: true})
			}
			index := &t.Indexes[len(t.Indexes)-1]
			switch {
			case column == nil:
				index.Identifies = false
				index.Columns = append(index.Columns, "("+deref(expression)+")")
			case prefix != nil:
				index.Identifies = false
				index.Columns = append(index.Columns, fmt.Sprintf("%s(%d)", *column, *prefix))
			default:
				index.Columns = append(index.Columns, *column)
			}
			return nil
		})
	if err != nil {
		return nil, err
	}

	err = d.query(ctx, `SELECT k.CONSTRAINT_NAME, k.COLUMN_NAME, k.REFERENCED_TABLE_SCHEMA, k.REFERENCED_TABLE_NAME,
			k.REFERENCED_COLUMN_NAME, r.UPDATE_RULE, r.DELETE_RULE
		FROM information_schema.KEY_COLUMN_USAGE k
		JOIN information_schema.REFERENTIAL_CONSTRAINTS r
			ON r.CONSTRAINT_SCHEMA = k.CONSTRAINT_SCHEMA AND r.CONSTRAINT_NAME = k.CONSTRAINT_NAME AND r.TABLE_NAME = k.TABLE_NAME
		WHERE k.TABLE_SCHEMA = ? AND k.TABLE_NAME = ? AND k.REFERENCED_TABLE_NAME IS NOT NULL
		ORDER BY k.CONSTRAINT_NAME, k.ORDINAL_POSITION`, where,
		func(rows *sql.Rows) error {
			var fk engine.ForeignKey
			var column, refColumn string
			if err := rows.Scan(&fk.Name, &column, &fk.RefSchema, &fk.RefTable, &refColumn, &fk.OnUpdate, &fk.OnDelete); err != nil {
				return err
			}
			if n := len(t.ForeignKeys); n == 0 || t.ForeignKeys[n-1].Name != fk.Name {
				t.ForeignKeys = append(t.ForeignKeys, fk)
			}
			last := &t.ForeignKeys[len(t.ForeignKeys)-1]
			last.Columns, last.RefColumns = append(last.Columns, column), append(last.RefColumns, refColumn)
			return nil
		})
	if err != nil {
		return nil, err
	}

	err = d.query(ctx, `SELECT c.CONSTRAINT_NAME, c.CHECK_CLAUSE FROM information_schema.CHECK_CONSTRAINTS c
		JOIN information_schema.TABLE_CONSTRAINTS t ON t.CONSTRAINT_SCHEMA = c.CONSTRAINT_SCHEMA AND t.CONSTRAINT_NAME = c.CONSTRAINT_NAME
		WHERE t.TABLE_SCHEMA = ? AND t.TABLE_NAME = ? AND t.CONSTRAINT_TYPE = 'CHECK' ORDER BY c.CONSTRAINT_NAME`, where,
		func(rows *sql.Rows) error {
			var c engine.Check
			if err := rows.Scan(&c.Name, &c.Definition); err != nil {
				return err
			}
			c.Definition = "CHECK " + c.Definition
			t.Checks = append(t.Checks, c)
			return nil
		})
	if err != nil {
		return nil, err
	}
	t.SetKey()
	return t, nil
}

func (d *database) DDL(ctx context.Context, ref engine.TableRef) (engine.DDL, error) {
	var q dialect
	var ddl engine.DDL
	// The second column is the statement; views have two more.
	err := d.query(ctx, "SHOW CREATE TABLE "+q.Quote(ref.Schema)+"."+q.Quote(ref.Name), nil, func(rows *sql.Rows) error {
		columns, err := rows.Columns()
		if err != nil {
			return err
		}
		values := make([]sql.RawBytes, len(columns))
		targets := make([]any, len(columns))
		for i := range values {
			targets[i] = &values[i]
		}
		if err := rows.Scan(targets...); err != nil {
			return err
		}
		ddl.SQL = string(values[1]) + ";\n"
		return nil
	})
	return ddl, err
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

type dialect struct{}

func (dialect) Quote(name string) string { return engine.QuoteWith("`", name) }

func (dialect) Placeholder(int) string { return "?" }

func (q dialect) Raw(c engine.Column) string {
	name := "t." + q.Quote(c.Name)
	switch {
	case c.Binary || strings.HasSuffix(c.Base, "char") || strings.HasSuffix(c.Base, "text"):
		return name
	case c.Base == "bit": // as a number
		return "CAST(" + name + " + 0 AS CHAR)"
	case isGeometry(c.Base):
		return "ST_AsText(" + name + ")"
	}
	return "CAST(" + name + " AS CHAR)"
}

func (q dialect) Preview(c engine.Column) string {
	length, kind := engine.MaxText+1, "text"
	if c.Binary {
		length, kind = engine.MaxBinary, "blob"
	}
	return fmt.Sprintf("SUBSTR(%s, 1, %d), OCTET_LENGTH(%s), '%s'", q.Raw(c), length, q.Raw(c), kind)
}

var decimal = regexp.MustCompile(`^[+-]?(\d+\.?\d*|\.\d+)$`)

// Compare checks numbers itself: MySQL would read "abc" as 0, and round large ones that arrive as text.
func (q dialect) Compare(c engine.Column, op, value string, arg func(any) string) (string, error) {
	name := "t." + q.Quote(c.Name)
	if op == engine.OpContains {
		return "LOCATE(LOWER(" + arg(value) + "), LOWER(" + q.Raw(c) + ")) > 0", nil
	}
	operator := " " + engine.Operators[op] + " "
	number := strings.TrimSpace(value)
	switch c.Base {
	case "tinyint", "smallint", "mediumint", "int", "bigint", "year", "bit", "decimal":
		if !decimal.MatchString(number) {
			return "", engine.Invalid("%q is not a number", value)
		}
		if n, err := strconv.ParseInt(number, 10, 64); err == nil {
			return name + operator + arg(n), nil
		}
		if n, err := strconv.ParseUint(number, 10, 64); err == nil {
			return name + operator + arg(n), nil
		}
		return name + operator + "CAST(" + arg(number) + " AS DECIMAL(65, 30))", nil
	case "float", "double":
		n, err := strconv.ParseFloat(number, 64)
		if err != nil {
			return "", engine.Invalid("%q is not a number", value)
		}
		return name + operator + arg(n), nil
	case "json":
		return name + operator + "CAST(" + arg(value) + " AS JSON)", nil
	}
	if c.Binary {
		data, err := engine.ParseBinary(value)
		if err != nil {
			return "", err
		}
		return name + operator + arg(data), nil
	}
	return name + operator + arg(value), nil
}

func (q dialect) Assign(c engine.Column, v engine.Value, arg func(any) string) (string, error) {
	switch {
	case c.Binary:
		return arg([]byte(v.Data)), nil
	case v.Binary:
		return "", engine.Invalid("Column %q does not store bytes", c.Name)
	case c.Base == "bit": // text would be stored as its bytes
		n, err := strconv.ParseUint(strings.TrimSpace(v.Data), 10, 64)
		if err != nil {
			return "", engine.Invalid("%q is not a whole number", v.Data)
		}
		return arg(n), nil
	}
	return arg(v.Data), nil
}

func (dialect) Insert(names, values []string) string {
	return "(" + strings.Join(names, ", ") + ") VALUES (" + strings.Join(values, ", ") + ")"
}

func (q dialect) Identify(c engine.Column, key string, arg func(any) string) (string, error) {
	return q.Compare(c, engine.OpEqual, key, arg)
}

// Same compares the bytes of the text: 'a' = 'A' is true in MySQL, and 0.1 is not equal to a float 0.1.
func (q dialect) Same(c engine.Column, v engine.Value, arg func(any) string) string {
	if c.Binary {
		return q.Raw(c) + " = " + arg([]byte(v.Data))
	}
	return "CAST(CONVERT(" + q.Raw(c) + " USING utf8mb4) AS BINARY) = CAST(" + arg(v.Data) + " AS BINARY)"
}

var escapes = strings.NewReplacer(`\`, `\\`, "'", "''", "\x00", `\0`)

// Exact returns geometries as MySQL stores them, and float with all digits instead of six.
func (q dialect) Exact(c engine.Column) string {
	switch {
	case isGeometry(c.Base):
		return "t." + q.Quote(c.Name)
	case c.Base == "float":
		return "CAST(t." + q.Quote(c.Name) + " + 0e0 AS CHAR)"
	}
	return q.Raw(c)
}

func (q dialect) Write(c engine.Column, v any) string {
	text := engine.NewValue(v, false).Data
	switch {
	case c.Binary || isGeometry(c.Base):
		return fmt.Sprintf("x'%x'", text)
	case strings.HasSuffix(c.Base, "int") || slices.Contains([]string{"decimal", "float", "double", "bit", "year"}, c.Base):
		return text
	}
	return "'" + scriptEscapes.Replace(text) + "'"
}

func (dialect) IsBinary(c engine.Column, _ any) bool { return c.Binary }

// The mysql client changes line breaks of a script, also inside of text.
var scriptEscapes = strings.NewReplacer(`\`, `\\`, "'", "''", "\x00", `\0`, "\n", `\n`, "\r", `\r`, "\x1a", `\Z`)

func (dialect) Literal(v any) string {
	switch v := v.(type) {
	case string:
		return "'" + escapes.Replace(v) + "'"
	case []byte:
		return fmt.Sprintf("x'%x'", v)
	}
	return fmt.Sprint(v)
}

// Columns lists the column names of all tables and views.
func (d *database) Columns(ctx context.Context, schema string) (map[string][]string, error) {
	return d.Query.Names(ctx, `SELECT TABLE_NAME, COLUMN_NAME FROM information_schema.COLUMNS
		WHERE TABLE_SCHEMA = ? ORDER BY TABLE_NAME, ORDINAL_POSITION`, schema)
}

func isGeometry(base string) bool {
	switch base {
	case "geometry", "point", "linestring", "polygon", "multipoint", "multilinestring", "multipolygon", "geomcollection", "geometrycollection":
		return true
	}
	return false
}

func init() {
	// Dropped connections are normal after a cancelled query and are reported as errors anyway.
	_ = mysql.SetLogger(silent{})
}

type silent struct{}

func (silent) Print(...any) {}

func (d *database) CreateDatabase(name string) (string, error) {
	return "CREATE DATABASE " + (dialect{}).Quote(name), engine.CheckNewName(name, utf8.RuneCountInString(name) > 64)
}

// DropDatabase needs no force, because MySQL does not mind connected programs.
func (d *database) DropDatabase(name string, _ bool) (string, error) {
	if slices.Contains([]string{"information_schema", "mysql", "performance_schema", "sys"}, strings.ToLower(name)) {
		return "", engine.Invalid("The server needs this database")
	}
	return "DROP DATABASE " + (dialect{}).Quote(name), nil
}

// IsReadOnly tells the tests whether sessions can write.
func (d *database) IsReadOnly() bool { return d.target.ReadOnly }
