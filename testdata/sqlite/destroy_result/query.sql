-- name: GetAuthor :one
SELECT id, name FROM authors
WHERE id = ?;

-- name: ListAuthors :many
SELECT id, name FROM authors
ORDER BY name;

-- name: DeleteAuthor :exec
DELETE FROM authors
WHERE id = ?;
