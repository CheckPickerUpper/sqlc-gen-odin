CREATE TABLE documents (
  id bigserial PRIMARY KEY,
  digest text NOT NULL,
  previous_digest text,
  title text NOT NULL
);
