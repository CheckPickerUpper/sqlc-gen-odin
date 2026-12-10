-- name: InsertPassageVector :exec
INSERT INTO passage_vec (passage_row_id, model_revision_text, embedding)
VALUES (?, ?, ?);

-- name: FindPassagesByMeaning :many
SELECT passage_row_id, distance
FROM passage_vec
WHERE embedding MATCH sqlc.arg(query_embedding)
  AND model_revision_text = sqlc.arg(model_revision_text)
ORDER BY distance
LIMIT sqlc.arg(match_limit);
