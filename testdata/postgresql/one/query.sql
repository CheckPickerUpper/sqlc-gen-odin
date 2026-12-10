-- name: GetAuthor :one
-- Finds one author by id.
SELECT id, name, age FROM authors
WHERE id = $1;
