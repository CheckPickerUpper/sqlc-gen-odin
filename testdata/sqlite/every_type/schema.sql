CREATE TABLE samples (
  whole INTEGER NOT NULL,
  big_whole BIGINT NOT NULL,
  fraction REAL NOT NULL,
  precise DOUBLE PRECISION NOT NULL,
  flag BOOLEAN NOT NULL,
  label TEXT NOT NULL,
  short_label VARCHAR(20) NOT NULL,
  payload BLOB NOT NULL,
  maybe_whole INTEGER,
  maybe_fraction REAL,
  maybe_flag BOOLEAN,
  maybe_label TEXT,
  maybe_payload BLOB
);
