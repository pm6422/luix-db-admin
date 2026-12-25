// Package enginetest holds the tests that every engine has to pass.
package enginetest

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pm6422/luix-db-admin/internal/engine"
)

// WeirdName contains what usually breaks quoting, except for a backquote and a double quote at the same time.
const WeirdName = "select \"a\" `b` 'c' 表 ; --"

// Read reads a table and fails the test on an error.
func Read(t *testing.T, e engine.Engine, q engine.RowQuery) *engine.RowSet {
	t.Helper()
	if q.Limit == 0 {
		q.Limit = 100
	}
	set, err := e.ReadRows(t.Context(), q)
	if err != nil {
		t.Fatalf("read %v: %v", q, err)
	}
	return set
}

// Column returns the values of one column as JSON.
func Column(t *testing.T, set *engine.RowSet, name string) []string {
	t.Helper()
	i := slices.IndexFunc(set.Columns, func(c engine.Column) bool { return c.Name == name })
	if i < 0 {
		t.Fatalf("no column %q", name)
	}
	out := []string{}
	for _, row := range set.Rows {
		data, err := json.Marshal(row.Cells[i])
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, string(data))
	}
	return out
}

// Equal compares two values.
func Equal[T any](t *testing.T, what string, got, want T) {
	t.Helper()
	g, _ := json.Marshal(got)
	w, _ := json.Marshal(want)
	if string(g) != string(w) {
		t.Errorf("%s:\n got %s\nwant %s", what, g, w)
	}
}

// Values expects that a table with the columns id and v returns exactly these JSON values, and that
// filtering by each text value finds that row again.
func Values(t *testing.T, e engine.Engine, ref engine.TableRef, want []string) {
	t.Helper()
	Equal(t, ref.Name, Column(t, Read(t, e, engine.RowQuery{Table: ref}), "v"), want)
	for _, value := range want {
		var text string
		if json.Unmarshal([]byte(value), &text) != nil || value == "null" {
			continue
		}
		set := Read(t, e, engine.RowQuery{Table: ref, Filters: []engine.Filter{{Column: "v", Op: engine.OpEqual, Value: text}}})
		if !slices.Contains(Column(t, set, "v"), value) {
			t.Errorf("%s: filtering by %s finds %v", ref.Name, value, Column(t, set, "v"))
		}
	}
	Rewrite(t, e, ref, want)
}

// Rewrite writes every value of the column v back as it was shown. The table must stay as it is,
// although it is a real change for the database.
func Rewrite(t *testing.T, e engine.Engine, ref engine.TableRef, want []string) {
	t.Helper()
	if e.(interface{ IsReadOnly() bool }).IsReadOnly() {
		return
	}
	var updates, inserts []engine.Change
	var written []string
	for i, row := range Read(t, e, engine.RowQuery{Table: ref}).Rows {
		var v engine.Value
		cell := row.Cells[1]
		switch {
		case cell.Null:
			v.Null = true
		case cell.Binary:
			data, _ := hex.DecodeString(cell.Text)
			v = engine.Value{Binary: true, Data: string(data)}
		default:
			v.Data = cell.Text
		}
		if Column(t, Read(t, e, engine.RowQuery{Table: ref}), "v")[i] != want[i] {
			t.Fatalf("%s: row %d is not as expected", ref.Name, i)
		}
		values := map[string]engine.Value{"v": v}
		if strings.HasPrefix(v.Data, "0000-00-00") {
			// The strict mode refuses this date. The error also shows that the row was found by it.
			var failure *engine.StatementError
			if err := Apply(t, e, ref, engine.Change{Kind: engine.ChangeUpdate, Key: row.Key, Old: values, Values: values}); !errors.As(err, &failure) {
				t.Errorf("%s: zero date: %v", ref.Name, err)
			}
			continue
		}
		written = append(written, want[i])
		updates = append(updates, engine.Change{Kind: engine.ChangeUpdate, Key: row.Key, Old: values, Values: values})
		inserts = append(inserts, engine.Change{Kind: engine.ChangeInsert, Values: values})
	}
	if err := Apply(t, e, ref, append(updates, inserts...)...); err != nil {
		t.Errorf("%s: write back: %v", ref.Name, err)
		return
	}
	Equal(t, ref.Name+" written back", Column(t, Read(t, e, engine.RowQuery{Table: ref}), "v"), append(slices.Clone(want), written...))
}

