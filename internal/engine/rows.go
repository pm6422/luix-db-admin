package engine

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	// MaxText is the number of characters of a text that a row contains; the rest is loaded on demand.
	MaxText = 10_000
	// MaxBinary is the number of bytes of a binary value that a row contains.
	MaxBinary = 64
	// MaxCell is the largest value that can be loaded on demand, because it is held in memory.
	MaxCell = 64 << 20

	kindBinary = "blob"
	// KindCut marks a text that may end early for another reason than its length.
	KindCut = "cut"
)

// Filter operators.
const (
	OpEqual        = "eq"
	OpNotEqual     = "ne"
	OpLess         = "lt"
	OpLessEqual    = "le"
	OpGreater      = "gt"
	OpGreaterEqual = "ge"
	OpContains     = "contains" // ignores case
	OpNull         = "null"
	OpNotNull      = "not_null"
)

// Operators maps the comparing operators to SQL.
var Operators = map[string]string{
	OpEqual: "=", OpNotEqual: "<>", OpLess: "<", OpLessEqual: "<=", OpGreater: ">", OpGreaterEqual: ">=",
}

// Filter is one condition; all conditions of a query must hold.
type Filter struct {
	Column string `json:"column"`
	Op     string `json:"op"`
	Value  string `json:"value"`
}

// Sort orders by one column.
type Sort struct {
	Column string `json:"column"`
	Desc   bool   `json:"desc"`
}

// RowQuery asks for one page of rows.
type RowQuery struct {
	Table   TableRef `json:"table"`
	Filters []Filter `json:"filters"`
	Sort    []Sort   `json:"sort"`
	Limit   int      `json:"limit"`
	Offset  int      `json:"offset"`
}

// RowSet is one page of rows.
type RowSet struct {
	Columns []Column `json:"columns"`
	Rows    []Row    `json:"rows"`
	HasMore bool     `json:"hasMore"`
	// Ordered is false when nothing gives the rows a fixed order, so pages may overlap.
	Ordered bool `json:"ordered"`
	// EditProblem says why rows cannot be changed. New rows only need a table.
	EditProblem string `json:"editProblem"`
	Insertable  bool   `json:"insertable"`
}

// Row is a row with the values that identify it. Key is nil when the row cannot be identified.
type Row struct {
	Key   []string `json:"key"`
	Cells []Cell   `json:"cells"`
}

// CellQuery asks for one complete value.
type CellQuery struct {
	Table  TableRef `json:"table"`
	Column string   `json:"column"`
	Key    []string `json:"key"`
}

// FullCell is a complete value.
type FullCell struct {
	Data   []byte
	Binary bool
	Null   bool
}

// Cell is a value as the database wrote it. Numbers stay text, because JavaScript would round them.
type Cell struct {
	Null      bool
	Binary    bool
	Truncated bool
	Text      string // for binary values: the first bytes in hexadecimal
	Size      int64  // in bytes, of the complete value
}

// MarshalJSON writes null, a string, or an object for values that are incomplete or binary.
func (c Cell) MarshalJSON() ([]byte, error) {
	switch {
	case c.Null:
		return []byte("null"), nil
	case c.Binary:
		return json.Marshal(map[string]any{"kind": "binary", "size": c.Size, "hex": c.Text})
	case c.Truncated:
		return json.Marshal(map[string]any{"kind": "truncated", "size": c.Size, "text": c.Text})
	}
	return json.Marshal(c.Text)
}

// Dialect writes the parts of a query that differ between databases. The table is named t.
type Dialect interface {
	Quote(name string) string
	// Raw is an expression for the complete value, which the driver must not convert.
	Raw(c Column) string
	// Preview is three expressions: the start of the value, its size in bytes, and "blob" if it is binary.
	Preview(c Column) string
	// Compare is a condition. It passes every value to arg, which returns the placeholder.
	Compare(c Column, op, value string, arg func(any) string) (string, error)
	// Assign is the expression for a new value. Values that are not NULL are passed to arg.
	Assign(c Column, v Value, arg func(any) string) (string, error)
	// Insert is the part after the table name. Both lists may be empty.
	Insert(names, values []string) string
	// Identify is a condition for one column of the key.
	Identify(c Column, key string, arg func(any) string) (string, error)
	// Same is true if the column still has exactly the value that was shown.
	Same(c Column, v Value, arg func(any) string) string
	// Exact is like Raw, but Write can restore the value from it without any loss.
	Exact(c Column) string
	// Write is the literal for a value of Exact that is not NULL.
	Write(c Column, v any) string
	// IsBinary tells whether a value of Raw is bytes instead of text.
	IsBinary(c Column, v any) bool
	// Literal writes an argument, for reading only.
	Literal(v any) string
	// Placeholder is the n-th placeholder, starting with 1.
	Placeholder(n int) string
}

