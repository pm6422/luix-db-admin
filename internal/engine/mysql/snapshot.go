package mysql

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/go-sql-driver/mysql"

	"github.com/pm6422/luix-db-admin/internal/engine"
)

type snapshot struct {
	*database
	own *sql.DB
}

func (d *database) OpenSnapshot(ctx context.Context, schema string, forSQL bool) (engine.Snapshot, error) {
	config, err := configure(d.target)
	if err != nil {
		return nil, err
	}
	config.DBName = schema // names inside it are then written without it
	connector, err := mysql.NewConnector(config)
	if err != nil {
		return nil, err
	}
	own := sql.OpenDB(connector)
	copied := &database{db: own, killer: d.killer, target: d.target}
	copied.Reader = engine.Reader{Dialect: dialect{}, Describe: copied.Table, Query: copied.query, Unqualified: true}
	if copied.conn, err = own.Conn(ctx); err == nil {
		err = copied.conn.QueryRowContext(ctx, "SELECT CONNECTION_ID()").Scan(&copied.id)
	}
	statements := []string{
		"SET SESSION sql_select_limit = DEFAULT",
		"SET SESSION TRANSACTION ISOLATION LEVEL REPEATABLE READ",
		"SET SESSION TRANSACTION READ ONLY",
	}
	if forSQL {
		statements = append(statements, "SET SESSION time_zone = '+00:00'", "SET SESSION sql_mode = ''", "SET SESSION sql_quote_show_create = 1")
	}
	for _, statement := range append(statements, "START TRANSACTION WITH CONSISTENT SNAPSHOT, READ ONLY") {
		if err == nil {
			_, err = copied.conn.ExecContext(ctx, statement)
		}
	}
	if err != nil {
		_ = own.Close()
		return nil, err
	}
	return &snapshot{database: copied, own: own}, nil
}

func (s *snapshot) Close() error { return errors.Join(s.conn.Close(), s.own.Close()) }

const noAutoValue = "SET sql_mode = 'NO_AUTO_VALUE_ON_ZERO'"

func (s *snapshot) Dump(ctx context.Context, schema, only string) (*engine.Dump, error) {
	d := &engine.Dump{
		Settings: []string{
			"SET NAMES utf8mb4",
			"SET @old_time_zone = @@time_zone, @old_sql_mode = @@sql_mode, @old_foreign_key_checks = @@foreign_key_checks, @old_unique_checks = @@unique_checks",
			"SET time_zone = '+00:00', foreign_key_checks = 0, unique_checks = 0",
			noAutoValue, // also without strict mode, which refuses dates like 0000-00-00
		},
		End:   []string{"SET time_zone = @old_time_zone, sql_mode = @old_sql_mode, foreign_key_checks = @old_foreign_key_checks, unique_checks = @old_unique_checks"},
		Notes: []string{"Users and permissions are not included. Views and routines will belong to the user who runs this script."},
	}
	var q dialect
	kinds := map[string]string{}
	names := []string{}
	objects, err := s.Objects(ctx, schema)
	if err != nil {
		return nil, err
	}
	for _, o := range objects {
		if only == "" || o.Name == only {
			kinds[o.Name] = o.Kind
			names = append(names, o.Name)
		}
	}
	if only != "" && len(names) == 0 {
		return nil, engine.ErrNotFound
	}

	var views []string
	for _, name := range names {
		if kinds[name] == engine.KindView {
			views = append(views, name)
			continue
		}
		_, statement, err := s.create(ctx, "TABLE", name)
		if err != nil {
			return nil, err
		}
		d.Before = append(d.Before, statement)
		d.Tables = append(d.Tables, engine.StreamQuery{Table: engine.TableRef{Schema: schema, Name: name}})
	}
	// Routines and triggers run with the mode that was set when they were created.
	program := func(kind, name string) error {
		mode, statement, err := s.create(ctx, kind, name)
		if err != nil {
			return err
		}
		if statement == "" {
			d.Notes = append(d.Notes, "The definition of the "+strings.ToLower(kind)+" "+name+" is not visible to this user, so it is left out.")
			return nil
		}
		d.After = append(d.After, "SET sql_mode = "+q.Literal(mode), statement)
		return nil
	}
	lists := []struct{ kind, query string }{
		{"FUNCTION", "SELECT ROUTINE_NAME FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA = ? AND ROUTINE_TYPE = 'FUNCTION' ORDER BY 1"},
		{"PROCEDURE", "SELECT ROUTINE_NAME FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA = ? AND ROUTINE_TYPE = 'PROCEDURE' ORDER BY 1"},
		{"VIEW", ""},
		{"TRIGGER", "SELECT TRIGGER_NAME FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA = ? ORDER BY EVENT_OBJECT_TABLE, ACTION_ORDER, 1"},
		{"EVENT", "SELECT EVENT_NAME FROM information_schema.EVENTS WHERE EVENT_SCHEMA = ? ORDER BY 1"},
	}
	for _, list := range lists {
		if list.kind == "VIEW" {
			needs, err := s.Query.Names(ctx, `SELECT VIEW_NAME, TABLE_NAME FROM information_schema.VIEW_TABLE_USAGE
				WHERE VIEW_SCHEMA = ? AND TABLE_SCHEMA = VIEW_SCHEMA`, schema)
			if err != nil {
				return nil, err
			}
			for _, name := range engine.Sorted(views, needs) {
				_, statement, err := s.create(ctx, "VIEW", name)
				if err != nil {
					return nil, err
				}
				d.After = append(d.After, statement)
			}
			continue
		}
		query, args := list.query, []any{schema}
		if only != "" {
			if list.kind != "TRIGGER" {
				continue
			}
			query, args = strings.Replace(query, " ORDER", " AND EVENT_OBJECT_TABLE = ? ORDER", 1), append(args, only)
		}
		found, err := s.Query.Strings(ctx, query, args...)
		if err != nil {
			return nil, err
		}
		for _, name := range found {
			if err := program(list.kind, name); err != nil {
				return nil, err
			}
		}
		if len(found) > 0 {
			d.After = append(d.After, noAutoValue)
		}
	}
	return d, nil
}

// Without the user, whom another server may not have, and whom only some users may name.
var definer = regexp.MustCompile("^(CREATE (?:ALGORITHM=\\w+ )?)DEFINER=(?:`(?:[^`]|``)*`@`(?:[^`]|``)*`|\\S+) ")

// create returns the statement for an object, and the SQL mode for those that have one.
func (s *snapshot) create(ctx context.Context, kind, name string) (mode, statement string, err error) {
	err = s.query(ctx, "SHOW CREATE "+kind+" "+dialect{}.Quote(name), nil, func(rows *sql.Rows) error {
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
		if i := slices.Index(columns, "sql_mode"); i >= 0 {
			mode = string(values[i])
		}
		if i := slices.IndexFunc(columns, func(c string) bool {
			return strings.HasPrefix(c, "Create ") || c == "SQL Original Statement"
		}); i >= 0 {
			statement = definer.ReplaceAllString(string(values[i]), "$1")
		}
		return nil
	})
	return mode, statement, err
}
