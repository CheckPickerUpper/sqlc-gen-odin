-- name: GetAuthorBio :one
SELECT name, bio, birth_year FROM authors
WHERE id = ?;

-- name: SetAuthorBio :exec
UPDATE authors SET bio = ? WHERE id = ?;
