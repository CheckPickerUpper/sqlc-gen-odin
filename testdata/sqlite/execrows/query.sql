-- name: DeleteAuthorsNamed :execrows
DELETE FROM authors WHERE name = ?;
