package sqlite

import (
	"context"
	"database/sql"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pm6422/luix-db-admin/internal/engine"
)

type session struct {
	db       *sql.DB
	conn     *sql.Conn
	readOnly bool
	maxRows  int
}

func (d *database) OpenSession(ctx context.Context, options engine.SessionOptions) (engine.Session, error) {
	db, err := connect(d.target, "foreign_keys(1)") // off by default, which would allow orphaned rows
	if err != nil {
		return nil, err
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	return &session{db: db, conn: conn, readOnly: d.target.ReadOnly, maxRows: options.MaxRows}, nil
}

func (s *session) Run(ctx context.Context, statement engine.Statement) (*engine.Result, error) {
	result := &engine.Result{Sets: []engine.ResultSet{}, Notices: []string{}}
	set, dates, err := s.read(ctx, statement.SQL, nil)
	if err != nil {
		return nil, translate(ctx, err)
	}
	if dates && !statement.Writes && slices.Contains([]string{"SELECT", "VALUES", "WITH"}, statement.Verb) {
		if set, _, err = s.read(ctx, undated(statement.SQL, len(set.Columns)), set.Columns); err != nil {
			return nil, translate(ctx, err)
		}
	}
	if dates && statement.Writes {
		result.AddNotice("Dates and times of RETURNING are shown in a uniform format, not as they are stored.")
	}
	if set != nil {
		result.Sets = append(result.Sets, *set)
	}
	if statement.Writes || statement.Verb == "REPLACE" {
		var affected int64
		if err := s.conn.QueryRowContext(ctx, "SELECT changes()").Scan(&affected); err != nil {
			return nil, translate(ctx, err)
		}
		result.Affected = &affected
	}
	return result, nil
}

// undated wraps a query, because the driver turns text in date columns into times. It leaves the
// results of expressions alone.
func undated(query string, columns int) string {
	names, values := make([]string, columns), make([]string, columns)
	for i := range columns {
		names[i] = "c" + strconv.Itoa(i)
		values[i] = "+c" + strconv.Itoa(i)
	}
	return "WITH _q(" + strings.Join(names, ", ") + ") AS (" + query + "\n) SELECT " + strings.Join(values, ", ") + " FROM _q"
}

// read runs a query. It stops early when there are date columns, unless the columns are given.
func (s *session) read(ctx context.Context, query string, columns []engine.ResultColumn) (set *engine.ResultSet, dates bool, err error) {
	rows, err := s.conn.QueryContext(ctx, query)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	types, err := rows.ColumnTypes()
	if err != nil {
		return nil, false, err
	}
	if columns == nil {
		for _, t := range types {
			kind := t.DatabaseTypeName()
			dates = dates || slices.Contains([]string{"DATE", "DATETIME", "TIMESTAMP"}, strings.ToUpper(kind))
			columns = append(columns, engine.ResultColumn{Name: t.Name(), Type: kind})
		}
	}
	if len(types) > 0 {
		set = engine.NewResultSet(columns, s.maxRows)
	}
	values := make([]any, len(types))
	targets := make([]any, len(types))
	for i := range values {
		targets[i] = &values[i]
	}
	for rows.Next() {
		if set == nil || set.Full() {
			break // SQLite has already changed all rows when it returns the first one
		}
		if err := rows.Scan(targets...); err != nil {
			return nil, false, err
		}
		cells := make([]engine.Cell, len(values))
		for i, value := range values {
			if t, ok := value.(time.Time); ok {
				value = t.Format("2006-01-02 15:04:05.999999999Z07:00")
			}
			_, binary := value.([]byte)
			cells[i] = engine.ValueCell(value, binary)
		}
		set.Add(cells)
	}
	return set, dates, rows.Err()
}

func (s *session) Stream(ctx context.Context, query string, begin func([]engine.ResultColumn) error, row func([]engine.Value) error) error {
	if !s.readOnly {
		return engine.Invalid("Only a read-only session can stream")
	}
	set, dates, err := s.read(ctx, query, nil) // only for the columns and the first rows
	if err != nil {
		return translate(ctx, err)
	}
	if set == nil {
		return engine.ErrNoRows
	}
	if dates {
		query = undated(query, len(set.Columns))
	}
	if err := begin(set.Columns); err != nil {
		return err
	}
	rows, err := s.conn.QueryContext(ctx, query)
	if err != nil {
		return translate(ctx, err)
	}
	defer rows.Close()
	raw := make([]any, len(set.Columns))
	targets := make([]any, len(raw))
	for i := range raw {
		targets[i] = &raw[i]
	}
	values := make([]engine.Value, len(raw))
	for rows.Next() {
		if err := rows.Scan(targets...); err != nil {
			return translate(ctx, err)
		}
		for i, v := range raw {
			_, binary := v.([]byte)
			values[i] = engine.NewValue(v, binary)
		}
		if err := row(values); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return translate(ctx, err)
	}
	return nil
}

func (s *session) Exec(ctx context.Context, query string, args ...any) (int64, error) {
	if s.readOnly {
		return 0, engine.Invalid("This connection is read-only")
	}
	result, err := s.conn.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, translate(ctx, err)
	}
	return result.RowsAffected()
}

func (s *session) InTransaction(ctx context.Context) bool {
	if _, err := s.conn.ExecContext(ctx, "BEGIN"); err != nil {
		return strings.Contains(err.Error(), "within a transaction")
	}
	_, _ = s.conn.ExecContext(ctx, "ROLLBACK")
	return false
}

func (s *session) Close() error {
	_ = s.conn.Close()
	return s.db.Close() // rolls back
}

func translate(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return &engine.StatementError{Message: err.Error()}
}
