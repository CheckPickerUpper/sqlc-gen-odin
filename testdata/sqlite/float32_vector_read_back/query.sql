-- name: ReadPassageVector :one
SELECT embedding FROM passage_vec WHERE passage_row_id = ?;
