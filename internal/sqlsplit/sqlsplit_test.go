package sqlsplit

import (
	"slices"
	"strings"
	"testing"

	"github.com/pm6422/luix-db-admin/internal/engine"
)

func TestSplit(t *testing.T) {
	all := []string{engine.Postgres, engine.MySQL, engine.SQLite}
	for _, tc := range []struct {
		dialects []string
		script   string
		want     []string
	}{
		{all, "", nil},
		{all, " ; -- nothing\n;/* ; */", nil},
		{all, "SELECT 1; SELECT 2;", []string{"SELECT 1", "SELECT 2"}},
		{all, "-- first; \nSELECT 1 -- a;b\n + 2 /* ; */ ; /* c */ SELECT 3 -- end", []string{"SELECT 1 -- a;b\n + 2", "SELECT 3"}},
		{all, "SELECT 'a;''b;', \"c;\"\"d\"; SELECT 2", []string{"SELECT 'a;''b;', \"c;\"\"d\"", "SELECT 2"}},
		{all, "SELECT 'never closed; SELECT 2", []string{"SELECT 'never closed; SELECT 2"}},
		{all, "SELECT '😀;表'; SELECT 表", []string{"SELECT '😀;表'", "SELECT 表"}},
		{[]string{engine.MySQL, engine.SQLite}, "SELECT `a;b`; SELECT 2", []string{"SELECT `a;b`", "SELECT 2"}},

		{[]string{engine.Postgres}, `SELECT 'a\'; SELECT E'a\';b'; SELECT 3`, []string{`SELECT 'a\'`, `SELECT E'a\';b'`, "SELECT 3"}},
		{[]string{engine.Postgres}, "SELECT $$a;b$$, $x$ $$;$y$; $x$; SELECT a$1; SELECT $1", []string{"SELECT $$a;b$$, $x$ $$;$y$; $x$", "SELECT a$1", "SELECT $1"}},
		{[]string{engine.Postgres}, "/* a /* b; */ ; */ SELECT 1; SELECT 2", []string{"SELECT 1", "SELECT 2"}},
		{[]string{engine.Postgres}, "CREATE RULE r AS ON INSERT TO t DO (DELETE FROM a; DELETE FROM b); SELECT 1", []string{"CREATE RULE r AS ON INSERT TO t DO (DELETE FROM a; DELETE FROM b)", "SELECT 1"}},
		{[]string{engine.Postgres}, "CREATE OR REPLACE FUNCTION f() RETURNS int BEGIN ATOMIC SELECT CASE WHEN true THEN 1 END; SELECT 2; END; SELECT 3",
			[]string{"CREATE OR REPLACE FUNCTION f() RETURNS int BEGIN ATOMIC SELECT CASE WHEN true THEN 1 END; SELECT 2; END", "SELECT 3"}},
		{[]string{engine.Postgres}, "BEGIN; SELECT 1; END; SELECT 2", []string{"BEGIN", "SELECT 1", "END", "SELECT 2"}},

		{[]string{engine.MySQL}, `SELECT 'a\';b', "c\";d"; SELECT 2`, []string{`SELECT 'a\';b', "c\";d"`, "SELECT 2"}},
		{[]string{engine.MySQL}, "SELECT 1--1; # comment ; '\nSELECT 2", []string{"SELECT 1--1", "SELECT 2"}},
		{[]string{engine.MySQL}, "DELIMITER $$\nCREATE PROCEDURE p() BEGIN SELECT 1; END$$\ndelimiter ;\nSELECT 2;", []string{"CREATE PROCEDURE p() BEGIN SELECT 1; END", "SELECT 2"}},
		{[]string{engine.MySQL}, "/*!40101 SET NAMES utf8 */; SELECT 1", []string{"/*!40101 SET NAMES utf8 */", "SELECT 1"}},

		{[]string{engine.SQLite}, "SELECT [a;b]; SELECT 2", []string{"SELECT [a;b]", "SELECT 2"}},
		{[]string{engine.SQLite}, "CREATE TEMP TRIGGER t AFTER INSERT ON a BEGIN SELECT CASE WHEN 1 THEN 2 END; DELETE FROM b; END; SELECT 1",
			[]string{"CREATE TEMP TRIGGER t AFTER INSERT ON a BEGIN SELECT CASE WHEN 1 THEN 2 END; DELETE FROM b; END", "SELECT 1"}},
		{[]string{engine.SQLite}, "CREATE TABLE trigger_log (a); SELECT 1", []string{"CREATE TABLE trigger_log (a)", "SELECT 1"}},
	} {
		for _, dialect := range tc.dialects {
			var got []string
			for _, s := range Split(dialect, tc.script) {
				got = append(got, s.SQL)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("%s: %s\n got %q\nwant %q", dialect, tc.script, got, tc.want)
			}
		}
	}
}

