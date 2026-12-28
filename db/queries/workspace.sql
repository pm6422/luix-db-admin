-- name: GetTabs :one
SELECT tabs FROM workspace WHERE user_id = ? AND connection_key = ?;

-- name: SaveTabs :exec
INSERT INTO workspace (user_id, connection_key, tabs, updated_at) VALUES (?, ?, ?, ?)
ON CONFLICT (user_id, connection_key) DO UPDATE SET tabs = excluded.tabs, updated_at = excluded.updated_at;

-- name: DeleteTabsOfConnection :exec
DELETE FROM workspace WHERE connection_key = ?;
