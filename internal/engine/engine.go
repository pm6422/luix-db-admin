// Package engine defines what the application needs from a database, independent of its type.
package engine

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// Database types.
const (
	Postgres = "postgres"
	MySQL    = "mysql"
	SQLite   = "sqlite"
)

// TLS modes.
const (
	TLSDisable    = "disable"
	TLSRequire    = "require"     // encrypted, but the server is not verified
	TLSVerifyFull = "verify-full" // certificate and host name are verified
)

// Target says how to reach a database.
type Target struct {
	Engine   string
	Host     string
	Port     int
	Username string
	Password string
	Database string // PostgreSQL connects to exactly one database; optional for MySQL
	FilePath string // SQLite only
	TLSMode  string
	TLSCA    string // PEM; the system's certificates are used when empty
	ReadOnly bool
}

// Engine is an open database. All methods are safe for concurrent use.
type Engine interface {
	Capabilities() Capabilities
	// Version connects and returns the server version.
	Version(ctx context.Context) (string, error)
	Databases(ctx context.Context) ([]string, error)
	Schemas(ctx context.Context) ([]string, error)
	Objects(ctx context.Context, schema string) ([]Object, error)
	Table(ctx context.Context, ref TableRef) (*Table, error)
	DDL(ctx context.Context, ref TableRef) (DDL, error)
	ReadRows(ctx context.Context, q RowQuery) (*RowSet, error)
	CountRows(ctx context.Context, ref TableRef, filters []Filter) (int64, error)
	ReadCell(ctx context.Context, q CellQuery) (*FullCell, error)
	// Columns lists the column names of all tables and views, for completion.
	Columns(ctx context.Context, schema string) (map[string][]string, error)
	BuildChanges(ctx context.Context, ref TableRef, changes []Change) ([]BuiltChange, error)
	// CreateDatabase returns the statement that creates a database.
	CreateDatabase(name string) (string, error)
	// DropDatabase returns the statement that deletes a database, with force even if programs are
	// connected to it.
	DropDatabase(name string, force bool) (string, error)
	OpenSession(ctx context.Context, options SessionOptions) (Session, error)
	// OpenSnapshot starts to read a schema. With forSQL, the values and statements are meant to be
	// executed elsewhere; otherwise they look like those of ReadRows.
	OpenSnapshot(ctx context.Context, schema string, forSQL bool) (Snapshot, error)
	// Connected tells whether a connection is open at the moment.
	Connected() bool
	Close() error
}

// Capabilities lists the differences that callers have to know.
type Capabilities struct {
	Databases bool `json:"databases"` // one connection offers several databases
	Schemas   bool `json:"schemas"`   // databases contain schemas
	// DatabasePerConnection means that every database needs its own connection.
	DatabasePerConnection bool `json:"-"`
}

// Kinds of objects.
const (
	KindTable            = "table"
	KindView             = "view"
	KindMaterializedView = "materialized_view"
	KindForeignTable     = "foreign_table"
	KindVirtualTable     = "virtual_table"
)

// Object is an entry of the object list.
type Object struct {
	Name          string `json:"name"`
	Kind          string `json:"kind"`
	EstimatedRows *int64 `json:"estimatedRows"`
	Comment       string `json:"comment,omitempty"`
}

// TableRef names a table or view. For MySQL, Schema is the database; for SQLite it is empty.
type TableRef struct {
	Schema string `json:"schema"`
	Name   string `json:"name"`
}

// Table is the structure of a table or view.
type Table struct {
	Kind        string       `json:"kind"`
	Comment     string       `json:"comment,omitempty"`
	Columns     []Column     `json:"columns"`
	Indexes     []Index      `json:"indexes"`
	ForeignKeys []ForeignKey `json:"foreignKeys"`
	Checks      []Check      `json:"checks"`
	// Key identifies one row. Nil when the table has nothing suitable.
	Key []Column `json:"-"`
}

// Column is a column of a table or view.
type Column struct {
	Name       string  `json:"name"`
	Type       string  `json:"type"`
	Nullable   bool    `json:"nullable"`
	Default    *string `json:"default"`
	Extra      string  `json:"extra,omitempty"` // e.g. auto_increment or a generation rule
	Comment    string  `json:"comment,omitempty"`
	PrimaryKey bool    `json:"primaryKey"`
	Binary     bool    `json:"binary"`
	ReadOnly   bool    `json:"readOnly"` // computed by the database, or not editable here
	Computed   bool    `json:"-"`        // from other columns
	// Base is the type without length or precision, as the engine needs it for comparisons.
	Base string `json:"-"`
}

// Index is an index of a table.
type Index struct {
	Name    string   `json:"name"`
	Columns []string `json:"columns"` // column names or expressions
	Primary bool     `json:"primary"`
	Unique  bool     `json:"unique"`
	Where   string   `json:"where,omitempty"`
	// Partial or expression indexes, among others, cannot identify a row.
	Identifies bool `json:"-"`
}

// ForeignKey is a reference to another table.
type ForeignKey struct {
	Name       string   `json:"name"`
	Columns    []string `json:"columns"`
	RefSchema  string   `json:"refSchema"`
	RefTable   string   `json:"refTable"`
	RefColumns []string `json:"refColumns"`
	OnUpdate   string   `json:"onUpdate"`
	OnDelete   string   `json:"onDelete"`
}

// Check is a check constraint.
type Check struct {
	Name       string `json:"name"`
	Definition string `json:"definition"`
}

// DDL is the statement that creates an object.
type DDL struct {
	SQL string `json:"sql"`
	// Note says what the statement leaves out.
	Note string `json:"note,omitempty"`
}

// Column finds a column by its exact name.
func (t *Table) Column(name string) (Column, error) {
	for _, c := range t.Columns {
		if c.Name == name {
			return c, nil
		}
	}
	return Column{}, Invalid("Column %q does not exist", name)
}

// SetKey picks what identifies a row: the primary key, or else a unique index without NULLs.
func (t *Table) SetKey() {
	var best []Column
	for _, index := range t.Indexes {
		if !index.Identifies || (!index.Unique && !index.Primary) {
			continue
		}
		key := make([]Column, 0, len(index.Columns))
		for _, name := range index.Columns {
			if c, err := t.Column(name); err == nil && !c.Nullable {
				key = append(key, c)
			}
		}
		if len(key) != len(index.Columns) {
			continue
		}
		if index.Primary {
			t.Key = key
			return
		}
		if best == nil || len(key) < len(best) {
			best = key
		}
	}
	t.Key = best
}

// CheckNewName refuses names that a database would shorten or not accept.
func CheckNewName(name string, tooLong bool) error {
	if name == "" || name != strings.TrimSpace(name) || strings.ContainsRune(name, 0) {
		return Invalid("Please enter a name without spaces at its start or end")
	}
	if tooLong {
		return Invalid("The name is too long")
	}
	return nil
}

// ErrNotFound means that the table, view or row does not exist.
var ErrNotFound = errors.New("not found")

// InvalidError is a request that cannot be answered as it is.
type InvalidError struct{ Message string }

func (e *InvalidError) Error() string { return e.Message }

// Invalid builds an InvalidError.
func Invalid(format string, args ...any) error {
	return &InvalidError{Message: fmt.Sprintf(format, args...)}
}

// QuoteWith quotes an identifier with a character that is doubled inside it.
func QuoteWith(quote, name string) string {
	return quote + strings.ReplaceAll(name, quote, quote+quote) + quote
}
