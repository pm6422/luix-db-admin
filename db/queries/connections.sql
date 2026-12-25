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
