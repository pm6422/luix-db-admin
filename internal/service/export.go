package service

import (
	"bufio"
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/pm6422/luix-go/id"

	"github.com/pm6422/luix-db-admin/internal/engine"
	"github.com/pm6422/luix-db-admin/internal/export"
	"github.com/pm6422/luix-db-admin/internal/pool"
	"github.com/pm6422/luix-db-admin/internal/sqlsplit"
)

const (
	exportBuffer = 64 << 10
	// exportWait is how long a prepared export waits for its download.
	exportWait = time.Minute
)

// ExportForm says what to export: the result of SQL, else the table Name, else the whole schema.
type ExportForm struct {
	Location
	SQL       string          `json:"sql"`
	Name      string          `json:"name"`
	Filters   []engine.Filter `json:"filters"`
	Sort      []engine.Sort   `json:"sort"`
	Format    string          `json:"format"` // csv or sql
	CSV       export.CSV      `json:"csv"`
	Structure bool            `json:"structure"`
	Data      bool            `json:"data"`
}

func (f *ExportForm) check() error {
	switch {
	case f.Format == "csv":
		if f.SQL == "" && f.Name == "" {
			return engine.Invalid("A CSV file can contain only one table")
		}
		return f.CSV.Check()
	case f.Format != "sql" || f.SQL != "":
		return engine.Invalid("Unknown format %q", f.Format)
	case !f.Structure && !f.Data:
		return engine.Invalid("Please select the structure, the data or both")
	}
	return nil
}

// Export is a file that is being written while it is downloaded.
type Export struct {
	io.Reader
	Name   string
	user   string
	cancel func()
	timer  *time.Timer
}

// Close stops the export if it is not finished.
func (e *Export) Close() { e.cancel() }

// startWriter tells when something is about to be written.
type startWriter struct {
	io.Writer
	once    sync.Once
	started chan struct{}
}

func (w *startWriter) Write(p []byte) (int, error) {
	w.once.Do(func() { close(w.started) })
	return w.Writer.Write(p)
}

// PrepareExport starts an export and returns its id and file name once there is something to
// download. That way the user learns about most errors here, instead of from a broken download.
func (s *Service) PrepareExport(ctx context.Context, user string, form ExportForm) (key, name string, err error) {
	if err := form.check(); err != nil {
		return "", "", err
	}
	target, err := s.find(ctx, form.Connection)
	if err != nil {
		return "", "", err
	}
	if target.Engine == engine.Postgres && form.Database != "" {
		target.Database = form.Database
	}
	if form.SQL != "" {
		statements := sqlsplit.Split(target.Engine, form.SQL)
		if len(statements) != 1 {
			return "", "", engine.Invalid("Only the result of a single statement can be exported")
		}
		form.SQL = statements[0].SQL
	}
	target.ReadOnly = true // whatever is exported

	run, stop := context.WithCancel(context.WithoutCancel(ctx))
	reader, writer := io.Pipe()
	cancel := func() {
		stop()
		_ = reader.CloseWithError(context.Canceled)
	}
	unwatch := context.AfterFunc(ctx, cancel)
	started := &startWriter{Writer: writer, started: make(chan struct{})}
	failed := make(chan error, 1)
	go func() {
		out := bufio.NewWriterSize(started, exportBuffer)
		err := writeExport(run, out, target, form)
		if err == nil {
			err = out.Flush()
		}
		failed <- err
		_ = writer.CloseWithError(err) // nil means the end
	}()
	select {
	case <-started.started:
	case err = <-failed:
	}
	if err == nil && !unwatch() {
		err = ctx.Err()
	}
	if err != nil {
		cancel()
		return "", "", err
	}

	e := &Export{Reader: reader, Name: exportName(target, form), user: user, cancel: cancel}
	key = id.NextIDString()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.exports[key] = e
	e.timer = time.AfterFunc(exportWait, func() {
		if _, err := s.TakeExport(user, key); err == nil {
			cancel()
		}
	})
	return key, e.Name, nil
}

// TakeExport hands a prepared export over, once. The caller has to close it.
func (s *Service) TakeExport(user, key string) (*Export, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.exports[key]
	if !ok || e.user != user {
		return nil, engine.ErrNotFound
	}
	delete(s.exports, key)
	e.timer.Stop()
	return e, nil
}

func writeExport(ctx context.Context, w io.Writer, target engine.Target, form ExportForm) error {
	opened, err := pool.Open(target)
	if err != nil {
		return err
	}
	defer opened.Close()
	if form.SQL != "" {
		session, err := openSession(ctx, opened, target, form.Location, engine.SessionOptions{MaxRows: 1})
		if err != nil {
			return err
		}
		defer session.Close()
		return export.WriteQuery(ctx, w, session, form.SQL, form.CSV)
	}

	schema := form.Schema
	if target.Engine == engine.MySQL {
		schema = form.Database
	}
	limited, cancel := context.WithTimeout(ctx, engine.ConnectTimeout)
	snapshot, err := opened.OpenSnapshot(limited, schema, form.Format == "sql")
	if err != nil && limited.Err() != nil {
		err = limited.Err()
	}
	cancel()
	if err != nil {
		return err
	}
	defer snapshot.Close()
	rows := engine.StreamQuery{Table: engine.TableRef{Schema: schema, Name: form.Name}, Filters: form.Filters, Sort: form.Sort, Ordered: true}
	if form.Format == "csv" {
		return export.WriteTable(ctx, w, snapshot, rows, form.CSV)
	}
	script := export.Script{Title: strings.Join(exportPlace(target, form), " "), Structure: form.Structure, Data: form.Data}
	if form.Name != "" {
		script.Rows = &rows
	}
	return export.WriteSQL(ctx, w, target.Engine, snapshot, schema, form.Name, script)
}

func exportPlace(target engine.Target, form ExportForm) []string {
	database := form.Database
	if target.Engine == engine.SQLite {
		database = strings.TrimSuffix(filepath.Base(target.FilePath), filepath.Ext(target.FilePath))
	}
	parts := []string{}
	for _, part := range []string{database, form.Schema, form.Name} {
		if part != "" {
			parts = append(parts, part)
		}
	}
	return parts
}

func exportName(target engine.Target, form ExportForm) string {
	name := strings.Join(exportPlace(target, form), "-")
	if form.SQL != "" {
		name = "query"
	}
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`/\:*?"<>|`, r) || !unicode.IsPrint(r) {
			return '_'
		}
		return r
	}, name)
	return shorten(name, 100) + "-" + time.Now().Format("2006-01-02") + "." + form.Format
}

// closeExports stops what nobody has fetched yet.
func (s *Service) closeExports() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for key, e := range s.exports {
		e.timer.Stop()
		e.cancel()
		delete(s.exports, key)
	}
}

// IsStopped tells whether an export ended because nobody wanted it any more.
func IsStopped(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, io.ErrClosedPipe)
}
