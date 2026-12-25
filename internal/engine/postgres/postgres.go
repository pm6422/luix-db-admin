// Package postgres reads PostgreSQL databases.
package postgres

import (
	"context"
	"database/sql"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/pm6422/luix-db-admin/internal/engine"
)

type database struct {
	engine.Reader
	db     *sql.DB
	target engine.Target
}

func configure(t engine.Target) (*pgx.ConnConfig, error) {
	config, err := pgx.ParseConfig("sslmode=disable") // replaces what PG* variables would set
	if err != nil {
		return nil, err
	}
	tlsConfig, err := t.TLSConfig()
	if err != nil {
		return nil, err
	}
	config.Host, config.Port, config.User, config.Password = t.Host, uint16(t.Port), t.Username, t.Password
	config.Database = t.Database
	if config.Database == "" {
		config.Database = "postgres"
	}
	config.TLSConfig, config.Fallbacks = tlsConfig, nil
	config.ConnectTimeout = engine.ConnectTimeout
	// Without cached statements, which break when a table changes and behind some poolers.
	config.DefaultQueryExecMode = pgx.QueryExecModeExec
	config.RuntimeParams = map[string]string{
		"application_name": "luix-db-admin",
		"client_encoding":  "UTF8",
		"datestyle":        "ISO",
	}
	return config, nil
}

// Open prepares a connection pool; it does not connect yet.
func Open(t engine.Target) (engine.Engine, error) {
	config, err := configure(t)
	if err != nil {
		return nil, err
	}
	config.RuntimeParams["default_transaction_read_only"] = "on" // browsing never writes, not even through a view
	db := stdlib.OpenDB(*config)
	engine.LimitPool(db)
	d := &database{db: db, target: t}
	d.Reader = engine.Reader{Dialect: dialect{}, Describe: d.Table, Query: d.query}
	return d, nil
}

func (d *database) query(ctx context.Context, query string, args []any, scan func(*sql.Rows) error) error {
	return engine.Each(ctx, d.db, query, args, scan)
}

func (d *database) Close() error { return d.db.Close() }

func (d *database) Capabilities() engine.Capabilities {
	return engine.Capabilities{Databases: true, Schemas: true, DatabasePerConnection: true}
}

func (d *database) Version(ctx context.Context) (string, error) {
	var version string
	err := d.db.QueryRowContext(ctx, "SHOW server_version").Scan(&version)
	return "PostgreSQL " + version, err
}

func (d *database) Databases(ctx context.Context) ([]string, error) {
	return d.Query.Strings(ctx, `SELECT datname::text FROM pg_catalog.pg_database
		WHERE datallowconn AND NOT datistemplate AND has_database_privilege(oid, 'CONNECT') ORDER BY datname`)
}

func (d *database) Schemas(ctx context.Context) ([]string, error) {
	return d.Query.Strings(ctx, `SELECT nspname::text FROM pg_catalog.pg_namespace
		WHERE nspname !~ '^pg_(toast|temp_|toast_temp_)' AND has_schema_privilege(oid, 'USAGE')
		ORDER BY nspname IN ('pg_catalog', 'information_schema'), nspname <> 'public', nspname`)
}

const kindSQL = `CASE c.relkind WHEN 'v' THEN 'view' WHEN 'm' THEN 'materialized_view' WHEN 'f' THEN 'foreign_table' ELSE 'table' END`

