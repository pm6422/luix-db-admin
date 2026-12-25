package enginetest

import (
	"slices"
	"strings"
	"testing"

	"github.com/pm6422/luix-db-admin/internal/engine"
	"github.com/pm6422/luix-db-admin/internal/export"
)

// Dump writes a script for a schema, or for one table of it.
func Dump(t *testing.T, e engine.Engine, dialect, schema, only string, script export.Script) string {
	t.Helper()
	snapshot, err := e.OpenSnapshot(t.Context(), schema, true)
	if err != nil {
		t.Fatal(err)
	}
	defer snapshot.Close()
	var b strings.Builder
	if err := export.WriteSQL(t.Context(), &b, dialect, snapshot, schema, only, script); err != nil {
		t.Fatalf("export %q: %v\n%s", only, err, b.String())
	}
	return b.String()
}

var everything = export.Script{Structure: true, Data: true}

// Restore exports a schema, lets restore run the script on an empty database, and expects that an
// export of the copy is the same. It returns the script.
func Restore(t *testing.T, e engine.Engine, dialect, schema string, restore func(script string) engine.Engine) string {
	t.Helper()
	script := Dump(t, e, dialect, schema, "", everything)
	copied := restore(script)
	again := Dump(t, copied, dialect, schema, "", everything)
	lines := func(script string) []string {
		return slices.DeleteFunc(strings.Split(script, "\n"), func(line string) bool { return strings.HasSuffix(line, " is left out.") })
	}
	if a, b := lines(script), lines(again); !slices.Equal(a, b) {
		for i := range min(len(a), len(b)) {
			if a[i] != b[i] {
				t.Errorf("the copy differs in line %d:\n%.300s\n%.300s", i+1, a[i], b[i])
				break
			}
		}
		t.Errorf("%d and %d lines", len(a), len(b))
	}
	// Also without the exporter, which could leave out the same things twice.
	objects, err := e.Objects(t.Context(), schema)
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range objects {
		ref := engine.TableRef{Schema: schema, Name: o.Name}
		if o.Name == "slow" || o.Name == "writing" || o.Name == "unfilled" || o.Kind == engine.KindForeignTable || o.Kind == engine.KindVirtualTable || strings.HasPrefix(o.Name, "words") {
			continue
		}
		want, err := e.Table(t.Context(), ref)
		if err != nil {
			t.Fatal(err)
		}
		got, err := copied.Table(t.Context(), ref)
		if err != nil {
			t.Errorf("%s: %v", o.Name, err)
			continue
		}
		Equal(t, "structure of "+o.Name, got, want)
		Equal(t, "rows of "+o.Name, Read(t, copied, engine.RowQuery{Table: ref}), Read(t, e, engine.RowQuery{Table: ref}))
	}
	return script
}

// Exports checks CSV files, filters, queries and what an export may not do.
func Exports(t *testing.T, e engine.Engine, dialect, schema string) {
	t.Helper()
	ref := engine.TableRef{Schema: schema, Name: "items"}
	csv := func(q engine.StreamQuery) string {
		t.Helper()
		snapshot, err := e.OpenSnapshot(t.Context(), schema, false)
		if err != nil {
			t.Fatal(err)
		}
		defer snapshot.Close()
		var b strings.Builder
		if err := export.WriteTable(t.Context(), &b, snapshot, q, export.CSV{Delimiter: ","}); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	Equal(t, "csv", csv(engine.StreamQuery{Table: ref, Sort: []engine.Sort{{Column: "id", Desc: true}}, Filters: []engine.Filter{{Column: "id", Op: engine.OpLess, Value: "6"}}}),
		"id,name,big,data\r\n5,100%_\\,,\r\n4,,,\r\n3,\"\",,\r\n2,beta,,\r\n1,Alpha,,\r\n")
	Equal(t, "whole values", csv(engine.StreamQuery{Table: ref, Filters: []engine.Filter{{Column: "id", Op: engine.OpEqual, Value: "6"}}}),
		"id,name,big,data\r\n6,,"+strings.Repeat("表", 10001)+`,\x`+strings.Repeat("ab", 100)+"\r\n")

	one := Dump(t, e, dialect, schema, "items", export.Script{Data: true, Rows: &engine.StreamQuery{Table: ref, Filters: []engine.Filter{{Column: "id", Op: engine.OpLess, Value: "3"}}, Ordered: true}})
	if !strings.Contains(one, "(1, 'Alpha', NULL, NULL),\n(2, 'beta', NULL, NULL);\n") || strings.Contains(one, "CREATE") || strings.Contains(one, "'100%") {
		t.Errorf("rows as SQL: %s", one)
	}
	if view := Dump(t, e, dialect, schema, "items_view", everything); !strings.Contains(view, "items_view") || strings.Contains(view, "INSERT") {
		t.Errorf("view: %s", view)
	}
	snapshot, err := e.OpenSnapshot(t.Context(), schema, true)
	if err != nil {
		t.Fatal(err)
	}
	defer snapshot.Close()
	if err := export.WriteSQL(t.Context(), &strings.Builder{}, dialect, snapshot, schema, "absent", everything); err == nil {
		t.Error("a missing table was exported")
	}
}

// Streams checks the export of query results. The engine has to be read-only.
func Streams(t *testing.T, e engine.Engine, schema string, attacks ...string) {
	t.Helper()
	query := func(sql string) (string, error) {
		session := Session(t, e, schema, 1)
		var b strings.Builder
		err := export.WriteQuery(t.Context(), &b, session, sql, export.CSV{Delimiter: ","})
		return b.String(), err
	}
	got, err := query("SELECT id, name, data FROM items ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	Equal(t, "query", got, "id,name,data\r\n1,Alpha,\r\n2,beta,\r\n3,\"\",\r\n4,,\r\n5,100%_\\,\r\n6,,\\x"+strings.Repeat("ab", 100)+"\r\n")
	if got, err := query("SELECT id FROM items WHERE id > 100"); err != nil || got != "id\r\n" {
		t.Errorf("no rows: %q %v", got, err)
	}
	for _, sql := range append(attacks, "SELECT absent FROM items", "DELETE FROM items", "DROP TABLE items") {
		if got, err := query(sql); err == nil {
			t.Errorf("%s returned %q", sql, got)
		}
	}
	if got, err := query("SELECT count(*) FROM items"); err != nil || !strings.HasSuffix(got, "\r\n6\r\n") {
		t.Errorf("changed: %q %v", got, err)
	}
}
