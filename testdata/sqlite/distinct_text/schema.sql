CREATE TABLE documents (
  id INTEGER PRIMARY KEY,
  digest TEXT NOT NULL,
  previous_digest TEXT,
  title TEXT NOT NULL
);