func (d *database) Objects(ctx context.Context, schema string) ([]engine.Object, error) {
	out := []engine.Object{}
	// reltuples is -1 until the table was analysed for the first time.
	err := d.query(ctx, `SELECT c.relname::text, `+kindSQL+`,
			CASE WHEN c.relkind <> 'v' AND c.reltuples >= 0 THEN c.reltuples::bigint END,
			COALESCE(obj_description(c.oid, 'pg_class'), '')
		FROM pg_catalog.pg_class c JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = $1 AND c.relkind IN ('r', 'p', 'v', 'm', 'f') ORDER BY c.relname`, []any{schema},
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

// find returns the object id of a table or view.
func (d *database) find(ctx context.Context, ref engine.TableRef) (oid int64, t *engine.Table, err error) {
	err = d.query(ctx, `SELECT c.oid::bigint, `+kindSQL+`, COALESCE(obj_description(c.oid, 'pg_class'), '')
		FROM pg_catalog.pg_class c JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = $1 AND c.relname = $2 AND c.relkind IN ('r', 'p', 'v', 'm', 'f')`, []any{ref.Schema, ref.Name},
		func(rows *sql.Rows) error {
			t = &engine.Table{Columns: []engine.Column{}, Indexes: []engine.Index{}, ForeignKeys: []engine.ForeignKey{}, Checks: []engine.Check{}}
			return rows.Scan(&oid, &t.Kind, &t.Comment)
		})
	if err == nil && t == nil {
		err = engine.ErrNotFound
	}
	return oid, t, err
}

func (d *database) Table(ctx context.Context, ref engine.TableRef) (*engine.Table, error) {
	oid, t, err := d.find(ctx, ref)
	if err != nil {
		return nil, err
	}
	// format_type with -1 names the type without its length: a cast to varchar(3) would cut the value.
	err = d.query(ctx, `SELECT a.attname::text, format_type(a.atttypid, a.atttypmod), format_type(a.atttypid, -1),
			COALESCE(b.typname, y.typname)::text, NOT a.attnotnull, pg_get_expr(def.adbin, def.adrelid),
			a.attidentity::text, a.attgenerated::text, COALESCE(col_description(a.attrelid, a.attnum), ''),
			EXISTS (SELECT 1 FROM pg_catalog.pg_index i WHERE i.indrelid = a.attrelid AND i.indisprimary AND a.attnum = ANY (i.indkey))
		FROM pg_catalog.pg_attribute a
		JOIN pg_catalog.pg_type y ON y.oid = a.atttypid
		LEFT JOIN pg_catalog.pg_type b ON b.oid = y.typbasetype
		LEFT JOIN pg_catalog.pg_attrdef def ON def.adrelid = a.attrelid AND def.adnum = a.attnum
		WHERE a.attrelid = $1::bigint::oid AND a.attnum > 0 AND NOT a.attisdropped ORDER BY a.attnum`, []any{oid},
		func(rows *sql.Rows) error {
			var c engine.Column
			var base, identity, generated string
			if err := rows.Scan(&c.Name, &c.Type, &c.Base, &base, &c.Nullable, &c.Default, &identity, &generated, &c.Comment, &c.PrimaryKey); err != nil {
				return err
			}
			c.Binary = base == "bytea"
			if base == "bpchar" {
				c.Base = "bpchar"
			}
			switch {
			case identity == "a":
				c.Extra = "GENERATED ALWAYS AS IDENTITY"
			case identity == "d":
				c.Extra = "GENERATED BY DEFAULT AS IDENTITY"
			case generated != "" && c.Default != nil:
				c.Extra = "GENERATED ALWAYS AS (" + *c.Default + ")" + map[string]string{"s": " STORED", "v": " VIRTUAL"}[generated]
				c.Default = nil
			}
			c.ReadOnly = identity == "a" || generated != ""
			t.Columns = append(t.Columns, c)
			return nil
		})
	if err != nil {
		return nil, err
	}

	err = d.query(ctx, `SELECT x.relname::text, i.indisprimary, i.indisunique, COALESCE(pg_get_expr(i.indpred, i.indrelid), ''),
			i.indisvalid AND i.indimmediate AND i.indpred IS NULL AND i.indexprs IS NULL,
			(SELECT string_agg(COALESCE(a.attname::text, pg_get_indexdef(i.indexrelid, k.n::int, true)), chr(1) ORDER BY k.n)
				FROM unnest(i.indkey::int2[]) WITH ORDINALITY AS k(attnum, n)
				LEFT JOIN pg_catalog.pg_attribute a ON a.attrelid = i.indrelid AND a.attnum = k.attnum AND k.attnum <> 0
				WHERE k.n <= i.indnkeyatts)
		FROM pg_catalog.pg_index i JOIN pg_catalog.pg_class x ON x.oid = i.indexrelid
		WHERE i.indrelid = $1::bigint::oid ORDER BY NOT i.indisprimary, x.relname`, []any{oid},
		func(rows *sql.Rows) error {
			var i engine.Index
			var columns string
			if err := rows.Scan(&i.Name, &i.Primary, &i.Unique, &i.Where, &i.Identifies, &columns); err != nil {
				return err
			}
			i.Columns = strings.Split(columns, "\x01")
			t.Indexes = append(t.Indexes, i)
			return nil
		})
	if err != nil {
		return nil, err
	}

	names := func(relation, keys string) string {
		return `(SELECT string_agg(a.attname::text, chr(1) ORDER BY u.n) FROM unnest(` + keys + `) WITH ORDINALITY AS u(attnum, n)
			JOIN pg_catalog.pg_attribute a ON a.attrelid = ` + relation + ` AND a.attnum = u.attnum)`
	}
	action := func(column string) string {
		return `CASE ` + column + ` WHEN 'r' THEN 'RESTRICT' WHEN 'c' THEN 'CASCADE' WHEN 'n' THEN 'SET NULL' WHEN 'd' THEN 'SET DEFAULT' ELSE 'NO ACTION' END`
	}
	err = d.query(ctx, `SELECT k.conname::text, k.contype::text, pg_get_constraintdef(k.oid),
			COALESCE(`+names("k.conrelid", "k.conkey")+`, ''), COALESCE(n.nspname::text, ''), COALESCE(r.relname::text, ''),
			COALESCE(`+names("k.confrelid", "k.confkey")+`, ''), `+action("k.confupdtype")+`, `+action("k.confdeltype")+`
		FROM pg_catalog.pg_constraint k
		LEFT JOIN pg_catalog.pg_class r ON r.oid = k.confrelid
		LEFT JOIN pg_catalog.pg_namespace n ON n.oid = r.relnamespace
		WHERE k.conrelid = $1::bigint::oid AND k.contype IN ('f', 'c') ORDER BY k.conname`, []any{oid},
		func(rows *sql.Rows) error {
			var fk engine.ForeignKey
			var kind, definition, columns, refColumns string
			if err := rows.Scan(&fk.Name, &kind, &definition, &columns, &fk.RefSchema, &fk.RefTable, &refColumns, &fk.OnUpdate, &fk.OnDelete); err != nil {
				return err
			}
			if kind == "c" {
				t.Checks = append(t.Checks, engine.Check{Name: fk.Name, Definition: definition})
				return nil
			}
			fk.Columns, fk.RefColumns = strings.Split(columns, "\x01"), strings.Split(refColumns, "\x01")
			t.ForeignKeys = append(t.ForeignKeys, fk)
			return nil
		})
	if err != nil {
		return nil, err
	}
	t.SetKey()
	return t, nil
}

// DDL is put together from the catalog, because PostgreSQL has no function for tables.
func (d *database) DDL(ctx context.Context, ref engine.TableRef) (engine.DDL, error) {
	t, err := d.Table(ctx, ref)
	if err != nil {
		return engine.DDL{}, err
	}
	oid, _, err := d.find(ctx, ref)
	if err != nil {
		return engine.DDL{}, err
	}
	var q dialect
	name := q.Quote(ref.Schema) + "." + q.Quote(ref.Name)
	one := func(query string) (string, error) {
		values, err := d.Query.Strings(ctx, query, oid)
		return strings.Join(values, "\n"), err
	}

	var sqlText strings.Builder
	ddl := engine.DDL{}
	switch t.Kind {
	case engine.KindView, engine.KindMaterializedView:
		body, err := one(`SELECT pg_get_viewdef($1::bigint::oid, true)`)
		if err != nil {
			return ddl, err
		}
		fmt.Fprintf(&sqlText, "CREATE %s %s AS\n%s\n", map[string]string{engine.KindView: "VIEW", engine.KindMaterializedView: "MATERIALIZED VIEW"}[t.Kind], name, body)
	default:
		var lines []string
		for _, c := range t.Columns {
			line := q.Quote(c.Name) + " " + c.Type
			if c.Extra != "" {
				line += " " + c.Extra
			}
			if c.Default != nil {
				line += " DEFAULT " + *c.Default
			}
			if !c.Nullable {
				line += " NOT NULL"
			}
			lines = append(lines, line)
		}
		constraints, err := d.Query.Strings(ctx, `SELECT 'CONSTRAINT ' || quote_ident(conname) || ' ' || pg_get_constraintdef(oid, true)
			FROM pg_catalog.pg_constraint WHERE conrelid = $1::bigint::oid AND contype IN ('p', 'u', 'f', 'c', 'x')
			ORDER BY position(contype::text IN 'pucxf'), conname`, oid)
		if err != nil {
			return ddl, err
		}
		lines = append(lines, constraints...)
		partition, err := one(`SELECT COALESCE(' PARTITION BY ' || pg_get_partkeydef($1::bigint::oid), '')`)
		if err != nil {
			return ddl, err
		}
		fmt.Fprintf(&sqlText, "CREATE TABLE %s (\n    %s\n)%s;\n", name, strings.Join(lines, ",\n    "), partition)
		special, err := one(`SELECT 'x' FROM pg_catalog.pg_class WHERE oid = $1::bigint::oid AND (relispartition OR relkind IN ('p', 'f')
			OR reloptions IS NOT NULL OR relrowsecurity OR EXISTS (SELECT 1 FROM pg_catalog.pg_inherits WHERE inhrelid = $1::bigint::oid))`)
		if err != nil {
			return ddl, err
		}
		if ddl.Note = "Put together from the catalog. Triggers, permissions and column collations are not included."; special != "" {
			ddl.Note += " This table also uses partitions, inheritance, storage options, row security or a foreign server, which are not shown completely."
		}
	}
	// Indexes that belong to a constraint are created with it.
	indexes, err := one(`SELECT pg_get_indexdef(i.indexrelid) || ';' FROM pg_catalog.pg_index i WHERE i.indrelid = $1::bigint::oid
		AND NOT EXISTS (SELECT 1 FROM pg_catalog.pg_constraint k WHERE k.conindid = i.indexrelid AND k.contype IN ('p', 'u', 'x')) ORDER BY 1`)
	if err != nil {
		return ddl, err
	}
	if indexes != "" {
		sqlText.WriteString("\n" + indexes + "\n")
	}
	comments := ""
	if t.Comment != "" {
		kind := strings.ToUpper(strings.ReplaceAll(t.Kind, "_", " "))
		comments += fmt.Sprintf("COMMENT ON %s %s IS %s;\n", kind, name, literal(t.Comment))
	}
	for _, c := range t.Columns {
		if c.Comment != "" {
			comments += fmt.Sprintf("COMMENT ON COLUMN %s.%s IS %s;\n", name, q.Quote(c.Name), literal(c.Comment))
		}
	}
	if comments != "" {
		sqlText.WriteString("\n" + comments)
	}
	ddl.SQL = sqlText.String()
	return ddl, nil
}

func literal(s string) string {
	quoted := engine.QuoteWith("'", s)
	if strings.Contains(s, `\`) {
		return "E" + strings.ReplaceAll(quoted, `\`, `\\`)
	}
	return quoted
}

type dialect struct{}

func (dialect) Quote(name string) string { return engine.QuoteWith(`"`, name) }

func (dialect) Placeholder(n int) string { return fmt.Sprintf("$%d", n) }

func (q dialect) Raw(c engine.Column) string {
	name := "t." + q.Quote(c.Name)
	switch {
	case c.Binary:
		return name + "::bytea"
	case c.Base == "bpchar": // a cast to text would remove the trailing spaces
		return "CASE WHEN " + name + " IS NOT NULL THEN concat(" + name + ") END"
	}
	return name + "::text"
}

func (q dialect) Preview(c engine.Column) string {
	raw := "(" + q.Raw(c) + ")"
	length, kind := engine.MaxText+1, "text"
	if c.Binary {
		length, kind = engine.MaxBinary, "blob"
	}
	return fmt.Sprintf("substr(%s, 1, %d), octet_length(%s), '%s'", raw, length, raw, kind)
}

func (q dialect) Compare(c engine.Column, op, value string, arg func(any) string) (string, error) {
	name := "t." + q.Quote(c.Name)
	if op == engine.OpContains {
		return "strpos(lower(" + name + "::text), lower(" + arg(value) + "::text)) > 0", nil
	}
	// PostgreSQL reads the value itself and reports what does not fit the type.
	return name + " " + engine.Operators[op] + " CAST(" + arg(value) + "::text AS " + c.Base + ")", nil
}

// Assign leaves the type to PostgreSQL. A cast would shorten a value that is too long.
func (dialect) Assign(c engine.Column, v engine.Value, arg func(any) string) (string, error) {
	switch {
	case c.Binary:
		return arg(bytea(v.Data)), nil
	case v.Binary:
		return "", engine.Invalid("Column %q does not store bytes", c.Name)
	}
	return arg(v.Data), nil
}

func (dialect) Insert(names, values []string) string { return engine.Insert(names, values) }

func (q dialect) Identify(c engine.Column, key string, arg func(any) string) (string, error) {
	return "t." + q.Quote(c.Name) + " = " + arg(key), nil
}

// Same compares text, because some types, e.g. json, have no equality.
func (q dialect) Same(c engine.Column, v engine.Value, arg func(any) string) string {
	if c.Binary {
		return "t." + q.Quote(c.Name) + " = " + arg(bytea(v.Data))
	}
	return q.Raw(c) + " = " + arg(v.Data)
}

func (dialect) Literal(v any) string { return literal(fmt.Sprint(v)) }

func bytea(data string) string { return `\x` + hex.EncodeToString([]byte(data)) }

// Columns lists the column names of all tables and views.
func (d *database) Columns(ctx context.Context, schema string) (map[string][]string, error) {
	return d.Query.Names(ctx, `SELECT c.relname::text, a.attname::text FROM pg_catalog.pg_class c
		JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
		JOIN pg_catalog.pg_attribute a ON a.attrelid = c.oid AND a.attnum > 0 AND NOT a.attisdropped
		WHERE n.nspname = $1 AND c.relkind IN ('r', 'p', 'v', 'm', 'f') ORDER BY c.relname, a.attnum`, schema)
}

func (d *database) CreateDatabase(name string) (string, error) {
	return "CREATE DATABASE " + (dialect{}).Quote(name), engine.CheckNewName(name, len(name) > 63)
}

// IsReadOnly tells the tests whether sessions can write.
func (d *database) IsReadOnly() bool { return d.target.ReadOnly }
