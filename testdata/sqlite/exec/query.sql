-- name: CreateAuthor :exec
INSERT INTO authors (name, rating) VALUES (?, ?);
