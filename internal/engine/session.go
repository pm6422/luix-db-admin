package engine

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

const (
	maxResultBytes = 16 << 20
	maxNotices     = 100
)

// Statement is one statement of a script.
type Statement struct {
	SQL    string
	Line   int    // where it starts, from 1
	Verb   string // the first word, in upper case
	Writes bool   // changes rows
	Danger string // why it needs a confirmation; empty if it does not
}

// SessionOptions says what a session is for.
type SessionOptions struct {
	Schema  string
	MaxRows int
	// Edit prepares the session for Apply.
	Edit bool
}

// Session is a connection of its own, so that settings and transactions affect nothing else.
// A session of a read-only target cannot write. It is not safe for concurrent use.
type Session interface {
	// Run executes one statement. The session is unusable after ctx has ended.
	Run(ctx context.Context, statement Statement) (*Result, error)
	// Exec executes a statement of BuildChanges and returns the number of rows it matched.
	Exec(ctx context.Context, sql string, args ...any) (int64, error)
	// Stream passes all rows of one statement on, which cannot write. It calls begin once before.
	Stream(ctx context.Context, sql string, begin func([]ResultColumn) error, row func([]Value) error) error
	InTransaction(ctx context.Context) bool
	// Close rolls back an open transaction.
	Close() error
}

// Result is what a statement returned.
type Result struct {
	Sets     []ResultSet `json:"sets"`
	Affected *int64      `json:"affected"`
	Notices  []string    `json:"notices"`
}

// ResultColumn is a column of a result. Names may repeat.
type ResultColumn struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// ResultSet is the start of a result.
type ResultSet struct {
	Columns   []ResultColumn `json:"columns"`
	Rows      [][]Cell       `json:"rows"`
	Truncated bool           `json:"truncated"` // there are more rows

	limit, bytes int
}

// NewResultSet limits the number of rows.
func NewResultSet(columns []ResultColumn, limit int) *ResultSet {
	return &ResultSet{Columns: columns, Rows: [][]Cell{}, limit: limit}
}

// Full reports whether another row must be left out, and remembers that it was.
func (s *ResultSet) Full() bool {
	s.Truncated = s.Truncated || len(s.Rows) >= s.limit || s.bytes > maxResultBytes
	return s.Truncated
}

// Add appends a row.
func (s *ResultSet) Add(cells []Cell) {
	for _, c := range cells {
		s.bytes += len(c.Text)
	}
	s.Rows = append(s.Rows, cells)
}

// ValueCell builds a cell from a complete value.
func ValueCell(value any, binary bool) Cell {
	kind := ""
	if _, isText := value.(string); binary && !isText {
		kind = kindBinary
	}
	return newCell(value, nil, kind)
}

// AddNotice keeps a message of the database.
func (r *Result) AddNotice(message string) {
	if len(r.Notices) < maxNotices {
		r.Notices = append(r.Notices, message)
	}
}

// StatementError is an error message of the database.
type StatementError struct {
	Code    string `json:"code,omitempty"`
	Message string `json:"message"`
	Detail  string `json:"detail,omitempty"`
	Hint    string `json:"hint,omitempty"`
	Line    int    `json:"line,omitempty"` // in the statement, from 1
}

func (e *StatementError) Error() string {
	text := e.Message
	if e.Detail != "" {
		text += "\n" + e.Detail
	}
	if e.Hint != "" {
		text += "\nHint: " + e.Hint
	}
	return text
}

// LineAt returns the line of a character position, both from 1.
func LineAt(sql string, position int) int {
	line := 1
	for _, r := range sql {
		if position--; position <= 0 {
			break
		}
		if r == '\n' {
			line++
		}
	}
	return line
}

// ErrNoRows means that a statement returns nothing that could be exported.
var ErrNoRows = Invalid("This statement does not return rows")

// ErrConflict means that a row is no longer as the user saw it.
var ErrConflict = errors.New("the row has changed")

// Apply executes all changes or none.
func Apply(ctx context.Context, s Session, changes []BuiltChange) error {
	if _, err := s.Exec(ctx, "BEGIN"); err != nil {
		return err
	}
	for i, c := range changes { // closing the session rolls back
		n, err := s.Exec(ctx, c.SQL, c.Args...)
		if err != nil {
			return fmt.Errorf("change %d of %d: %w", i+1, len(changes), err)
		}
		if n != 1 {
			return ErrConflict
		}
	}
	_, err := s.Exec(ctx, "COMMIT")
	return err
}

// Value is NULL, a text as the database would write it, or bytes.
type Value struct {
	Null   bool
	Binary bool
	Data   string
}

