package store

import (
	"os"
	"path/filepath"
	"testing"

	dbadmin "github.com/pm6422/luix-db-admin"
)

func TestOpenAndMigrate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new folder", "50% #1?.db") // characters with a meaning in a URL
	for range 2 {                                                  // the second start finds everything in place
		conn, err := Open(t.Context(), path)
		if err != nil {
			t.Fatal(err)
		}
		if err := Migrate(t.Context(), conn, dbadmin.Migrations); err != nil {
			t.Fatal(err)
		}
		for _, file := range []string{path, path + "-wal"} {
			info, err := os.Stat(file)
			if err != nil {
				t.Fatal(err)
			}
			if perm := info.Mode().Perm(); perm != 0o600 {
				t.Errorf("%s has permissions %o", filepath.Base(file), perm)
			}
		}
		_ = conn.Close()
	}
}
