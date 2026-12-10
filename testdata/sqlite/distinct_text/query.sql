-- name: GetDocument :one
SELECT digest, previous_digest, title FROM documents
WHERE id = ?;

-- name: ListDocumentsWithDigest :many
SELECT id, digest, previous_digest FROM documents
WHERE digest = ?;

-- name: AddDocument :exec
INSERT INTO documents (id, digest, previous_digest, title) VALUES (?, ?, ?, ?);
