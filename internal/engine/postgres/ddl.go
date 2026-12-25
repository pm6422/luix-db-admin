package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/pm6422/luix-db-admin/internal/engine"
)

// definition holds the statements for one table or view, in the order in which they can run.
type definition struct {
	create      string
	foreignKeys []string // separate statements, only for dumps
	indexes     []string
	comments    []string
	special     bool // see the note in DDL
}

func (d *database) DDL(ctx context.Context, ref engine.TableRef) (engine.DDL, error) {
	t, def, err := d.define(ctx, ref, false, false)
	if err != nil {
		return engine.DDL{}, err
	}
	parts := []string{def.create + ";\n"}
	for _, list := range [][]string{def.indexes, def.comments} {
		if len(list) > 0 {
			parts = append(parts, strings.Join(list, ";\n")+";\n")
		}
	}
	ddl := engine.DDL{SQL: strings.Join(parts, "\n")}
	if t.Kind != engine.KindView && t.Kind != engine.KindMaterializedView {
		ddl.Note = "Put together from the catalog. Triggers, permissions and column collations are not included."
		if def.special {
			ddl.Note += " This table also uses partitions, inheritance, row security or a foreign server, which are not shown completely."
		}
	}
	return ddl, nil
}

// define puts the statements together from the catalog, because PostgreSQL has no function for
// tables. In a dump, foreign keys are separate, and a partition gets some properties from its parent.
func (d *database) define(ctx context.Context, ref engine.TableRef, dump, partition bool) (*engine.Table, *definition, error) {
	t, err := d.Table(ctx, ref)
	if err != nil {
		return nil, nil, err
	}
	oid, _, err := d.find(ctx, ref)
	if err != nil {
		return nil, nil, err
	}
	var q dialect
	name := q.Quote(ref.Schema) + "." + q.Quote(ref.Name)
	one := func(query string) (string, error) {
		values, err := d.Query.Strings(ctx, query, oid)
		return strings.Join(values, "\n"), err
	}
	def := &definition{}
	options, err := one(`SELECT COALESCE(' WITH (' || array_to_string(reloptions, ', ') || ')', '') FROM pg_catalog.pg_class WHERE oid = $1::bigint::oid`)
	if err != nil {
		return nil, nil, err
	}
	switch t.Kind {
	case engine.KindView, engine.KindMaterializedView:
		body, err := one(`SELECT pg_get_viewdef($1::bigint::oid, true)`)
		if err != nil {
			return nil, nil, err
		}
		kind, end := "VIEW", ""
		if t.Kind == engine.KindMaterializedView {
			kind = "MATERIALIZED VIEW"
			if end, err = one(`SELECT CASE WHEN relispopulated THEN '' ELSE E'\nWITH NO DATA' END FROM pg_catalog.pg_class WHERE oid = $1::bigint::oid`); err != nil {
				return nil, nil, err
			}
		}
		def.create = fmt.Sprintf("CREATE %s %s%s AS\n%s%s", kind, name, options, strings.TrimSuffix(body, ";"), end)
	default:
		var lines []string
		for _, c := range t.Columns {
			line := q.Quote(c.Name) + " " + c.Type
			if c.Extra != "" && (!partition || c.Computed) { // the identity comes with the parent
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
		err := d.query(ctx, `SELECT contype = 'f', 'CONSTRAINT ' || quote_ident(conname) || ' ' || pg_get_constraintdef(oid, true), conparentid <> 0
			FROM pg_catalog.pg_constraint WHERE conrelid = $1::bigint::oid AND contype IN ('p', 'u', 'f', 'c', 'x')
			ORDER BY position(contype::text IN 'pucxf'), conname`, []any{oid}, func(rows *sql.Rows) error {
			var foreign, inherited bool
			var constraint string
			if err := rows.Scan(&foreign, &constraint, &inherited); err != nil {
				return err
			}
			switch {
			case !dump || !foreign:
				lines = append(lines, constraint)
			case !inherited:
				def.foreignKeys = append(def.foreignKeys, "ALTER TABLE "+name+" ADD "+constraint)
			}
			return nil
		})
		if err != nil {
			return nil, nil, err
		}
		key, err := one(`SELECT COALESCE(' PARTITION BY ' || pg_get_partkeydef($1::bigint::oid), '')`)
		if err != nil {
			return nil, nil, err
		}
		body := "()"
		if len(lines) > 0 {
			body = "(\n    " + strings.Join(lines, ",\n    ") + "\n)"
		}
		def.create = "CREATE TABLE " + name + " " + body + key + options
		special, err := one(`SELECT 'x' FROM pg_catalog.pg_class WHERE oid = $1::bigint::oid AND (relispartition OR relkind IN ('p', 'f')
			OR relrowsecurity OR EXISTS (SELECT 1 FROM pg_catalog.pg_inherits WHERE inhrelid = $1::bigint::oid))`)
		if err != nil {
			return nil, nil, err
		}
		def.special = special != ""
	}
	// Indexes that belong to a constraint are created with it.
	def.indexes, err = d.Query.Strings(ctx, `SELECT pg_get_indexdef(i.indexrelid) FROM pg_catalog.pg_index i WHERE i.indrelid = $1::bigint::oid
		AND NOT EXISTS (SELECT 1 FROM pg_catalog.pg_constraint k WHERE k.conindid = i.indexrelid AND k.contype IN ('p', 'u', 'x')) ORDER BY 1`, oid)
	if err != nil {
		return nil, nil, err
	}
	if t.Comment != "" {
		kind := strings.ToUpper(strings.ReplaceAll(t.Kind, "_", " "))
		def.comments = append(def.comments, fmt.Sprintf("COMMENT ON %s %s IS %s", kind, name, literal(t.Comment)))
	}
	for _, c := range t.Columns {
		if c.Comment != "" {
			def.comments = append(def.comments, fmt.Sprintf("COMMENT ON COLUMN %s.%s IS %s", name, q.Quote(c.Name), literal(c.Comment)))
		}
	}
	return t, def, nil
}
