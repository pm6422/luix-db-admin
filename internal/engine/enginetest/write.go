package enginetest

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/pm6422/luix-db-admin/internal/engine"
	"github.com/pm6422/luix-db-admin/internal/sqlsplit"
)

// Session opens a session that is closed after the test.
func Session(t *testing.T, e engine.Engine, schema string, maxRows int) engine.Session {
	t.Helper()
	s, err := e.OpenSession(t.Context(), engine.SessionOptions{Schema: schema, MaxRows: maxRows})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// Script runs all statements, and fails the test on an error.
func Script(t *testing.T, s engine.Session, dialect, script string) *engine.Result {
	t.Helper()
	var last *engine.Result
	for _, statement := range sqlsplit.Split(dialect, script) {
		var err error
		if last, err = s.Run(t.Context(), statement); err != nil {
			t.Fatalf("%s: %v", statement.SQL, err)
		}
	}
	return last
}

func text(s string) engine.Value { return engine.Value{Data: s} }

// Writes tests changing rows and running scripts, with the tables of Run.
func Writes(t *testing.T, e engine.Engine, dialect, schema string) {
	items := engine.TableRef{Schema: schema, Name: "items"}
	names := func() string {
		return strings.Join(Column(t, Read(t, e, engine.RowQuery{Table: items, Filters: []engine.Filter{{Column: "id", Op: engine.OpLess, Value: "6"}}}), "name"), " ")
	}
	before := names()
	update := func(id string, old, value engine.Value) engine.Change {
		return engine.Change{Kind: engine.ChangeUpdate, Key: []string{id}, Old: map[string]engine.Value{"name": old}, Values: map[string]engine.Value{"name": value}}
	}
	if set := Read(t, e, engine.RowQuery{Table: items}); set.EditProblem != "" {
		t.Error(set.EditProblem)
	}

	t.Run("changes", func(t *testing.T) {
		special := "it's \\ \"q\" `b` 表\r\n\t😀 $1 ? :x"
		change := []engine.Change{
			update("1", text("Alpha"), text(special)),
			update("2", text("beta"), engine.Value{Null: true}),
			update("4", engine.Value{Null: true}, text("")),
			{Kind: engine.ChangeInsert, Values: map[string]engine.Value{"id": text("77"), "name": text(special), "data": {Binary: true, Data: "\x00\xff'"}}},
		}
		if err := Apply(t, e, items, change...); err != nil {
			t.Fatal(err)
		}
		row := Read(t, e, engine.RowQuery{Table: items, Filters: []engine.Filter{{Column: "id", Op: engine.OpEqual, Value: "77"}}}).Rows[0]
		if row.Cells[1].Text != special || row.Cells[3].Text != "00ff27" || !row.Cells[2].Null {
			t.Errorf("inserted %+v", row)
		}
		if got := Read(t, e, engine.RowQuery{Table: items}); got.Rows[0].Cells[1].Text != special || !got.Rows[1].Cells[1].Null || got.Rows[3].Cells[1].Null {
			t.Errorf("updated %+v", got.Rows[:4])
		}

		// What the user sees before saving must do the same.
		undo := []engine.Change{
			update("1", text(special), text("Alpha")), update("2", engine.Value{Null: true}, text("beta")), update("4", text(""), engine.Value{Null: true}),
			{Kind: engine.ChangeDelete, Key: []string{"77"}, Old: map[string]engine.Value{"name": text(special), "data": {Binary: true, Data: "\x00\xff'"}}},
		}
		built, err := e.BuildChanges(t.Context(), items, undo)
		if err != nil {
			t.Fatal(err)
		}
		s := Session(t, e, schema, 10)
		for _, b := range built {
			if result := Script(t, s, dialect, b.Preview+";"); result.Affected == nil || *result.Affected != 1 {
				t.Errorf("%s: %+v", b.Preview, result)
			}
		}
		Equal(t, "undone", names(), before)
	})

	t.Run("all or nothing", func(t *testing.T) {
		for name, change := range map[string]engine.Change{
			"changed by someone else": update("2", text("other"), text("new")),
			"only the case differs":   update("2", text("BETA"), text("new")),
			"only a space differs":    update("2", text("beta "), text("new")),
			"was NULL":                update("2", engine.Value{Null: true}, text("new")),
			"deleted":                 {Kind: engine.ChangeDelete, Key: []string{"99"}},
		} {
			if err := Apply(t, e, items, update("1", text("Alpha"), text("lost")), change); !errors.Is(err, engine.ErrConflict) {
				t.Errorf("%s: %v", name, err)
			}
		}
		duplicate := engine.Change{Kind: engine.ChangeInsert, Values: map[string]engine.Value{"id": text("1")}}
		var failure *engine.StatementError
		if err := Apply(t, e, items, update("1", text("Alpha"), text("lost")), duplicate); !errors.As(err, &failure) {
			t.Errorf("duplicate: %v", err)
		}
		Equal(t, "unchanged", names(), before)
	})

	t.Run("invalid changes", func(t *testing.T) {
		var invalid *engine.InvalidError
		for name, c := range map[string]struct {
			table  string
			change engine.Change
		}{
			"unknown column": {"items", engine.Change{Kind: engine.ChangeInsert, Values: map[string]engine.Value{"name) --": text("")}}},
			"old column":     {"items", engine.Change{Kind: engine.ChangeDelete, Key: []string{"1"}, Old: map[string]engine.Value{"x": text("")}}},
			"no values":      {"items", engine.Change{Kind: engine.ChangeUpdate, Key: []string{"1"}}},
			"no key":         {"items", engine.Change{Kind: engine.ChangeDelete}},
			"kind":           {"items", engine.Change{Kind: "drop", Key: []string{"1"}}},
			"view":           {"items_view", engine.Change{Kind: engine.ChangeInsert}},
			"keyless":        {"keyless", engine.Change{Kind: engine.ChangeDelete}},
			"generated":      {"child", engine.Change{Kind: engine.ChangeInsert, Values: map[string]engine.Value{"twice": text("1")}}},
		} {
			if err := Apply(t, e, engine.TableRef{Schema: schema, Name: c.table}, c.change); !errors.As(err, &invalid) {
				t.Errorf("%s: %v", name, err)
			}
		}
		if err := Apply(t, e, engine.TableRef{Schema: schema, Name: "keyless"}, engine.Change{Kind: engine.ChangeInsert}); err != nil {
			t.Errorf("a row of defaults: %v", err)
		}
		Script(t, Session(t, e, schema, 1), dialect, "DELETE FROM keyless WHERE v IS NULL")
	})

	t.Run("results", func(t *testing.T) {
		s := Session(t, e, schema, 3)
		result := Script(t, s, dialect, "SELECT id, name, id AS id FROM items ORDER BY id")
		set := result.Sets[0]
		if len(set.Rows) != 3 || !set.Truncated || set.Columns[2].Name != "id" || set.Columns[0].Type == "" || set.Rows[0][1].Text != "Alpha" || result.Affected != nil {
			t.Errorf("%+v", result)
		}
		if exact := Script(t, s, dialect, "SELECT * FROM pairs"); exact.Sets[0].Truncated {
			t.Error("three of three rows are not all")
		}
		if none := Script(t, s, dialect, "SELECT * FROM pairs WHERE a = 9"); len(none.Sets) != 1 || len(none.Sets[0].Columns) != 3 {
			t.Errorf("no rows: %+v", none)
		}
		if changed := Script(t, s, dialect, "UPDATE pairs SET note = 'y'; UPDATE pairs SET note = 'x'"); changed.Affected == nil || *changed.Affected != 3 {
			t.Errorf("affected: %+v", changed)
		}
		var failure *engine.StatementError
		if _, err := s.Run(t.Context(), engine.Statement{SQL: "SELECT *\nFROM missing_table", Verb: "SELECT"}); !errors.As(err, &failure) || !strings.Contains(failure.Message, "missing_table") {
			t.Errorf("error: %#v", err)
		}
		Script(t, s, dialect, "SELECT 1") // still usable
	})

	t.Run("more rows than shown are still written", func(t *testing.T) {
		s := Session(t, e, schema, 2)
		result := Script(t, s, dialect, "CREATE TABLE many (i int); INSERT INTO many SELECT a.id FROM items a CROSS JOIN items b; SELECT count(*) FROM many")
		Equal(t, "rows", result.Sets[0].Rows[0][0].Text, "36")
		Script(t, s, dialect, "DROP TABLE many")
	})

	t.Run("transactions", func(t *testing.T) {
		s := Session(t, e, schema, 10)
		if s.InTransaction(t.Context()) {
			t.Error("in a transaction at the start")
		}
		Script(t, s, dialect, "BEGIN; UPDATE items SET name = 'open' WHERE id = 1")
		if !s.InTransaction(t.Context()) {
			t.Error("the transaction was not noticed")
		}
		if err := s.Close(); err != nil {
			t.Error(err)
		}
		Equal(t, "rolled back", names(), before)
		s = Session(t, e, schema, 10)
		Script(t, s, dialect, "BEGIN; UPDATE items SET name = 'done' WHERE id = 1; COMMIT")
		if s.InTransaction(t.Context()) {
			t.Error("still in a transaction")
		}
		Equal(t, "committed", strings.Contains(names(), "done"), true)
		Script(t, s, dialect, "UPDATE items SET name = 'Alpha' WHERE id = 1")
	})

	t.Run("cancel", func(t *testing.T) {
		s := Session(t, e, schema, 10)
		ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
		defer cancel()
		start := time.Now()
		if _, err := s.Run(ctx, engine.Statement{SQL: "SELECT count(*) FROM slow", Verb: "SELECT"}); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("got %v", err)
		}
		if err := s.Close(); err != nil && time.Since(start) > 3*time.Second {
			t.Errorf("took %v, %v", time.Since(start), err)
		}
	})

	t.Run("columns", func(t *testing.T) {
		columns, err := e.Columns(t.Context(), schema)
		if err != nil {
			t.Fatal(err)
		}
		Equal(t, "columns", columns["items"], []string{"id", "name", "big", "data"})
	})
}

