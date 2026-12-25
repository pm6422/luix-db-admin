-- +goose Up
-- What users ran. Values of edited rows are not stored.
CREATE TABLE query_history (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES app_user(id) ON DELETE CASCADE,
    connection_key TEXT NOT NULL,
    database_name TEXT NOT NULL DEFAULT '',
    source TEXT NOT NULL,
    sql_text TEXT NOT NULL,
    status TEXT NOT NULL,
    row_count INTEGER NOT NULL DEFAULT 0,
    duration_ms INTEGER NOT NULL DEFAULT 0,
    error TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL
);

CREATE INDEX idx_query_history_user ON query_history (user_id, connection_key, created_at);
CREATE INDEX idx_query_history_created ON query_history (created_at);

CREATE TABLE saved_query (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES app_user(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    engine TEXT NOT NULL,
    sql_text TEXT NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE INDEX idx_saved_query_user ON saved_query (user_id, name);

-- +goose Down
DROP TABLE saved_query;
DROP TABLE query_history;
