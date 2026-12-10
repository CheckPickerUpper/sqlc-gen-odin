-- name: GetAuthorNickname :one
-- Runs on the runtime of the counted_reads case's package.
SELECT name, nickname FROM authors
WHERE id = ?;

-- name: ListActiveAuthors :many
SELECT id, name, nickname FROM authors
WHERE active = 1
ORDER BY id;
