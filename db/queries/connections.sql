-- name: ListConnections :many
SELECT * FROM db_connection ORDER BY name;

-- name: GetConnection :one
SELECT * FROM db_connection WHERE id = ?;

-- name: InsertConnection :exec
INSERT INTO db_connection (
    id, name, engine, host, port, username, password_encrypted, database_name, file_path,
    tls_mode, tls_ca, read_only, color, created_at, updated_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: UpdateConnection :exec
UPDATE db_connection SET
    name = ?, engine = ?, host = ?, port = ?, username = ?, password_encrypted = ?, database_name = ?, file_path = ?,
    tls_mode = ?, tls_ca = ?, read_only = ?, color = ?, updated_at = ?
WHERE id = ?;

-- name: DeleteConnection :execrows
DELETE FROM db_connection WHERE id = ?;

-- name: ListPresetChanges :many
SELECT * FROM preset_change;

-- name: SavePresetChange :exec
INSERT INTO preset_change (connection_key, name, database_name, read_only, color, updated_at)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT (connection_key) DO UPDATE SET
    name = excluded.name, database_name = excluded.database_name, read_only = excluded.read_only,
    color = excluded.color, updated_at = excluded.updated_at;
