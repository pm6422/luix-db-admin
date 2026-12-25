package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/go-sql-driver/mysql"

	"github.com/pm6422/luix-db-admin/internal/engine"
)

type session struct {
	database *database
	db       *sql.DB
	conn     *sql.Conn
	id       int64
	maxRows  int
	broken   bool
}

func (d *database) OpenSession(ctx context.Context, options engine.SessionOptions) (engine.Session, error) {
	config, err := configure(d.target)
	if err != nil {
		return nil, err
	}
	config.DBName = options.Schema
	config.ClientFoundRows = options.Edit // count rows that already had the new value
	connector, err := mysql.NewConnector(config)
	if err != nil {
		return nil, err
	}
	s := &session{database: d, db: sql.OpenDB(connector), maxRows: options.MaxRows}
	if s.conn, err = s.db.Conn(ctx); err == nil {
		err = s.conn.QueryRowContext(ctx, "SELECT CONNECTION_ID()").Scan(&s.id)
	}
	setting := "sql_select_limit = DEFAULT"
	if options.MaxRows > 0 {
		setting = "sql_select_limit = " + strconv.Itoa(options.MaxRows+1) // the server stops by itself
	}
	if options.Edit {
		setting = "sql_mode = CONCAT_WS(',', NULLIF(@@sql_mode, ''), 'STRICT_ALL_TABLES')" // never shorten a value silently
	}
	if err == nil {
		_, err = s.conn.ExecContext(ctx, "SET SESSION "+setting)
	}
	if err != nil {
		_ = s.Close()
		return nil, err
	}
	return s, nil
}

func (s *session) do(ctx context.Context, f func() error) error {
	if s.broken {
		return errors.New("the connection was closed")
	}
	clean, err := s.database.stoppable(ctx, s.id, f)
	s.broken = !clean
	return translate(err)
}

func (s *session) exec(ctx context.Context, query string) error {
	_, err := s.conn.ExecContext(ctx, query)
	return err
}

var rowCounts = []string{"INSERT", "UPDATE", "DELETE", "REPLACE", "LOAD", "WITH"}

