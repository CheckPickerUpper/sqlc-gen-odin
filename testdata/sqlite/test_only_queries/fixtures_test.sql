-- name: CreateRatedAuthor :exec
-- Only tests write an author with a rating.
INSERT INTO authors (name, rating) VALUES (?, ?);
