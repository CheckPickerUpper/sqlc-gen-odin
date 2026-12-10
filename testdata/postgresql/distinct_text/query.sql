-- name: GetDocument :one
SELECT digest, previous_digest, title FROM documents
WHERE id = $1;

-- name: ListDocumentsWithDigest :many
SELECT id, digest, previous_digest FROM documents
WHERE digest = $1;

-- name: AddDocument :exec
INSERT INTO documents (digest, previous_digest, title) VALUES ($1, $2, $3);
