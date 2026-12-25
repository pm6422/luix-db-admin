package postgres

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5/stdlib"

	"github.com/pm6422/luix-db-admin/internal/engine"
)

type snapshot struct {
	*database
	conn *sql.Conn
}

func (d *database) OpenSnapshot(ctx context.Context, _ string, forSQL bool) (engine.Snapshot, error) {
	config, err := configure(d.target)
	if err != nil {
		return nil, err
	}
	db := stdlib.OpenDB(*config)
	conn, err := db.Conn(ctx)
	statements := []string{"BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY"}
	if forSQL {
		// Every name is then written with its schema, and row security fails instead of hiding rows.
		statements = append(statements, "SET LOCAL search_path = ''", "SET LOCAL row_security = off")
	}
	for _, statement := range append(statements, "SELECT 1") {
		if err == nil {
			_, err = conn.ExecContext(ctx, statement)
		}
	}
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	copied := &database{db: db, conn: conn, target: d.target}
	copied.Reader = engine.Reader{Dialect: dialect{}, Describe: copied.Table, Query: copied.query}
	return &snapshot{database: copied, conn: conn}, nil
}

func (s *snapshot) Close() error { return errors.Join(s.conn.Close(), s.db.Close()) }

// foreign is a condition for objects that an extension has created.
func foreign(catalog, oid string) string {
	return `EXISTS (SELECT 1 FROM pg_catalog.pg_depend e WHERE e.classid = 'pg_catalog.` + catalog + `'::regclass AND e.objid = ` + oid + ` AND e.deptype = 'e')`
}

const inSchema = `(SELECT oid FROM pg_catalog.pg_namespace WHERE nspname = $1::text)`

// relation is a table or view in the list of a dump.
type relation struct {
	name, kind, bound string
	parents           []string // quoted
}

