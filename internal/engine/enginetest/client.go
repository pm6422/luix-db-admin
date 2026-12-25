package enginetest

import (
	"io"
	"testing"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/exec"
)

// Client runs a script with the client program in a container.
func Client(t *testing.T, c testcontainers.Container, script string, command string) {
	t.Helper()
	if err := c.CopyToContainer(t.Context(), []byte(script), "/tmp/script.sql", 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, err := c.Exec(t.Context(), []string{"sh", "-c", command + " < /tmp/script.sql"}, exec.Multiplexed())
	if err != nil {
		t.Fatal(err)
	}
	if code != 0 {
		text, _ := io.ReadAll(out)
		t.Fatalf("exit code %d: %.3000s", code, text)
	}
}
