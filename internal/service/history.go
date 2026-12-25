package service

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pm6422/luix-go/id"

	"github.com/pm6422/luix-db-admin/internal/engine"
	"github.com/pm6422/luix-db-admin/internal/store"
)

const (
	maxHistorySQL = 20_000
	maxSavedSQL   = 100_000
	// timeLayout sorts as text.
	timeLayout = "2006-01-02T15:04:05.000Z"
)

// Where an entry of the history comes from.
const (
	SourceEditor         = "editor"
	SourceRowEdit        = "row_edit"
	SourceCreateDatabase = "create_database"
	SourceDropDatabase   = "drop_database"
)

// HistoryEntry is one execution.
type HistoryEntry struct {
	ID         string `json:"id"`
	Database   string `json:"database"`
	Source     string `json:"source"`
	SQL        string `json:"sql"`
	Status     string `json:"status"`
	Rows       int64  `json:"rows"`
	DurationMs int64  `json:"durationMs"`
	Error      string `json:"error"`
	CreatedAt  string `json:"createdAt"`
}

type historyEntry struct {
	user        string
	at          Location
	source, sql string
	status, err string
	rows        int64
	duration    time.Duration
}

// record stores an entry, also when the browser has left. A failure must not hide the result.
func (s *Service) record(ctx context.Context, e historyEntry) {
	if s.retention == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	now := time.Now().UTC()
	err := s.queries.InsertHistory(ctx, store.InsertHistoryParams{
		ID: id.NextIDString(), UserID: e.user, ConnectionKey: e.at.Connection, DatabaseName: e.at.Database, Source: e.source,
		SqlText: shorten(e.sql, maxHistorySQL), Status: e.status, RowCount: e.rows, DurationMs: e.duration.Milliseconds(),
		Error: shorten(e.err, 1000), CreatedAt: now.Format(timeLayout),
	})
	if err == nil {
		err = s.queries.PurgeHistory(ctx, now.Add(-s.retention).Format(timeLayout))
	}
	if err != nil {
		slog.Error("Failed to store the query history.", "error", err)
	}
}

// History returns the latest entries of a user for a connection.
func (s *Service) History(ctx context.Context, user, connection string) ([]HistoryEntry, error) {
	rows, err := s.queries.ListHistory(ctx, store.ListHistoryParams{UserID: user, ConnectionKey: connection})
	out := make([]HistoryEntry, 0, len(rows))
	for _, r := range rows {
		out = append(out, HistoryEntry{
			ID: r.ID, Database: r.DatabaseName, Source: r.Source, SQL: r.SqlText, Status: r.Status, Rows: r.RowCount,
			DurationMs: r.DurationMs, Error: r.Error, CreatedAt: r.CreatedAt,
		})
	}
	return out, err
}

// ClearHistory deletes the entries of a user for a connection.
func (s *Service) ClearHistory(ctx context.Context, user, connection string) error {
	return s.queries.ClearHistory(ctx, store.ClearHistoryParams{UserID: user, ConnectionKey: connection})
}

// SavedQuery is a script that a user has kept.
type SavedQuery struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Engine string `json:"engine"`
	SQL    string `json:"sql"`
}

func (q *SavedQuery) check() error {
	q.Name = strings.TrimSpace(q.Name)
	switch {
	case q.Name == "" || utf8.RuneCountInString(q.Name) > 100:
		return engine.Invalid("Please enter a name of at most 100 characters")
	case strings.TrimSpace(q.SQL) == "":
		return engine.Invalid("There is nothing to save")
	case len(q.SQL) > maxSavedSQL:
		return engine.Invalid("The script is too long to be saved")
	case !slices.Contains([]string{engine.Postgres, engine.MySQL, engine.SQLite}, q.Engine):
		return engine.Invalid("Unknown database type %q", q.Engine)
	}
	return nil
}

// SavedQueries lists what a user has saved.
func (s *Service) SavedQueries(ctx context.Context, user string) ([]SavedQuery, error) {
	rows, err := s.queries.ListSavedQueries(ctx, user)
	out := make([]SavedQuery, 0, len(rows))
	for _, r := range rows {
		out = append(out, SavedQuery{ID: r.ID, Name: r.Name, Engine: r.Engine, SQL: r.SqlText})
	}
	return out, err
}

// SaveQuery stores a script; an empty id creates a new one.
func (s *Service) SaveQuery(ctx context.Context, user string, q SavedQuery) (SavedQuery, error) {
	if err := q.check(); err != nil {
		return q, err
	}
	now := time.Now().UTC().Format(timeLayout)
	if q.ID == "" {
		q.ID = id.NextIDString()
		return q, s.queries.InsertSavedQuery(ctx, store.InsertSavedQueryParams{
			ID: q.ID, UserID: user, Name: q.Name, Engine: q.Engine, SqlText: q.SQL, CreatedAt: now, UpdatedAt: now,
		})
	}
	n, err := s.queries.UpdateSavedQuery(ctx, store.UpdateSavedQueryParams{Name: q.Name, Engine: q.Engine, SqlText: q.SQL, UpdatedAt: now, ID: q.ID, UserID: user})
	return q, missing(n, err)
}

// DeleteSavedQuery deletes a script of a user.
func (s *Service) DeleteSavedQuery(ctx context.Context, user, query string) error {
	return missing(s.queries.DeleteSavedQuery(ctx, store.DeleteSavedQueryParams{ID: query, UserID: user}))
}

func missing(affected int64, err error) error {
	if err == nil && affected == 0 {
		return engine.ErrNotFound
	}
	return err
}
