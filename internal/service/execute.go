package service

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/pm6422/luix-go/id"

	"github.com/pm6422/luix-db-admin/internal/engine"
	"github.com/pm6422/luix-db-admin/internal/sqlsplit"
)

const (
	maxStatements = 5000
	maxChanges    = 1000
)

var (
	// ErrReadOnly means that something was to be changed on a read-only connection.
	ErrReadOnly = errors.New("this connection is read-only")

	errCancelled = errors.New("cancelled")
)

// Danger is a statement that needs a confirmation.
type Danger struct {
	Line   int    `json:"line"`
	Reason string `json:"reason"`
	SQL    string `json:"sql"`
}

// ConfirmError lists what the user has to confirm before a script runs.
type ConfirmError struct{ Statements []Danger }

func (e *ConfirmError) Error() string { return "a confirmation is needed" }

// Started is the first event of an execution. Its id is needed to cancel it.
type Started struct {
	Type       string `json:"type"`
	ID         string `json:"id"`
	Statements int    `json:"statements"`
}

// StatementResult is the event after each statement.
type StatementResult struct {
	Type       string `json:"type"`
	Index      int    `json:"index"`
	SQL        string `json:"sql"`
	Line       int    `json:"line"` // in the script
	DurationMs int64  `json:"durationMs"`
	*engine.Result
	Error *engine.StatementError `json:"error"`
}

// Ended is the last event.
type Ended struct {
	Type       string `json:"type"`
	Status     string `json:"status"`
	RolledBack bool   `json:"rolledBack"` // a transaction was still open
	NotRun     int    `json:"notRun"`
}

// How an execution ends.
const (
	StatusOK        = "ok"
	StatusFailed    = "failed"
	StatusCancelled = "cancelled"
)

type execution struct {
	connection string
	user       string
	cancel     context.CancelCauseFunc
}

// Execute runs a script on a connection of its own until the first error, and passes an event to
// emit after each statement. An error is only returned when nothing was emitted yet.
func (s *Service) Execute(ctx context.Context, user string, at Location, script string, confirmed bool, emit func(event any)) error {
	opened, target, err := s.open(ctx, at.Connection, at.Database)
	if err != nil {
		return err
	}
	statements := sqlsplit.Split(target.Engine, script)
	if len(statements) == 0 {
		return engine.Invalid("There is no statement to run")
	}
	if len(statements) > maxStatements {
		return engine.Invalid("The script has more than %d statements", maxStatements)
	}
	if !confirmed && !target.ReadOnly {
		var dangers []Danger
		for _, statement := range statements {
			if statement.Danger != "" {
				dangers = append(dangers, Danger{Line: statement.Line, Reason: statement.Danger, SQL: shorten(statement.SQL, 300)})
			}
		}
		if len(dangers) > 0 {
			return &ConfirmError{dangers}
		}
	}

	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	session, err := openSession(ctx, opened, target, at, engine.SessionOptions{MaxRows: s.maxRows})
	if err != nil {
		return err
	}
	defer session.Close()

	started := Started{Type: "start", ID: id.NextIDString(), Statements: len(statements)}
	s.mu.Lock()
	s.running[started.ID] = execution{user: user, connection: at.Connection, cancel: cancel}
	s.mu.Unlock()
	finish := func() {
		s.mu.Lock()
		delete(s.running, started.ID)
		s.mu.Unlock()
	}
	defer finish()
	emit(started)

	begin := time.Now()
	end := Ended{Type: "end", Status: StatusOK}
	entry := historyEntry{user: user, at: at, source: SourceEditor, sql: script}
	inTransaction := false // as far as the statements show
	for i, statement := range statements {
		if text := strings.ToLower(statement.SQL); statement.Verb == "DROP" && strings.Contains(text, "database") {
			s.pool.Release(at.Connection, func(database string) bool {
				return database != target.Database && strings.Contains(text, strings.ToLower(database))
			})
		}
		event := s.runStatement(ctx, session, statement)
		event.Index = i
		if event.Result != nil {
			for _, set := range event.Sets {
				entry.rows += int64(len(set.Rows))
			}
			if event.Affected != nil {
				entry.rows += *event.Affected
			}
		}
		if event.Error != nil {
			end.Status, end.NotRun, entry.err = StatusFailed, len(statements)-i-1, event.Error.Error()
			if ctx.Err() != nil {
				end.Status = StatusCancelled
			}
		}
		emit(event)
		if event.Error != nil {
			break
		}
		switch {
		case statement.Verb == "BEGIN" || statement.Verb == "START":
			inTransaction = true
		case slices.Contains([]string{"COMMIT", "ROLLBACK", "END"}, statement.Verb):
			inTransaction = false
		}
	}
	end.RolledBack = !target.ReadOnly && (ctx.Err() != nil && inTransaction || ctx.Err() == nil && session.InTransaction(ctx))
	entry.status, entry.duration = end.Status, time.Since(begin)
	s.record(ctx, entry)
	finish() // before the browser learns of the end, so that it cannot cancel any more
	emit(end)
	return nil
}

func (s *Service) runStatement(ctx context.Context, session engine.Session, statement engine.Statement) StatementResult {
	event := StatementResult{Type: "result", SQL: shorten(statement.SQL, 2000), Line: statement.Line}
	limited, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	begin := time.Now()
	result, err := session.Run(limited, statement)
	event.DurationMs = time.Since(begin).Milliseconds()
	if err == nil {
		event.Result = result
		if len(result.Sets) > 0 {
			event.SQL = statement.SQL // complete, because the result can be exported
		}
		return event
	}
	var failure *engine.StatementError
	switch {
	case ctx.Err() != nil:
		failure = &engine.StatementError{Message: "Cancelled"}
	case limited.Err() != nil:
		failure = &engine.StatementError{Message: "Stopped after " + s.timeout.String() + " (QUERY_TIMEOUT_SEC)"}
	case errors.As(err, &failure):
		if failure.Line > 0 {
			failure.Line += statement.Line - 1
		}
	default:
		failure = &engine.StatementError{Message: err.Error()}
	}
	event.Error = failure
	return event
}

