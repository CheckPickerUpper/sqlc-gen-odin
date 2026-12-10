-- name: GetAuthorByName :one
-- Runs on the runtime of the runtime_owner case's package.
SELECT id, name, bio FROM authors
WHERE name = ?;

-- name: ListAuthorsWithBio :many
SELECT id, name, bio FROM authors
WHERE bio IS NOT NULL
ORDER BY id;

-- name: RenameAuthor :exec
UPDATE authors SET name = ?, bio = ?
WHERE id = ?;

-- name: DeleteAuthor :execrows
DELETE FROM authors
WHERE id = ?;
