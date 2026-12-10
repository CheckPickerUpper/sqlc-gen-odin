-- name: ListBooksByStatus :many
SELECT id, title, status, previous_status FROM books
WHERE status = $1;

-- name: SetBookStatus :exec
UPDATE books SET status = $1, previous_status = $2 WHERE id = $3;
