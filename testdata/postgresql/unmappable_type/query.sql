-- name: GetEvent :one
SELECT id, happened_at FROM events
WHERE id = $1;