func TestDescribe(t *testing.T) {
	for script, want := range map[string]struct {
		danger string
		writes bool
	}{
		"DROP TABLE a":                        {"DROP", false},
		"-- c\ndrop table a":                  {"DROP", false},
		"ALTER TABLE a DROP COLUMN b":         {"DROP", false},
		"TRUNCATE a":                          {"TRUNCATE", false},
		"DELETE FROM a":                       {"DELETE without WHERE", true},
		"DELETE FROM a WHERE b":               {"", true},
		"UPDATE a SET b = 1":                  {"UPDATE without WHERE", true},
		"UPDATE a SET b = (SELECT 1 WHERE 2)": {"UPDATE without WHERE", true},
		"UPDATE a SET b = (SELECT 1) WHERE 2": {"", true},
		"UPDATE a SET b = 'WHERE'":            {"UPDATE without WHERE", true},
		"WITH x AS (DELETE FROM a RETURNING *) SELECT * FROM x WHERE 1": {"DELETE without WHERE", true},
		"WITH x AS (SELECT 1) DELETE FROM a WHERE b":                    {"", true},
		"EXPLAIN ANALYZE DELETE FROM a":                                 {"DELETE without WHERE", true},
		"SELECT * FROM a FOR UPDATE":                                    {"", false},
		"WITH x AS (SELECT 1) SELECT * FROM x FOR UPDATE":               {"", false},
		"INSERT INTO a VALUES (1) ON CONFLICT (b) DO UPDATE SET c = 1":  {"", true},
		"CREATE TABLE a (b int REFERENCES c ON DELETE CASCADE)":         {"", false},
		"SELECT 'DROP TABLE a'":                                         {"", false},
		"SELECT \"drop\" FROM a":                                        {"", false},
	} {
		got := Split(engine.Postgres, script)[0]
		if got.Danger != want.danger || got.Writes != want.writes {
			t.Errorf("%s: got %q %v", script, got.Danger, got.Writes)
		}
	}
	if s := Split(engine.MySQL, "/*!50000 DROP TABLE a */")[0]; s.Danger != "DROP" {
		t.Errorf("executable comment: %+v", s)
	}
}

func TestLines(t *testing.T) {
	var lines []int
	for _, s := range Split(engine.Postgres, "\n-- c\nSELECT 1;\n\nSELECT\n2; SELECT 3") {
		lines = append(lines, s.Line)
	}
	if !slices.Equal(lines, []int{3, 5, 6}) {
		t.Error(lines)
	}
}

// Whatever the script is, nothing gets lost or reordered, and the splitter ends.
func FuzzSplit(f *testing.F) {
	for _, seed := range []string{"SELECT 'a;' ; $x$ ; $x$", "/* /* */ ; */ [a]", "DELIMITER //\na;b//", "CREATE TRIGGER BEGIN ; END;", "E'\\';'", "`", "\xff;\x00"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, script string) {
		for _, dialect := range []string{engine.Postgres, engine.MySQL, engine.SQLite} {
			rest := script
			for _, s := range Split(dialect, script) {
				i := strings.Index(rest, s.SQL)
				if i < 0 || s.SQL == "" {
					t.Fatalf("%s: %q is not in the rest of %q", dialect, s.SQL, script)
				}
				rest = rest[i+len(s.SQL):]
			}
		}
	})
}
