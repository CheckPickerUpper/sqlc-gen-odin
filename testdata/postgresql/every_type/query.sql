-- name: ListSamples :many
SELECT * FROM samples;

-- name: InsertSample :exec
INSERT INTO samples (
  small_value, integer_value, big_value, real_value, double_value, flag, label, short_label, code, payload,
  maybe_small, maybe_integer, maybe_big, maybe_real, maybe_double, maybe_flag, maybe_label, maybe_payload
) VALUES (
  $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18
);