// Reader reads rows for all databases.
type Reader struct {
	Dialect  Dialect
	Describe func(ctx context.Context, ref TableRef) (*Table, error)
	Query    QueryFunc
	// Unqualified leaves the schema out of INSERT statements, so that they work in any database.
	Unqualified bool
}

// builder collects a query and its arguments.
type builder struct {
	strings.Builder
	dialect Dialect
	args    []any
}

func (b *builder) arg(v any) string {
	b.args = append(b.args, v)
	return b.dialect.Placeholder(len(b.args))
}

func (r *Reader) from(ref TableRef) string {
	name := r.Dialect.Quote(ref.Name)
	if ref.Schema != "" {
		name = r.Dialect.Quote(ref.Schema) + "." + name
	}
	return " FROM " + name + " AS t"
}

func (r *Reader) where(b *builder, t *Table, filters []Filter) error {
	for i, f := range filters {
		column, err := t.Column(f.Column)
		if err != nil {
			return err
		}
		b.WriteString(map[bool]string{true: " WHERE ", false: " AND "}[i == 0])
		if err := r.condition(b, column, f.Op, f.Value); err != nil {
			return err
		}
	}
	return nil
}

func (r *Reader) condition(b *builder, c Column, op, value string) error {
	switch op {
	case OpNull:
		b.WriteString("t." + r.Dialect.Quote(c.Name) + " IS NULL")
		return nil
	case OpNotNull:
		b.WriteString("t." + r.Dialect.Quote(c.Name) + " IS NOT NULL")
		return nil
	}
	if op != OpContains && Operators[op] == "" {
		return Invalid("Unknown operator %q", op)
	}
	condition, err := r.Dialect.Compare(c, op, value, b.arg)
	if err != nil {
		return err
	}
	b.WriteString(condition)
	return nil
}

// order puts the key last, so that rows with equal values keep their place between pages.
func (r *Reader) order(b *builder, t *Table, sorts []Sort, key []Column) error {
	var order []string
	sorted := map[string]bool{}
	for _, s := range sorts {
		if _, err := t.Column(s.Column); err != nil {
			return err
		}
		if !sorted[s.Column] {
			sorted[s.Column] = true
			order = append(order, "t."+r.Dialect.Quote(s.Column)+map[bool]string{true: " DESC", false: ""}[s.Desc])
		}
	}
	for _, c := range key {
		if !sorted[c.Name] {
			order = append(order, "t."+r.Dialect.Quote(c.Name))
		}
	}
	if len(order) > 0 {
		b.WriteString(" ORDER BY " + strings.Join(order, ", "))
	}
	return nil
}