func (s *session) Run(ctx context.Context, statement engine.Statement) (*engine.Result, error) {
	result := &engine.Result{Sets: []engine.ResultSet{}, Notices: []string{}}
	err := s.do(ctx, func() error {
		if s.database.target.ReadOnly {
			if err := s.protect(ctx); err != nil {
				return err
			}
		}
		if err := s.read(ctx, statement.SQL, result); err != nil {
			if s.database.target.ReadOnly && ctx.Err() == nil {
				_ = s.exec(ctx, "ROLLBACK")
			}
			return err
		}
		if len(result.Sets) == 0 {
			var affected int64
			if err := s.conn.QueryRowContext(ctx, "SELECT ROW_COUNT()").Scan(&affected); err != nil {
				return err
			}
			if affected > 0 || affected == 0 && slices.Contains(rowCounts, statement.Verb) {
				result.Affected = &affected
			}
		}
		if s.database.target.ReadOnly {
			return s.exec(ctx, "ROLLBACK")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// protect starts a transaction in which the next statement cannot write. Only the setting of the
// session stops statements like DROP TABLE, which first end the transaction. It is repeated,
// because the statement before may have changed it.
func (s *session) protect(ctx context.Context) error {
	if err := s.exec(ctx, "SET SESSION TRANSACTION READ ONLY"); err != nil {
		return err
	}
	return s.exec(ctx, "START TRANSACTION READ ONLY")
}

func (s *session) Stream(ctx context.Context, query string, begin func([]engine.ResultColumn) error, row func([]engine.Value) error) error {
	return s.do(ctx, func() error {
		if err := s.exec(ctx, "SET SESSION sql_select_limit = DEFAULT"); err != nil {
			return err
		}
		if err := s.protect(ctx); err != nil {
			return err
		}
		rows, err := s.conn.QueryContext(ctx, query)
		if err != nil {
			return err
		}
		defer rows.Close()
		columns, binary, err := describe(rows)
		if err != nil {
			return err
		}
		if len(columns) == 0 {
			return engine.ErrNoRows
		}
		if err := begin(columns); err != nil {
			return err
		}
		raw := make([]any, len(columns))
		targets := make([]any, len(columns))
		for i := range raw {
			targets[i] = &raw[i]
		}
		values := make([]engine.Value, len(columns))
		for rows.Next() {
			if err := rows.Scan(targets...); err != nil {
				return err
			}
			for i, v := range raw {
				values[i] = engine.NewValue(number(v), binary[i])
			}
			if err := row(values); err != nil {
				return err
			}
		}
		return rows.Err()
	})
}

func describe(rows *sql.Rows) (columns []engine.ResultColumn, binary []bool, err error) {
	types, err := rows.ColumnTypes()
	if err != nil {
		return nil, nil, err
	}
	columns, binary = make([]engine.ResultColumn, len(types)), make([]bool, len(types))
	for i, t := range types {
		kind := t.DatabaseTypeName()
		columns[i] = engine.ResultColumn{Name: t.Name(), Type: strings.ToLower(kind)}
		binary[i] = strings.HasSuffix(kind, "BLOB") || strings.HasSuffix(kind, "BINARY") || kind == "BIT" || kind == "GEOMETRY"
	}
	return columns, binary, nil
}

func (s *session) read(ctx context.Context, query string, result *engine.Result) error {
	rows, err := s.conn.QueryContext(ctx, query)
	if err != nil {
		return err
	}
	defer rows.Close()
	for { // a procedure can return several results
		columns, binary, err := describe(rows)
		if err != nil {
			return err
		}
		if len(columns) > 0 {
			set := engine.NewResultSet(columns, s.maxRows)
			values := make([]any, len(columns))
			targets := make([]any, len(columns))
			for i := range values {
				targets[i] = &values[i]
			}
			for rows.Next() {
				if set.Full() {
					continue // the rest has to be read before the next statement
				}
				if err := rows.Scan(targets...); err != nil {
					return err
				}
				cells := make([]engine.Cell, len(values))
				for i, value := range values {
					cells[i] = engine.ValueCell(number(value), binary[i])
				}
				set.Add(cells)
			}
			result.Sets = append(result.Sets, *set)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if !rows.NextResultSet() {
			return rows.Err()
		}
	}
}

// number writes floating-point numbers, which the driver has parsed, like MySQL.
func number(value any) any {
	text := ""
	switch v := value.(type) {
	case float32:
		text = strconv.FormatFloat(float64(v), 'g', -1, 32)
	case float64:
		text = strconv.FormatFloat(v, 'g', -1, 64)
	default:
		return value
	}
	return strings.Replace(strings.Replace(text, "e+", "e", 1), "e-0", "e-", 1)
}

func (s *session) Exec(ctx context.Context, query string, args ...any) (int64, error) {
	if s.database.target.ReadOnly {
		return 0, engine.Invalid("This connection is read-only")
	}
	var affected int64
	err := s.do(ctx, func() error {
		result, err := s.conn.ExecContext(ctx, query, args...)
		if err == nil {
			affected, err = result.RowsAffected()
		}
		return err
	})
	return affected, err
}

const transactionInProgress = 1568

// InTransaction tries something that MySQL refuses in a transaction; there is no function to ask.
func (s *session) InTransaction(ctx context.Context) bool {
	if s.broken {
		return false
	}
	var failure *mysql.MySQLError
	return errors.As(s.exec(ctx, "SET TRANSACTION ISOLATION LEVEL REPEATABLE READ"), &failure) && failure.Number == transactionInProgress
}

func (s *session) Close() error {
	if s.conn != nil {
		_ = s.conn.Close()
	}
	return s.db.Close() // the server rolls back
}

var atLine = regexp.MustCompile(` at line (\d+)$`)

func translate(err error) error {
	var failure *mysql.MySQLError
	if !errors.As(err, &failure) {
		return err
	}
	out := &engine.StatementError{Code: fmt.Sprintf("%d (%s)", failure.Number, failure.SQLState[:]), Message: failure.Message}
	if m := atLine.FindStringSubmatch(failure.Message); m != nil {
		out.Line, _ = strconv.Atoi(m[1])
	}
	return out
}
