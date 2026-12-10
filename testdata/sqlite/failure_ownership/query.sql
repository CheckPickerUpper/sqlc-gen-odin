-- name: FindAuthor :one
-- Takes a parameter of every representation the SQLite writers bind.
SELECT id, name FROM authors
WHERE id = ? AND name = ? AND photo = ? AND rating = ? AND active = ? AND nickname IS ?;

-- name: ListAuthorNames :many
-- Reads a text column and a nullable text column on every row.
SELECT id, name, nickname FROM authors
ORDER BY id;

-- name: GetAuthorStanding :one
-- Reads two text columns before a boolean one.
SELECT name, nickname, active FROM authors
WHERE id = ?;
