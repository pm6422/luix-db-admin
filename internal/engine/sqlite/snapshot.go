package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/pm6422/luix-db-admin/internal/engine"
)

type snapshot struct {
	*database
	conn *sql.Conn
}

func (d *database) OpenSnapshot(ctx context.Context, _ string, _ bool) (engine.Snapshot, error) {
	db, err := connect(d.target, "query_only(1)")
	if err != nil {
		return nil, err
	}
	conn, err := db.Conn(ctx)
	if err == nil {
		_, err = conn.ExecContext(ctx, "BEGIN") // the first query fixes what it sees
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

func (s *snapshot) Dump(ctx context.Context, _, only string) (*engine.Dump, error) {
	d := &engine.Dump{Settings: []string{"PRAGMA foreign_keys = OFF", "BEGIN"}, End: []string{"COMMIT"}}
	kinds := map[string]string{}
	err := s.query(ctx, "SELECT name, type FROM pragma_table_list WHERE schema = 'main'", nil, func(rows *sql.Rows) error {
		var name, kind string
		if err := rows.Scan(&name, &kind); err != nil {
			return err
		}
		kinds[name] = kind
		return nil
	})
	if err != nil {
		return nil, err
	}
	found, counters := false, false
	err = s.query(ctx, `SELECT type, name, tbl_name, COALESCE(sql, '') FROM sqlite_schema
		ORDER BY CASE type WHEN 'table' THEN 0 WHEN 'index' THEN 1 WHEN 'view' THEN 2 ELSE 3 END, rowid`, nil, func(rows *sql.Rows) error {
		var kind, name, table, statement string
		if err := rows.Scan(&kind, &name, &table, &statement); err != nil {
			return err
		}
		counters = counters || name == "sqlite_sequence"
		if only != "" && table != only || strings.HasPrefix(name, "sqlite_") || statement == "" || kinds[table] == "shadow" {
			return nil
		}
		found = true
		switch {
		case kinds[table] == "virtual":
			if kind == "table" {
				d.Notes = append(d.Notes, "The virtual table "+name+" is left out.")
			}
		case kind == "table":
			d.Before = append(d.Before, statement)
			d.Tables = append(d.Tables, engine.StreamQuery{Table: engine.TableRef{Name: name}})
		default:
			d.After = append(d.After, statement)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if only != "" && !found {
		return nil, engine.ErrNotFound
	}
	if counters { // the next values of AUTOINCREMENT
		dumped := map[string]bool{}
		for _, t := range d.Tables {
			dumped[t.Table.Name] = true
		}
		err = s.query(ctx, "SELECT name, seq FROM sqlite_sequence ORDER BY name", nil, func(rows *sql.Rows) error {
			var name string
			var value int64
			if err := rows.Scan(&name, &value); err != nil {
				return err
			}
			if dumped[name] {
				quoted := dialect{}.Literal(name)
				d.Sequences = append(d.Sequences, "DELETE FROM sqlite_sequence WHERE name = "+quoted,
					fmt.Sprintf("INSERT INTO sqlite_sequence (name, seq) VALUES (%s, %d)", quoted, value))
			}
			return nil
		})
	}
	return d, err
}
