package engine

import (
	"context"
	"database/sql"
	"strings"
)

// Snapshot reads everything as it was at one moment, on a read-only connection of its own.
type Snapshot interface {
	Version(ctx context.Context) (string, error)
	// Stream passes all rows of a table to row. Before that, it calls begin once.
	Stream(ctx context.Context, q StreamQuery, begin func(StreamStart) error, row func([]Value) error) error
	// Dump returns the statements that create a schema, or one table or view of it.
	Dump(ctx context.Context, schema, only string) (*Dump, error)
	Close() error
}

// StreamQuery asks for all rows of a table.
type StreamQuery struct {
	Table   TableRef
	Filters []Filter
	Sort    []Sort
	Ordered bool // by the key after Sort, like the pages of ReadRows
	// SQL asks for literals that restore exactly the same values, without computed columns.
	SQL bool
	// Own leaves out the rows of partitions and inheriting tables.
	Own bool
}

// StreamStart describes the rows that follow.
type StreamStart struct {
	Columns []Column
	Insert  string // for SQL: the statement up to the values
}

// Dump is a list of statements in the order in which they have to run.
type Dump struct {
	Settings  []string
	Before    []string      // creates what the rows need
	Tables    []StreamQuery // the rows
	Sequences []string      // the state of counters, belongs to the rows
	After     []string      // creates what would slow down or refuse the rows
	End       []string
	Notes     []string // what is left out
}

// identityAlways is Column.Extra of a column that refuses values without OVERRIDING SYSTEM VALUE.
const identityAlways = "GENERATED ALWAYS AS IDENTITY"

// Stream implements Snapshot.
func (r *Reader) Stream(ctx context.Context, q StreamQuery, begin func(StreamStart) error, row func([]Value) error) error {
	t, err := r.Describe(ctx, q.Table)
	if err != nil {
		return err
	}
	start := StreamStart{}
	var names, expressions []string
	overriding := ""
	for _, c := range t.Columns {
		if q.SQL && c.Computed {
			continue
		}
		start.Columns = append(start.Columns, c)
		names = append(names, r.Dialect.Quote(c.Name))
		if q.SQL {
			expressions = append(expressions, r.Dialect.Exact(c))
		} else {
			expressions = append(expressions, r.Dialect.Raw(c))
		}
		if c.Extra == identityAlways {
			overriding = " OVERRIDING SYSTEM VALUE"
		}
	}
	from := r.from(q.Table)
	if q.SQL {
		target := q.Table
		if r.Unqualified {
			target.Schema = ""
		}
		name := strings.TrimSuffix(strings.TrimPrefix(r.from(target), " FROM "), " AS t")
		start.Insert = "INSERT INTO " + name + " (" + strings.Join(names, ", ") + ")" + overriding + " VALUES"
	}
	if err := begin(start); err != nil || len(names) == 0 {
		return err
	}
	if q.Own {
		from = strings.Replace(from, " FROM ", " FROM ONLY ", 1)
	}
	b := &builder{dialect: r.Dialect}
	b.WriteString("SELECT " + strings.Join(expressions, ", ") + from)
	if err := r.where(b, t, q.Filters); err != nil {
		return err
	}
	key := t.Key
	if !q.Ordered {
		key = nil
	}
	if err := r.order(b, t, q.Sort, key); err != nil {
		return err
	}

	raw := make([]any, len(names))
	targets := make([]any, len(names))
	for i := range raw {
		targets[i] = &raw[i]
	}
	values := make([]Value, len(names))
	return r.Query(ctx, b.String(), b.args, func(rows *sql.Rows) error {
		if err := rows.Scan(targets...); err != nil {
			return err
		}
		for i, v := range raw {
			switch {
			case q.SQL && v == nil:
				values[i] = Value{Null: true, Data: "NULL"}
			case q.SQL:
				values[i] = Value{Data: r.Dialect.Write(start.Columns[i], v)}
			default:
				values[i] = NewValue(v, r.Dialect.IsBinary(start.Columns[i], v))
			}
		}
		return row(values)
	})
}

// NewValue keeps a value of a driver as text or bytes.
func NewValue(v any, binary bool) Value {
	return Value{Null: v == nil, Binary: binary && v != nil, Data: toText(v)}
}

// Sorted puts names after the names they depend on, and otherwise keeps their order.
func Sorted(names []string, needs map[string][]string) []string {
	known := map[string]bool{}
	for _, name := range names {
		known[name] = true
	}
	out := make([]string, 0, len(names))
	var visit func(string)
	visit = func(name string) {
		if !known[name] {
			return
		}
		known[name] = false
		for _, other := range needs[name] {
			visit(other)
		}
		out = append(out, name)
	}
	for _, name := range names {
		visit(name)
	}
	return out
}