// ReadRows reads one page.
func (r *Reader) ReadRows(ctx context.Context, q RowQuery) (*RowSet, error) {
	t, err := r.Describe(ctx, q.Table)
	if err != nil {
		return nil, err
	}
	if len(t.Columns) == 0 { // PostgreSQL allows it
		return &RowSet{Columns: []Column{}, Rows: []Row{}, Ordered: true}, nil
	}
	selected := append(append([]Column{}, t.Key...), t.Columns...)
	b := &builder{dialect: r.Dialect}
	for i, c := range selected {
		b.WriteString(map[bool]string{true: "SELECT ", false: ", "}[i == 0])
		b.WriteString(r.Dialect.Preview(c))
	}
	b.WriteString(r.from(q.Table))
	if err := r.where(b, t, q.Filters); err != nil {
		return nil, err
	}

	if err := r.order(b, t, q.Sort, t.Key); err != nil {
		return nil, err
	}
	fmt.Fprintf(b, " LIMIT %d OFFSET %d", q.Limit+1, q.Offset) // one more shows whether there is a next page

	set := &RowSet{Columns: t.Columns, Rows: []Row{}, Ordered: len(t.Key) > 0, EditProblem: t.EditProblem(), Insertable: t.Kind == KindTable}
	values := make([]any, 3*len(selected))
	targets := make([]any, len(values))
	for i := range values {
		targets[i] = &values[i]
	}
	err = r.Query(ctx, b.String(), b.args, func(rows *sql.Rows) error {
		if len(set.Rows) == q.Limit {
			set.HasMore = true
			return nil
		}
		if err := rows.Scan(targets...); err != nil {
			return err
		}
		cells := make([]Cell, len(selected))
		for i := range cells {
			cells[i] = newCell(values[3*i], values[3*i+1], values[3*i+2])
		}
		set.Rows = append(set.Rows, Row{Key: rowKey(cells[:len(t.Key)]), Cells: cells[len(t.Key):]})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return set, nil
}

// CountRows counts exactly, which can take long for a large table.
func (r *Reader) CountRows(ctx context.Context, ref TableRef, filters []Filter) (int64, error) {
	t, err := r.Describe(ctx, ref)
	if err != nil {
		return 0, err
	}
	b := &builder{dialect: r.Dialect}
	b.WriteString("SELECT COUNT(*)" + r.from(ref))
	if err := r.where(b, t, filters); err != nil {
		return 0, err
	}
	var count int64
	err = r.Query(ctx, b.String(), b.args, func(rows *sql.Rows) error { return rows.Scan(&count) })
	return count, err
}

// ReadCell reads one complete value.
func (r *Reader) ReadCell(ctx context.Context, q CellQuery) (*FullCell, error) {
	t, err := r.Describe(ctx, q.Table)
	if err != nil {
		return nil, err
	}
	column, err := t.Column(q.Column)
	if err != nil {
		return nil, err
	}
	if len(t.Key) == 0 || len(q.Key) != len(t.Key) {
		return nil, Invalid("The row cannot be identified")
	}
	read := func(expression string, targets ...any) error {
		b := &builder{dialect: r.Dialect}
		b.WriteString("SELECT " + expression + r.from(q.Table))
		for i, c := range t.Key {
			b.WriteString(map[bool]string{true: " WHERE ", false: " AND "}[i == 0])
			if err := r.condition(b, c, OpEqual, q.Key[i]); err != nil {
				return err
			}
		}
		b.WriteString(" LIMIT 2")
		found := 0
		err := r.Query(ctx, b.String(), b.args, func(rows *sql.Rows) error {
			found++
			return rows.Scan(targets...)
		})
		switch {
		case err != nil:
			return err
		case found == 0:
			return ErrNotFound
		case found > 1:
			return Invalid("The row cannot be identified")
		}
		return nil
	}

	var start, size, kind, value any
	if err := read(r.Dialect.Preview(column), &start, &size, &kind); err != nil { // the size first
		return nil, err
	}
	cell := newCell(start, size, kind)
	if cell.Null {
		return &FullCell{Null: true}, nil
	}
	if cell.Size > MaxCell {
		return nil, Invalid("The value is larger than %d MB", MaxCell>>20)
	}
	if err := read(r.Dialect.Raw(column), &value); err != nil {
		return nil, err
	}
	data := toText(value)
	return &FullCell{Data: []byte(data), Binary: toText(kind) == kindBinary || !utf8.ValidString(data), Null: value == nil}, nil
}

// newCell builds a cell from the expressions of Dialect.Preview.
func newCell(value, size, kind any) Cell {
	if value == nil {
		return Cell{Null: true}
	}
	text := toText(value)
	cell := Cell{Size: int64(len(text))}
	if n, err := strconv.ParseInt(toText(size), 10, 64); err == nil {
		cell.Size = n
	}
	if toText(kind) == kindBinary || !utf8.ValidString(text) { // JSON cannot carry other bytes unchanged
		cell.Binary = true
		cell.Text = hex.EncodeToString([]byte(text[:min(len(text), MaxBinary)]))
		return cell
	}
	characters := 0
	for i := range text {
		if characters == MaxText {
			cell.Text, cell.Truncated = text[:i], true
			return cell
		}
		characters++
	}
	cell.Text, cell.Truncated = text, toText(kind) == KindCut
	return cell
}

// rowKey returns the key as text, or nil when a part of it is incomplete.
func rowKey(cells []Cell) []string {
	if len(cells) == 0 {
		return nil
	}
	key := make([]string, len(cells))
	for i, c := range cells {
		switch {
		case c.Null || c.Truncated || c.Binary && c.Size > MaxBinary:
			return nil
		case c.Binary:
			key[i] = `\x` + c.Text
		default:
			key[i] = c.Text
		}
	}
	return key
}

// ParseBinary reads a binary value from "\x..." or "0x..."; other text stands for its own bytes.
func ParseBinary(value string) ([]byte, error) {
	if len(value) >= 2 && (value[:2] == `\x` || strings.EqualFold(value[:2], "0x")) {
		data, err := hex.DecodeString(value[2:])
		if err != nil {
			return nil, Invalid("%q is not a hexadecimal value", value)
		}
		return data, nil
	}
	return []byte(value), nil
}

// Insert is the same for PostgreSQL and SQLite.
func Insert(names, values []string) string {
	if len(names) == 0 {
		return "DEFAULT VALUES"
	}
	return "(" + strings.Join(names, ", ") + ") VALUES (" + strings.Join(values, ", ") + ")"
}

// toText writes a driver value the way the database would.
func toText(v any) string {
	switch v := v.(type) {
	case nil:
		return ""
	case string:
		return v
	case []byte:
		return string(v)
	case int64:
		return strconv.FormatInt(v, 10)
	case float64: // only SQLite, which tells 1.0 from 1
		if math.IsInf(v, 0) {
			return map[bool]string{true: "Inf", false: "-Inf"}[v > 0]
		}
		text := strconv.FormatFloat(v, 'g', -1, 64)
		if !strings.ContainsAny(text, ".e") {
			text += ".0"
		}
		return text
	}
	return fmt.Sprint(v)
}
