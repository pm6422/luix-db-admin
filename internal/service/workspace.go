package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/pm6422/luix-db-admin/internal/db"
	"github.com/pm6422/luix-db-admin/internal/engine"
)

// Tab is an open table, or a query, which has an id.
type Tab struct {
	Database string `json:"database"`
	Schema   string `json:"schema"`
	Name     string `json:"name"`
	Query    string `json:"query,omitempty"`
	SQL      string `json:"sql,omitempty"`
	Unsaved  bool   `json:"unsaved,omitempty"` // the SQL is neither in the history nor saved
}

// Tabs returns what a user has open for a connection.
func (s *Service) Tabs(ctx context.Context, user, connection string) ([]Tab, error) {
	tabs := []Tab{}
	stored, err := s.queries.GetTabs(ctx, db.GetTabsParams{UserID: user, ConnectionKey: connection})
	if errors.Is(err, sql.ErrNoRows) {
		return tabs, nil
	}
	if err == nil {
		err = json.Unmarshal([]byte(stored), &tabs)
	}
	return tabs, err
}

// SaveTabs replaces what a user has open for a connection.
func (s *Service) SaveTabs(ctx context.Context, user, connection string, tabs []Tab) error {
	if _, err := s.find(ctx, connection); errors.Is(err, engine.ErrNotFound) {
		return err
	}
	if tabs == nil {
		tabs = []Tab{}
	}
	stored, err := json.Marshal(tabs)
	if err != nil {
		return err
	}
	return s.queries.SaveTabs(ctx, db.SaveTabsParams{
		UserID: user, ConnectionKey: connection, Tabs: string(stored), UpdatedAt: time.Now().UTC().Format(timeLayout),
	})
}