// openSession connects within the usual time limit, but the session may last longer.
func openSession(ctx context.Context, e engine.Engine, target engine.Target, at Location, options engine.SessionOptions) (engine.Session, error) {
	options.Schema = at.Schema
	if target.Engine == engine.MySQL {
		options.Schema = at.Database
	}
	limited, cancel := context.WithTimeout(ctx, engine.ConnectTimeout)
	defer cancel()
	session, err := e.OpenSession(limited, options)
	if err != nil && limited.Err() != nil {
		err = limited.Err()
	}
	return session, err
}

// Cancel stops an execution of the same user.
func (s *Service) Cancel(user, execution string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	found, ok := s.running[execution]
	if !ok || found.user != user {
		return engine.ErrNotFound
	}
	found.cancel(errCancelled)
	return nil
}

// Columns lists the columns of all tables, for completion.
func (s *Service) Columns(ctx context.Context, at Location) (map[string][]string, error) {
	return run(ctx, s, at, func(ctx context.Context, e engine.Engine, schema string) (map[string][]string, error) {
		return e.Columns(ctx, schema)
	})
}

// PreviewChanges returns the statements that ApplyChanges would execute.
func (s *Service) PreviewChanges(ctx context.Context, at Location, table string, changes []engine.Change) ([]string, error) {
	built, err := s.buildChanges(ctx, at, table, changes)
	out := make([]string, len(built))
	for i, b := range built {
		out[i] = b.Preview
	}
	return out, err
}

func (s *Service) buildChanges(ctx context.Context, at Location, table string, changes []engine.Change) ([]engine.BuiltChange, error) {
	if len(changes) == 0 || len(changes) > maxChanges {
		return nil, engine.Invalid("Between 1 and %d rows can be changed at once", maxChanges)
	}
	target, err := s.find(ctx, at.Connection)
	if err != nil {
		return nil, err
	}
	if target.ReadOnly {
		return nil, ErrReadOnly
	}
	return run(ctx, s, at, func(ctx context.Context, e engine.Engine, schema string) ([]engine.BuiltChange, error) {
		return e.BuildChanges(ctx, engine.TableRef{Schema: schema, Name: table}, changes)
	})
}

// ApplyChanges changes rows of a table: all of them or none.
func (s *Service) ApplyChanges(ctx context.Context, user string, at Location, table string, changes []engine.Change) error {
	built, err := s.buildChanges(ctx, at, table, changes)
	if err != nil {
		return err
	}
	statements := make([]string, len(built))
	for i, b := range built {
		statements[i] = b.SQL
	}
	return s.write(ctx, at, historyEntry{user: user, at: at, source: SourceRowEdit, sql: strings.Join(statements, ";\n") + ";", rows: int64(len(built))},
		func(ctx context.Context, session engine.Session) error { return engine.Apply(ctx, session, built) })
}

// CreateDatabase creates a database on the server of a connection.
func (s *Service) CreateDatabase(ctx context.Context, user, key, name string) error {
	at := Location{Connection: key}
	opened, target, err := s.open(ctx, key, "")
	if err != nil {
		return err
	}
	statement, err := opened.CreateDatabase(name)
	if err != nil {
		return err
	}
	if target.ReadOnly {
		return ErrReadOnly
	}
	return s.write(ctx, at, historyEntry{user: user, at: at, source: SourceCreateDatabase, sql: statement},
		func(ctx context.Context, session engine.Session) error {
			_, err := session.Exec(ctx, statement)
			return err
		})
}

// DropDatabase deletes a database on the server of a connection.
func (s *Service) DropDatabase(ctx context.Context, user, key, name string, force bool) error {
	at := Location{Connection: key}
	opened, target, err := s.open(ctx, key, "")
	if err != nil {
		return err
	}
	statement, err := opened.DropDatabase(name, force)
	if err != nil {
		return err
	}
	if target.ReadOnly {
		return ErrReadOnly
	}
	if name == target.Database || target.Database == "" && target.Engine == engine.Postgres && name == "postgres" {
		return engine.Invalid("This connection starts in %q. Choose another database in its settings first.", name)
	}
	s.pool.Release(key, func(database string) bool { return database == name })
	return s.write(ctx, at, historyEntry{user: user, at: at, source: SourceDropDatabase, sql: statement},
		func(ctx context.Context, session engine.Session) error {
			_, err := session.Exec(ctx, statement)
			return err
		})
}

// write runs f on a session for editing and records what happened.
func (s *Service) write(ctx context.Context, at Location, entry historyEntry, f func(context.Context, engine.Session) error) error {
	opened, target, err := s.open(ctx, at.Connection, at.Database)
	if err != nil {
		return err
	}
	session, err := openSession(ctx, opened, target, at, engine.SessionOptions{Edit: true})
	if err != nil {
		return err
	}
	defer session.Close()
	limited, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	begin := time.Now()
	err = f(limited, session)
	if err != nil && limited.Err() != nil {
		err = limited.Err()
	}
	entry.status, entry.duration = StatusOK, time.Since(begin)
	if err != nil {
		entry.status, entry.err, entry.rows = StatusFailed, err.Error(), 0
	}
	s.record(ctx, entry)
	return err
}

func shorten(text string, limit int) string {
	runes := 0
	for i := range text {
		if runes++; runes > limit {
			return text[:i] + "…"
		}
	}
	return text
}
