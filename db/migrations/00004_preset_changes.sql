-- +goose Up
-- What was changed in the interface about connections from the environment. Empty: as configured there.
CREATE TABLE preset_change (
    connection_key TEXT PRIMARY KEY,
    name TEXT NOT NULL DEFAULT '',
    database_name TEXT NOT NULL DEFAULT '',
    read_only INTEGER NOT NULL DEFAULT 0,
    color TEXT NOT NULL DEFAULT '',
    updated_at TEXT NOT NULL
);

-- +goose Down
DROP TABLE preset_change;
