-- name: GetAuthorBio :one
SELECT name, bio, birth_year FROM authors
WHERE id = $1;

-- name: SetAuthorBio :exec
UPDATE authors SET bio = $1 WHERE id = $2;