// Apply builds changes and executes them.
func Apply(t *testing.T, e engine.Engine, ref engine.TableRef, changes ...engine.Change) error {
	t.Helper()
	built, err := e.BuildChanges(t.Context(), ref, changes)
	if err != nil {
		return err
	}
	s, err := e.OpenSession(t.Context(), engine.SessionOptions{Schema: ref.Schema, Edit: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	return engine.Apply(t.Context(), s, built)
}

// Run tests what must be the same everywhere. The caller has created:
//
//	items(id integer primary key, name text null, big text null, data binary null)
//	  1 'Alpha' | 2 'beta' | 3 '' | 4 NULL | 5 '100%_\' | 6 10001 times '表' in big, 100 bytes 0xAB in data
//	pairs(a, b, note) with the primary key (a, b): (1,1,'x') (1,2,'x') (2,1,'x')
//	keyless(v) without a key: 1, 1
//	an object called WeirdName with a column WeirdName: 'ok'
//	items_view, a view of items
func Run(t *testing.T, e engine.Engine, schema string) {
	ref := func(name string) engine.TableRef { return engine.TableRef{Schema: schema, Name: name} }
	ids := func(t *testing.T, q engine.RowQuery) string {
		t.Helper()
		q.Table = ref("items")
		return strings.Join(Column(t, Read(t, e, q), "id"), " ")
	}

	t.Run("filters", func(t *testing.T) {
		for _, tc := range []struct{ column, op, value, want string }{
			{"id", engine.OpEqual, "2", `"2"`},
			{"id", engine.OpNotEqual, "2", `"1" "3" "4" "5" "6"`},
			{"id", engine.OpLess, "3", `"1" "2"`},
			{"id", engine.OpLessEqual, "3", `"1" "2" "3"`},
			{"id", engine.OpGreater, "4", `"5" "6"`},
			{"id", engine.OpGreaterEqual, "5", `"5" "6"`},
			{"name", engine.OpEqual, "", `"3"`},
			{"name", engine.OpNull, "", `"4" "6"`},
			{"name", engine.OpNotNull, "", `"1" "2" "3" "5"`},
			{"name", engine.OpContains, "A", `"1" "2"`},
			{"name", engine.OpContains, `%_\`, `"5"`},
			{"name", engine.OpEqual, "' OR 1=1 --", ``},
		} {
			if got := ids(t, engine.RowQuery{Filters: []engine.Filter{{Column: tc.column, Op: tc.op, Value: tc.value}}}); got != tc.want {
				t.Errorf("%s %s %q: got %s, want %s", tc.column, tc.op, tc.value, got, tc.want)
			}
		}
		both := []engine.Filter{{Column: "id", Op: engine.OpGreater, Value: "1"}, {Column: "name", Op: engine.OpContains, Value: "a"}}
		Equal(t, "two filters", ids(t, engine.RowQuery{Filters: both}), `"2"`)
		count, err := e.CountRows(t.Context(), ref("items"), both)
		if err != nil || count != 1 {
			t.Errorf("count: %d, %v", count, err)
		}
	})

	t.Run("pages", func(t *testing.T) {
		Equal(t, "sorted", ids(t, engine.RowQuery{Sort: []engine.Sort{{Column: "id", Desc: true}}, Limit: 2}), `"6" "5"`)
		first := Read(t, e, engine.RowQuery{Table: ref("pairs"), Sort: []engine.Sort{{Column: "note"}}, Limit: 2})
		second := Read(t, e, engine.RowQuery{Table: ref("pairs"), Sort: []engine.Sort{{Column: "note"}}, Limit: 2, Offset: 2})
		Equal(t, "more pages", []bool{first.HasMore, second.HasMore, first.Ordered}, []bool{true, false, true})
		Equal(t, "ties follow the key", append(Column(t, first, "a"), Column(t, second, "a")...), []string{`"1"`, `"1"`, `"2"`})
	})

	t.Run("large values", func(t *testing.T) {
		set := Read(t, e, engine.RowQuery{Table: ref("items"), Filters: []engine.Filter{{Column: "id", Op: engine.OpEqual, Value: "6"}}})
		row := set.Rows[0]
		if big := row.Cells[2]; !big.Truncated || big.Text != strings.Repeat("表", engine.MaxText) || big.Size != 30003 {
			t.Errorf("text: truncated %v, %d bytes, size %d", big.Truncated, len(big.Text), big.Size)
		}
		if data := row.Cells[3]; !data.Binary || data.Text != strings.Repeat("ab", engine.MaxBinary) || data.Size != 100 {
			t.Errorf("binary: %+v", data)
		}
		text, err := e.ReadCell(t.Context(), engine.CellQuery{Table: ref("items"), Column: "big", Key: row.Key})
		if err != nil || text.Binary || string(text.Data) != strings.Repeat("表", engine.MaxText+1) {
			t.Errorf("full text: %v", err)
		}
		data, err := e.ReadCell(t.Context(), engine.CellQuery{Table: ref("items"), Column: "data", Key: row.Key})
		if err != nil || !data.Binary || string(data.Data) != strings.Repeat("\xab", 100) {
			t.Errorf("full binary: %v", err)
		}
		if null, err := e.ReadCell(t.Context(), engine.CellQuery{Table: ref("items"), Column: "name", Key: row.Key}); err != nil || !null.Null {
			t.Errorf("NULL: %+v, %v", null, err)
		}
		if _, err := e.ReadCell(t.Context(), engine.CellQuery{Table: ref("items"), Column: "big", Key: []string{"99"}}); !errors.Is(err, engine.ErrNotFound) {
			t.Errorf("missing row: %v", err)
		}
	})

	t.Run("names", func(t *testing.T) {
		weird := ref(WeirdName)
		sorted := engine.RowQuery{Table: weird, Sort: []engine.Sort{{Column: WeirdName}}, Filters: []engine.Filter{{Column: WeirdName, Op: engine.OpEqual, Value: "ok"}}}
		Equal(t, "value", Column(t, Read(t, e, sorted), WeirdName), []string{`"ok"`})
		if ddl, err := e.DDL(t.Context(), weird); err != nil || !strings.Contains(ddl.SQL, "CREATE TABLE") {
			t.Errorf("DDL: %q, %v", ddl.SQL, err)
		}
	})

	t.Run("without a key", func(t *testing.T) {
		if set := Read(t, e, engine.RowQuery{Table: ref("items_view")}); set.Ordered || set.Rows[0].Key != nil || len(set.Rows) != 6 {
			t.Errorf("view: ordered %v, key %v", set.Ordered, set.Rows[0].Key)
		}
		Equal(t, "rows", Column(t, Read(t, e, engine.RowQuery{Table: ref("keyless")}), "v"), []string{`"1"`, `"1"`})
	})

	t.Run("objects", func(t *testing.T) {
		objects, err := e.Objects(t.Context(), schema)
		if err != nil {
			t.Fatal(err)
		}
		kinds := map[string]string{}
		for _, o := range objects {
			kinds[o.Name] = o.Kind
		}
		for name, kind := range map[string]string{"items": engine.KindTable, "items_view": engine.KindView, WeirdName: engine.KindTable} {
			if kinds[name] != kind {
				t.Errorf("%s: got %q, want %q", name, kinds[name], kind)
			}
		}
		if ddl, err := e.DDL(t.Context(), ref("items_view")); err != nil || !strings.Contains(ddl.SQL, "VIEW") {
			t.Errorf("DDL of a view: %q, %v", ddl.SQL, err)
		}
	})

	t.Run("invalid requests", func(t *testing.T) {
		var invalid *engine.InvalidError
		if _, err := e.ReadRows(t.Context(), engine.RowQuery{Table: ref("missing"), Limit: 1}); !errors.Is(err, engine.ErrNotFound) {
			t.Errorf("missing table: %v", err)
		}
		for name, q := range map[string]engine.RowQuery{
			"filter column": {Filters: []engine.Filter{{Column: "id; DROP TABLE items", Op: engine.OpEqual}}},
			"operator":      {Filters: []engine.Filter{{Column: "id", Op: "= 1 OR 1"}}},
			"sort column":   {Sort: []engine.Sort{{Column: "id DESC, 1"}}},
		} {
			q.Table, q.Limit = ref("items"), 1
			if _, err := e.ReadRows(t.Context(), q); !errors.As(err, &invalid) {
				t.Errorf("%s: %v", name, err)
			}
		}
	})
}

// Cancel expects that a slow view stops soon after its context ends.
func Cancel(t *testing.T, e engine.Engine, slow engine.TableRef) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := e.CountRows(ctx, slow, nil); err == nil {
		t.Error("the query was not stopped")
	}
	if took := time.Since(start); took > 3*time.Second {
		t.Errorf("stopping took %v", took)
	}
}
