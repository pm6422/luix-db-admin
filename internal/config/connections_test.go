package config

import (
	"strings"
	"testing"

	"github.com/pm6422/luix-db-admin/internal/engine"
)

func TestConnections(t *testing.T) {
	t.Setenv("CONNECTION_MAIN_DB_URL", "postgres://app@db.example:5433/my%20db?sslmode=require")
	t.Setenv("CONNECTION_MAIN_DB_PASSWORD", " p@ss/%41 ") // taken literally
	t.Setenv("CONNECTION_MAIN_DB_NAME", "Main")
	t.Setenv("CONNECTION_MAIN_DB_READ_ONLY", "true")
	t.Setenv("CONNECTION_FILE_URL", "sqlite:///databases/a%20b/x.db")
	t.Setenv("CONNECTION_MY_URL", "mysql://root:p%40ss@[::1]")
	got, problems := connections()
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	want := []Connection{
		{Key: "file", Name: "FILE", Target: engine.Target{Engine: engine.SQLite, FilePath: "/databases/a b/x.db"}},
		{Key: "main_db", Name: "Main", Target: engine.Target{Engine: engine.Postgres, Host: "db.example", Port: 5433, Username: "app",
			Password: " p@ss/%41 ", Database: "my db", TLSMode: "require", ReadOnly: true}},
		{Key: "my", Name: "MY", Target: engine.Target{Engine: engine.MySQL, Host: "::1", Port: 3306, Username: "root", Password: "p@ss", TLSMode: "disable"}},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("got %+v\nwant %+v", got[i], want[i])
		}
	}
}

func TestInvalidConnections(t *testing.T) {
	for _, raw := range []string{
		"postgres://u:topsecret@h:x/d", "postgres://u:topsecret@h/d?sslmode=prefer", "postgres:///d", "sqlite://databases/x.db", "oracle://u:topsecret@h",
	} {
		t.Setenv("CONNECTION_A_URL", raw)
		_, problems := connections()
		if len(problems) != 1 || strings.Contains(problems[0], "topsecret") {
			t.Errorf("%s: got %q", raw, problems)
		}
	}
}
