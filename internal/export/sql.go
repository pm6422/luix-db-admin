package export

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/pm6422/luix-db-admin/internal/engine"
)

const (
	// One INSERT holds at most this much, far below what servers accept by default.
	maxInsertRows  = 500
	maxInsertBytes = 256 << 10
)

// Script says what a file with SQL contains.
type Script struct {
	Title     string
	Structure bool
	Data      bool
	// Rows replaces the query for the rows of a single table.
	Rows *engine.StreamQuery
}

type scriptWriter struct {
	w      io.Writer
	insert string
	rows   int
	bytes  int
}

func (s *scriptWriter) print(text string) error {
	_, err := io.WriteString(s.w, text)
	return err
}

// comment keeps a text from ending its comment.
func comment(text string) string {
	return "-- " + strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == 0 || r == '\u2028' {
			return ' '
		}
		return r
	}, text) + "\n"
}

func (s *scriptWriter) statements(dialect string, list []string) error {
	for _, statement := range list {
		statement = strings.TrimRight(statement, "; \t\r\n")
		end := ";\n"
		if dialect == engine.MySQL && strings.Contains(statement, ";") && isProgram(statement) {
			statement, end = "DELIMITER ;;\n"+statement, ";;\nDELIMITER ;\n"
		}
		if strings.Contains(statement, "\n") {
			end += "\n"
		}
		if err := s.print(statement + end); err != nil {
			return err
		}
	}
	return nil
}

// isProgram recognises the statements of MySQL that contain others.
func isProgram(statement string) bool {
	rest, ok := strings.CutPrefix(statement, "CREATE ")
	for _, kind := range []string{"PROCEDURE", "FUNCTION", "TRIGGER", "EVENT"} {
		if ok && strings.HasPrefix(rest, kind+" ") {
			return true
		}
	}
	return false
}

func (s *scriptWriter) row(values []engine.Value) error {
	var b strings.Builder
	switch {
	case s.rows == 0:
		b.WriteString(s.insert + "\n(")
	case s.rows >= maxInsertRows || s.bytes >= maxInsertBytes:
		b.WriteString(";\n" + s.insert + "\n(")
		s.rows, s.bytes = 0, 0
	default:
		b.WriteString(",\n(")
	}
	for i, v := range values {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(v.Data)
	}
	b.WriteString(")")
	s.rows++
	s.bytes += b.Len()
	return s.print(b.String())
}

// WriteSQL writes a script for a whole schema, or for one table or view of it.
func WriteSQL(ctx context.Context, w io.Writer, dialect string, snapshot engine.Snapshot, schema, only string, script Script) error {
	dump, err := snapshot.Dump(ctx, schema, only)
	if err != nil {
		return err
	}
	if script.Rows != nil && len(dump.Tables) > 0 {
		dump.Tables = []engine.StreamQuery{*script.Rows}
	}
	if !script.Structure && len(dump.Tables) == 0 {
		return engine.Invalid("There are no rows to export: only tables can be exported as INSERT statements")
	}
	version, err := snapshot.Version(ctx)
	if err != nil {
		return err
	}
	s := &scriptWriter{w: w}
	head := comment("Luix DB Admin: "+script.Title) + comment(version)
	if script.Structure {
		for _, note := range dump.Notes {
			head += comment(note)
		}
	}
	if err := s.print(head + "\n"); err != nil {
		return err
	}
	if err := s.statements(dialect, dump.Settings); err != nil {
		return err
	}
	if script.Structure {
		if err := s.print("\n"); err != nil {
			return err
		}
		if err := s.statements(dialect, dump.Before); err != nil {
			return err
		}
	}
	if script.Data {
		for _, q := range dump.Tables {
			q.SQL = true
			s.rows, s.bytes = 0, 0
			begin := func(start engine.StreamStart) error {
				s.insert = start.Insert
				return s.print("\n" + comment("Rows of "+q.Table.Name))
			}
			if err := snapshot.Stream(ctx, q, begin, s.row); err != nil {
				return fmt.Errorf("%s: %w", q.Table.Name, err)
			}
			if s.rows > 0 {
				if err := s.print(";\n"); err != nil {
					return err
				}
			}
		}
		if err := s.statements(dialect, dump.Sequences); err != nil {
			return err
		}
	}
	if script.Structure {
		if err := s.print("\n"); err != nil {
			return err
		}
		if err := s.statements(dialect, dump.After); err != nil {
			return err
		}
	}
	if err := s.statements(dialect, dump.End); err != nil {
		return err
	}
	return s.print("\n-- The export is complete.\n")
}

// WriteTable writes the rows of a table or view as CSV.
func WriteTable(ctx context.Context, w io.Writer, snapshot engine.Snapshot, q engine.StreamQuery, options CSV) error {
	c := &csvWriter{w: w, CSV: options}
	return snapshot.Stream(ctx, q, func(start engine.StreamStart) error {
		names := make([]string, len(start.Columns))
		for i, column := range start.Columns {
			names[i] = column.Name
		}
		return c.header(names)
	}, c.row)
}

// WriteQuery writes the result of a statement as CSV.
func WriteQuery(ctx context.Context, w io.Writer, session engine.Session, sql string, options CSV) error {
	c := &csvWriter{w: w, CSV: options}
	return session.Stream(ctx, sql, func(columns []engine.ResultColumn) error {
		names := make([]string, len(columns))
		for i, column := range columns {
			names[i] = column.Name
		}
		return c.header(names)
	}, c.row)
}
