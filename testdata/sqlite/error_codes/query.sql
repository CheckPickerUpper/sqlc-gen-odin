-- name: GetAuthor :one
SELECT id, name FROM authors
WHERE id = ?;
-- name: ListAuthors :many
SELECT id, name FROM authors
ORDER BY name;
-- name: CreateAuthor :exec
INSERT INTO authors (name) VALUES (?);
-- name: DeleteAuthorsNamed :execrows
DELETE FROM authors WHERE name = ?;
