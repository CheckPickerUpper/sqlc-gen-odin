-- name: GetAuthorByName :one
-- Runs on the runtime of the error_codes case's package, whose failures carry codes.
SELECT id, name FROM authors
WHERE name = ?;

-- name: ListAuthorsAfter :many
SELECT id, name FROM authors
WHERE id > ?
ORDER BY id;

-- name: RenameAuthor :exec
UPDATE authors SET name = ?
WHERE id = ?;
