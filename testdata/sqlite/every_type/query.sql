-- name: ListSamples :many
SELECT * FROM samples;

-- name: InsertSample :exec
INSERT INTO samples (
  whole, big_whole, fraction, precise, flag, label, short_label, payload,
  maybe_whole, maybe_fraction, maybe_flag, maybe_label, maybe_payload
) VALUES (
  ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?
);