func (s *snapshot) Dump(ctx context.Context, schema, only string) (*engine.Dump, error) {
	d := &engine.Dump{
		Settings: []string{
			"SET client_encoding = 'UTF8'",
			"SET standard_conforming_strings = on",
			"SET check_function_bodies = off", // they may mention what comes later
			"SET row_security = off",
			"SELECT pg_catalog.set_config('search_path', '', false)",
		},
		Notes: []string{"Permissions, owners, collations of columns, rules, aggregates, range types, row security and foreign tables are not included."},
	}
	var q dialect
	var relations []relation
	views := map[string]relation{}
	var viewNames []string
	err := s.query(ctx, `SELECT c.relname::text, c.relkind::text, COALESCE(pg_get_expr(c.relpartbound, c.oid), ''),
			COALESCE((SELECT string_agg(format('%I.%I', n.nspname, p.relname), chr(1) ORDER BY i.inhseqno) FROM pg_catalog.pg_inherits i
				JOIN pg_catalog.pg_class p ON p.oid = i.inhparent JOIN pg_catalog.pg_namespace n ON n.oid = p.relnamespace WHERE i.inhrelid = c.oid), '')
		FROM pg_catalog.pg_class c WHERE c.relnamespace = `+inSchema+` AND c.relkind IN ('r', 'p', 'v', 'm', 'f')
			AND ($2::text = '' OR c.relname = $2::text) AND NOT `+foreign("pg_class", "c.oid")+` ORDER BY c.oid`, []any{schema, only},
		func(rows *sql.Rows) error {
			var r relation
			var parents string
			if err := rows.Scan(&r.name, &r.kind, &r.bound, &parents); err != nil {
				return err
			}
			if parents != "" {
				r.parents = strings.Split(parents, "\x01")
			}
			switch r.kind {
			case "v", "m":
				views[r.name] = r
				viewNames = append(viewNames, r.name)
			case "f":
				d.Notes = append(d.Notes, "The foreign table "+r.name+" is left out.")
			default:
				relations = append(relations, r)
			}
			return nil
		})
	if err != nil {
		return nil, err
	}
	if only != "" && len(relations)+len(views) == 0 {
		return nil, engine.ErrNotFound
	}
	list := func(to *[]string, query string, args ...any) {
		if err != nil {
			return
		}
		var found []string
		found, err = s.Query.Strings(ctx, query, args...)
		*to = append(*to, found...)
	}

	if only == "" {
		list(&d.Before, `SELECT unnest(ARRAY[format('CREATE SCHEMA IF NOT EXISTS %I', n.nspname), format('CREATE EXTENSION IF NOT EXISTS %I WITH SCHEMA %I', e.extname, n.nspname)])
			FROM pg_catalog.pg_extension e JOIN pg_catalog.pg_namespace n ON n.oid = e.extnamespace WHERE n.nspname <> 'pg_catalog' ORDER BY e.oid`)
		d.Before = append(d.Before, "CREATE SCHEMA IF NOT EXISTS "+q.Quote(schema))
		list(&d.Before, `SELECT CASE t.typtype
				WHEN 'e' THEN format('CREATE TYPE %I.%I AS ENUM (%s)', $1::text, t.typname,
					(SELECT string_agg(quote_literal(enumlabel), ', ' ORDER BY enumsortorder) FROM pg_catalog.pg_enum WHERE enumtypid = t.oid))
				WHEN 'd' THEN format('CREATE DOMAIN %I.%I AS %s', $1::text, t.typname, format_type(t.typbasetype, t.typtypmod))
					|| COALESCE(' DEFAULT ' || pg_get_expr(t.typdefaultbin, 0), '') || CASE WHEN t.typnotnull THEN ' NOT NULL' ELSE '' END
					|| COALESCE((SELECT string_agg(format(' CONSTRAINT %I %s', conname, pg_get_constraintdef(oid)), '' ORDER BY conname)
						FROM pg_catalog.pg_constraint WHERE contypid = t.oid AND contype = 'c'), '')
				ELSE format('CREATE TYPE %I.%I AS (%s)', $1::text, t.typname,
					(SELECT string_agg(format('%I %s', attname, format_type(atttypid, atttypmod)), ', ' ORDER BY attnum)
						FROM pg_catalog.pg_attribute WHERE attrelid = t.typrelid AND attnum > 0 AND NOT attisdropped)) END
			FROM pg_catalog.pg_type t LEFT JOIN pg_catalog.pg_class c ON c.oid = t.typrelid
			WHERE t.typnamespace = `+inSchema+` AND (t.typtype IN ('e', 'd') OR t.typtype = 'c' AND c.relkind = 'c')
				AND NOT `+foreign("pg_type", "t.oid")+` ORDER BY t.oid`, schema)
	}

	// Sequences of identity columns come with their table.
	const sequences = ` FROM pg_catalog.pg_class c JOIN pg_catalog.pg_sequence s ON s.seqrelid = c.oid
		LEFT JOIN pg_catalog.pg_depend o ON o.classid = 'pg_catalog.pg_class'::regclass AND o.objid = c.oid
			AND o.refclassid = 'pg_catalog.pg_class'::regclass AND o.refobjsubid > 0 AND o.deptype IN ('a', 'i')
		LEFT JOIN pg_catalog.pg_class t ON t.oid = o.refobjid
		LEFT JOIN pg_catalog.pg_namespace n ON n.oid = t.relnamespace
		LEFT JOIN pg_catalog.pg_attribute a ON a.attrelid = t.oid AND a.attnum = o.refobjsubid
		WHERE c.relnamespace = ` + inSchema + ` AND ($2::text = '' OR t.relname = $2::text AND t.relnamespace = c.relnamespace)`
	options := `format('START WITH %s INCREMENT BY %s MINVALUE %s MAXVALUE %s CACHE %s ', seqstart, seqincrement, seqmin, seqmax, seqcache) || CASE WHEN seqcycle THEN 'CYCLE' ELSE 'NO CYCLE' END`
	list(&d.Before, `SELECT format('CREATE SEQUENCE %I.%I AS %s ', $1::text, c.relname, format_type(seqtypid, NULL)) || `+options+sequences+
		` AND o.deptype IS DISTINCT FROM 'i' AND NOT `+foreign("pg_class", "c.oid")+` ORDER BY c.oid`, schema, only)

	// Functions that take or return the row of a table have to wait for it.
	functions := func(waiting string) {
		if only != "" {
			return
		}
		target := &d.Before
		list(target, `SELECT pg_get_functiondef(p.oid) FROM pg_catalog.pg_proc p WHERE p.pronamespace = `+inSchema+` AND p.prokind <> 'a' AND NOT `+foreign("pg_proc", "p.oid")+`
			AND (p.prosqlbody IS NOT NULL OR EXISTS (SELECT 1 FROM unnest(p.proargtypes::oid[] || p.prorettype || COALESCE(p.proallargtypes, '{}')) AS u(oid)
				JOIN pg_catalog.pg_type y ON y.oid = u.oid LEFT JOIN pg_catalog.pg_type e ON e.oid = y.typelem
				JOIN pg_catalog.pg_class c ON c.oid IN (y.typrelid, e.typrelid) WHERE c.relkind <> 'c')) = `+waiting+` ORDER BY p.oid`, schema)
	}
	functions("false")
	if err != nil {
		return nil, err
	}

	var attach, foreignKeys, comments []string
	for _, r := range relations {
		partition := r.bound != "" && only == ""
		ref := engine.TableRef{Schema: schema, Name: r.name}
		_, def, err := s.define(ctx, ref, true, partition)
		if err != nil {
			return nil, err
		}
		d.Before = append(d.Before, def.create)
		name := q.Quote(schema) + "." + q.Quote(r.name)
		for _, parent := range r.parents {
			switch {
			case only != "":
			case partition:
				attach = append(attach, "ALTER TABLE ONLY "+parent+" ATTACH PARTITION "+name+" "+r.bound)
			default:
				attach = append(attach, "ALTER TABLE ONLY "+name+" INHERIT "+parent)
			}
		}
		d.After = append(d.After, def.indexes...)
		foreignKeys = append(foreignKeys, def.foreignKeys...)
		comments = append(comments, def.comments...)
		if r.kind == "r" || only != "" { // a partitioned table has no rows of its own
			d.Tables = append(d.Tables, engine.StreamQuery{Table: ref, Own: only == ""})
		}
	}
	d.Before = append(d.Before, attach...)
	list(&d.Before, `SELECT format('ALTER SEQUENCE %I.%I OWNED BY %I.%I.%I', $1::text, c.relname, n.nspname, t.relname, a.attname)`+sequences+` AND o.deptype = 'a' ORDER BY c.oid`, schema, only)
	list(&d.Before, `SELECT format('ALTER TABLE %I.%I ALTER COLUMN %I ', n.nspname, t.relname, a.attname)
			|| format('SET START WITH %s SET INCREMENT BY %s SET MINVALUE %s SET MAXVALUE %s SET CACHE %s SET ', seqstart, seqincrement, seqmin, seqmax, seqcache)
			|| CASE WHEN seqcycle THEN 'CYCLE' ELSE 'NO CYCLE' END`+sequences+`
		AND o.deptype = 'i' AND NOT t.relispartition AND (seqstart, seqincrement, seqmin, seqcache, seqcycle) IS DISTINCT FROM (1, 1, 1, 1, false) ORDER BY c.oid`, schema, only)
	functions("true")
	list(&d.Sequences, `SELECT format('SELECT pg_catalog.setval(%s, %s, true)',
			CASE WHEN o.deptype = 'i' THEN format('pg_catalog.pg_get_serial_sequence(%L, %L)', format('%I.%I', n.nspname, t.relname), a.attname)
				ELSE quote_literal(format('%I.%I', $1::text, c.relname)) END, pg_sequence_last_value(s.seqrelid))`+sequences+`
		AND pg_sequence_last_value(s.seqrelid) IS NOT NULL AND t.relispartition IS NOT TRUE ORDER BY t.relname, a.attnum, c.relname`, schema, only)
	if only == "" {
		list(&d.After, `SELECT format('ALTER INDEX %I.%I ATTACH PARTITION %I.%I', pn.nspname, p.relname, cn.nspname, c.relname)
			FROM pg_catalog.pg_inherits i JOIN pg_catalog.pg_class c ON c.oid = i.inhrelid JOIN pg_catalog.pg_class p ON p.oid = i.inhparent
			JOIN pg_catalog.pg_namespace cn ON cn.oid = c.relnamespace JOIN pg_catalog.pg_namespace pn ON pn.oid = p.relnamespace
			WHERE c.relnamespace = `+inSchema+` AND c.relkind IN ('i', 'I')
				AND NOT EXISTS (SELECT 1 FROM pg_catalog.pg_constraint k WHERE k.conindid = c.oid AND k.contype IN ('p', 'u', 'x')) ORDER BY c.oid`, schema)
	}
	d.After = append(d.After, foreignKeys...)

	if err != nil {
		return nil, err
	}
	needs, err := s.Query.Names(ctx, `SELECT DISTINCT v.relname::text, x.relname::text FROM pg_catalog.pg_rewrite r
		JOIN pg_catalog.pg_depend o ON o.classid = 'pg_catalog.pg_rewrite'::regclass AND o.objid = r.oid AND o.refclassid = 'pg_catalog.pg_class'::regclass
		JOIN pg_catalog.pg_class v ON v.oid = r.ev_class
		JOIN pg_catalog.pg_class x ON x.oid = o.refobjid AND x.oid <> v.oid AND x.relnamespace = v.relnamespace
		WHERE v.relnamespace = `+inSchema, schema)
	if err != nil {
		return nil, err
	}
	for _, name := range engine.Sorted(viewNames, needs) {
		_, def, err := s.define(ctx, engine.TableRef{Schema: schema, Name: name}, true, false)
		if err != nil {
			return nil, err
		}
		d.After = append(append(d.After, def.create), def.indexes...)
		comments = append(comments, def.comments...)
	}
	list(&d.After, `SELECT pg_get_triggerdef(g.oid) FROM pg_catalog.pg_trigger g JOIN pg_catalog.pg_class c ON c.oid = g.tgrelid
		WHERE c.relnamespace = `+inSchema+` AND ($2::text = '' OR c.relname = $2::text) AND NOT g.tgisinternal AND g.tgparentid = 0 ORDER BY g.oid`, schema, only)
	d.After = append(d.After, comments...)
	return d, err
}
