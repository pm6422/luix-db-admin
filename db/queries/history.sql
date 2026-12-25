-- name: InsertHistory :exec
INSERT INTO query_history (
    id, user_id, connection_key, database_name, source, sql_text, status, row_count, duration_ms, error, created_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: ListHistory :many
SELECT * FROM query_history WHERE user_id = ? AND connection_key = ? ORDER BY created_at DESC, id DESC LIMIT 100;

-- name: ClearHistory :exec
DELETE FROM query_history WHERE user_id = ? AND connection_key = ?;

-- name: PurgeHistory :exec
DELETE FROM query_history WHERE created_at < ?;

-- name: ListSavedQueries :many
SELECT * FROM saved_query WHERE user_id = ? ORDER BY name COLLATE NOCASE, id;

-- name: InsertSavedQuery :exec
INSERT INTO saved_query (id, user_id, name, engine, sql_text, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?);

-- name: UpdateSavedQuery :execrows
UPDATE saved_query SET name = ?, engine = ?, sql_text = ?, updated_at = ? WHERE id = ? AND user_id = ?;

-- name: DeleteSavedQuery :execrows
DELETE FROM saved_query WHERE id = ? AND user_id = ?;
