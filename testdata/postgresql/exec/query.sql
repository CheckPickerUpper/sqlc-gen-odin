-- name: CreateAuthor :exec
INSERT INTO authors (name, rating) VALUES ($1, $2);
