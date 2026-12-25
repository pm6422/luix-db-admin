package service

import (
	"context"

	"github.com/pm6422/luix-db-admin/internal/engine"
)

const maxPageSize = 500

// Location names a database of a connection and, for PostgreSQL, a schema in it.
type Location struct {
	Connection string `json:"-"`
	Database   string `json:"database"`
	Schema     string `json:"schema"`
}

// Overview is what the object tree starts with.
type Overview struct {
	engine.Capabilities
	Version   string   `json:"version"`
	Database  string   `json:"database"` // selected by default; may be empty
	Databases []string `json:"databaseList"`
}

// TableDetails is the structure of a table with its statement.
type TableDetails struct {
	*engine.Table
	DDL engine.DDL `json:"ddl"`
}

// run opens the location and limits the time. For MySQL the database takes the place of the schema.
func run[T any](ctx context.Context, s *Service, at Location, f func(ctx context.Context, e engine.Engine, schema string) (T, error)) (T, error) {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	var none T
	opened, target, err := s.open(ctx, at.Connection, at.Database)
	if err != nil {
		return none, err
	}
	schema := at.Schema
	if target.Engine == engine.MySQL {
		schema = at.Database
	}
	result, err := f(ctx, opened, schema)
	if err != nil && ctx.Err() != nil { // drivers report a stopped query in different ways
		err = ctx.Err()
	}
	return result, err
}

// Overview connects and lists the databases.
func (s *Service) Overview(ctx context.Context, key string) (*Overview, error) {
	target, err := s.find(ctx, key)
	if err != nil {
		return nil, err
	}
	return run(ctx, s, Location{Connection: key}, func(ctx context.Context, e engine.Engine, _ string) (*Overview, error) {
		version, err := e.Version(ctx)
		if err != nil {
			return nil, err
		}
		o := &Overview{Capabilities: e.Capabilities(), Version: version, Database: target.Database}
		if o.Database == "" && target.Engine == engine.Postgres {
			o.Database = "postgres"
		}
		o.Databases, err = e.Databases(ctx)
		return o, err
	})
}

// Schemas lists the schemas of a database.
func (s *Service) Schemas(ctx context.Context, at Location) ([]string, error) {
	return run(ctx, s, at, func(ctx context.Context, e engine.Engine, _ string) ([]string, error) { return e.Schemas(ctx) })
}

// Objects lists the tables and views.
func (s *Service) Objects(ctx context.Context, at Location) ([]engine.Object, error) {
	return run(ctx, s, at, func(ctx context.Context, e engine.Engine, schema string) ([]engine.Object, error) {
		return e.Objects(ctx, schema)
	})
}

// Table describes a table or view.
func (s *Service) Table(ctx context.Context, at Location, name string) (*TableDetails, error) {
	return run(ctx, s, at, func(ctx context.Context, e engine.Engine, schema string) (*TableDetails, error) {
		ref := engine.TableRef{Schema: schema, Name: name}
		table, err := e.Table(ctx, ref)
		if err != nil {
			return nil, err
		}
		ddl, err := e.DDL(ctx, ref)
		if err != nil { // e.g. no permission to see the definition of a view
			ddl = engine.DDL{Note: "The statement is not available: " + err.Error()}
		}
		return &TableDetails{Table: table, DDL: ddl}, ctx.Err()
	})
}

// Rows reads one page.
func (s *Service) Rows(ctx context.Context, at Location, q engine.RowQuery) (*engine.RowSet, error) {
	if q.Limit < 1 || q.Limit > maxPageSize || q.Offset < 0 {
		return nil, engine.Invalid("The page size must be between 1 and %d", maxPageSize)
	}
	return run(ctx, s, at, func(ctx context.Context, e engine.Engine, schema string) (*engine.RowSet, error) {
		q.Table.Schema = schema
		return e.ReadRows(ctx, q)
	})
}

// Count counts the rows that match the filters.
func (s *Service) Count(ctx context.Context, at Location, name string, filters []engine.Filter) (int64, error) {
	return run(ctx, s, at, func(ctx context.Context, e engine.Engine, schema string) (int64, error) {
		return e.CountRows(ctx, engine.TableRef{Schema: schema, Name: name}, filters)
	})
}

// Cell reads one complete value.
func (s *Service) Cell(ctx context.Context, at Location, q engine.CellQuery) (*engine.FullCell, error) {
	return run(ctx, s, at, func(ctx context.Context, e engine.Engine, schema string) (*engine.FullCell, error) {
		q.Table.Schema = schema
		return e.ReadCell(ctx, q)
	})
}
