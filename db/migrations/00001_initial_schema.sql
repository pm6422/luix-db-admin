-- +goose Up
-- Times are UTC text.

-- Accounts (luix-go account/sqlitestore).
CREATE TABLE app_user (
    id TEXT PRIMARY KEY,
    oidc_sub TEXT NOT NULL UNIQUE,
    email TEXT,
    display_name TEXT,
    picture_url TEXT,
    enabled INTEGER NOT NULL DEFAULT 1,
    time_zone_id TEXT,
    time_format_id TEXT DEFAULT '24H',
    last_login_at TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE INDEX idx_app_user_email ON app_user (LOWER(email));

CREATE TABLE app_user_role (
    user_id TEXT NOT NULL REFERENCES app_user(id) ON DELETE CASCADE,
    role TEXT NOT NULL,
    PRIMARY KEY (user_id, role)
);

CREATE INDEX idx_app_user_role_role ON app_user_role (role);

-- Browser sessions (scs/sqlite3store).
CREATE TABLE sessions (
    token TEXT PRIMARY KEY,
    data BLOB NOT NULL,
    expiry REAL NOT NULL
);

CREATE INDEX idx_sessions_expiry ON sessions (expiry);

-- +goose Down
DROP TABLE sessions;
DROP TABLE app_user_role;
DROP TABLE app_user;
