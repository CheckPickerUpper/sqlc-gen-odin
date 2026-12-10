-- name: InsertPassageVector :exec
INSERT INTO passage_vec (passage_row_id, model_revision_text, embedding)
VALUES (?, ?, ?);

-- name: FindPassagesByMeaning :many
SELECT passage_row_id, distance
FROM passage_vec
WHERE embedding MATCH sqlc.arg(query_embedding)
ORDER BY distance
LIMIT sqlc.arg(match_limit);

-- name: ReadPassageVector :one
SELECT embedding AS vector_bytes
FROM passage_vec
WHERE passage_row_id = ?;

-- name: ReadMeasurement :one
SELECT embedding FROM measurements LIMIT 1;
