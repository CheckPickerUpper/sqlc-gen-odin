-- name: ListAuthorNames :many
-- Reads a text column and a nullable text column on every row.
SELECT id, name, nickname FROM authors
ORDER BY id;

-- name: GetAuthorStanding :one
-- Reads a text column and a nullable text column before a boolean one.
SELECT name, nickname, active FROM authors
WHERE id = ?;

-- name: ListAuthorMagnitudes :many
-- Computes abs(score) as SQLite steps to each row, which fails for the
-- smallest integer.
SELECT id, name, CAST(abs(score) AS INTEGER) AS magnitude FROM authors
ORDER BY id;