// UnmarshalJSON reads null, a string, or {"hex": "00ff"}.
func (v *Value) UnmarshalJSON(data []byte) error {
	var bytes struct {
		Hex *string `json:"hex"`
	}
	switch {
	case string(data) == "null":
		*v = Value{Null: true}
		return nil
	case data[0] == '"':
		*v = Value{}
		return json.Unmarshal(data, &v.Data)
	}
	if err := json.Unmarshal(data, &bytes); err != nil {
		return err
	}
	if bytes.Hex == nil {
		return errors.New("unknown value")
	}
	decoded, err := hex.DecodeString(*bytes.Hex)
	*v = Value{Binary: true, Data: string(decoded)}
	return err
}

// Kinds of changes.
const (
	ChangeInsert = "insert"
	ChangeUpdate = "update"
	ChangeDelete = "delete"
)

// Change is a change of one row.
type Change struct {
	Kind string   `json:"kind"`
	Key  []string `json:"key"`
	// Old is what the user saw; the change fails if it is different by now.
	Old    map[string]Value `json:"old"`
	Values map[string]Value `json:"values"`
}

// BuiltChange is a change as SQL. Preview contains the values, for reading only.
type BuiltChange struct {
	SQL     string
	Args    []any
	Preview string
}

// EditProblem says why the rows of a table cannot be changed; empty if they can.
func (t *Table) EditProblem() string {
	switch {
	case t.Kind != KindTable:
		return "Only tables can be edited."
	case len(t.Key) == 0:
		return "Existing rows cannot be edited, because no primary key or unique index without NULL identifies them."
	}
	return ""
}

// BuildChanges writes the statements for changes of one table.
func (r *Reader) BuildChanges(ctx context.Context, ref TableRef, changes []Change) ([]BuiltChange, error) {
	t, err := r.Describe(ctx, ref)
	if err != nil {
		return nil, err
	}
	out := make([]BuiltChange, 0, len(changes))
	for _, c := range changes {
		if problem := t.EditProblem(); problem != "" && (t.Kind != KindTable || c.Kind != ChangeInsert) {
			return nil, Invalid("%s", problem)
		}
		b := &builder{dialect: r.Dialect}
		if err := r.change(b, t, ref, c, b.arg); err != nil {
			return nil, err
		}
		preview := &builder{dialect: r.Dialect}
		if err := r.change(preview, t, ref, c, r.Dialect.Literal); err != nil {
			return nil, err
		}
		out = append(out, BuiltChange{SQL: b.String(), Args: b.args, Preview: preview.String()})
	}
	return out, nil
}

func (r *Reader) change(b *builder, t *Table, ref TableRef, c Change, arg func(any) string) error {
	for _, values := range []map[string]Value{c.Values, c.Old} {
		for name := range values {
			if _, err := t.Column(name); err != nil {
				return err
			}
		}
	}
	var names, values []string
	for _, column := range t.Columns {
		value, ok := c.Values[column.Name]
		if !ok || c.Kind == ChangeDelete {
			continue
		}
		if column.ReadOnly {
			return Invalid("Column %q cannot be changed", column.Name)
		}
		expression := "NULL"
		if !value.Null {
			if !value.Binary && !utf8.ValidString(value.Data) {
				return Invalid("The value of %q is not valid text", column.Name)
			}
			var err error
			if expression, err = r.Dialect.Assign(column, value, arg); err != nil {
				return err
			}
		}
		names, values = append(names, r.Dialect.Quote(column.Name)), append(values, expression)
	}
	table := strings.TrimSuffix(strings.TrimPrefix(r.from(ref), " FROM "), " AS t")
	switch c.Kind {
	case ChangeInsert:
		b.WriteString("INSERT INTO " + table + " " + r.Dialect.Insert(names, values))
		return nil
	case ChangeUpdate:
		if len(names) == 0 {
			return Invalid("There is nothing to change")
		}
		b.WriteString("UPDATE " + table + " AS t SET ")
		for i := range names {
			b.WriteString(map[bool]string{true: "", false: ", "}[i == 0] + names[i] + " = " + values[i])
		}
	case ChangeDelete:
		b.WriteString("DELETE FROM " + table + " AS t")
	default:
		return Invalid("Unknown change %q", c.Kind)
	}

	if len(c.Key) != len(t.Key) {
		return Invalid("The row cannot be identified")
	}
	for i, column := range t.Key {
		condition, err := r.Dialect.Identify(column, c.Key[i], arg)
		if err != nil {
			return err
		}
		b.WriteString(map[bool]string{true: " WHERE ", false: " AND "}[i == 0] + condition)
	}
	for _, column := range t.Columns {
		old, ok := c.Old[column.Name]
		if !ok {
			continue
		}
		condition := "t." + r.Dialect.Quote(column.Name) + " IS NULL"
		if !old.Null {
			condition = r.Dialect.Same(column, old, arg)
		}
		b.WriteString(" AND " + condition)
	}
	return nil
}
