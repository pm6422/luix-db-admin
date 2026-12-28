-- +goose Up
-- The tabs a user has open for a connection, as JSON, with the text of the queries.
CREATE TABLE workspace (
    user_id TEXT NOT NULL REFERENCES app_user(id) ON DELETE CASCADE,
    connection_key TEXT NOT NULL,
    tabs TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    PRIMARY KEY (user_id, connection_key)
);

-- +goose Down
DROP TABLE workspace;