// ReadOnly expects that none of the scripts changes the table items. They may fail.
func ReadOnly(t *testing.T, readOnly, writable engine.Engine, dialect, schema string, scripts ...string) {
	t.Helper()
	items := engine.TableRef{Schema: schema, Name: "items"}
	state := func() any {
		objects, err := writable.Objects(t.Context(), schema)
		if err != nil {
			t.Fatal(err)
		}
		found := []string{}
		for _, o := range objects {
			found = append(found, o.Name)
		}
		return []any{found, Read(t, writable, engine.RowQuery{Table: items})}
	}
	before := state()
	for _, script := range append(scripts,
		"DELETE FROM items", "INSERT INTO items (id) VALUES (50)", "DROP TABLE items", "CREATE TABLE created (a int)",
		"COMMIT; DELETE FROM items", "ROLLBACK; DROP TABLE items", "BEGIN; DELETE FROM items; COMMIT", "COMMIT; BEGIN; DELETE FROM items; COMMIT",
	) {
		s := Session(t, readOnly, schema, 10)
		refused := false
		for _, statement := range sqlsplit.Split(dialect, script) {
			if _, err := s.Run(t.Context(), statement); err != nil {
				refused = true // go on: the next statement could still work
			}
		}
		if !refused {
			t.Logf("nothing was refused in %s", script)
		}
		_ = s.Close()
		Equal(t, "after "+script, state(), before)
	}
	s := Session(t, readOnly, schema, 10)
	if set := Script(t, s, dialect, "SELECT * FROM items").Sets[0]; len(set.Rows) != 6 {
		t.Errorf("reading: %d rows", len(set.Rows))
	}
	if _, err := s.Exec(t.Context(), "DELETE FROM items"); err == nil {
		t.Error("editing was allowed")
	}
}
