CREATE TABLE authors (
  id INTEGER PRIMARY KEY,
  name TEXT NOT NULL,
  photo BLOB NOT NULL,
  rating REAL NOT NULL,
  active BOOLEAN NOT NULL,
  nickname TEXT
);
