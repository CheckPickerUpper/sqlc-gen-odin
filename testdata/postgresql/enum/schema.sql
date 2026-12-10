CREATE TYPE book_status AS ENUM ('draft', 'in-review', 'published');

CREATE TABLE books (
  id bigserial PRIMARY KEY,
  title text NOT NULL,
  status book_status NOT NULL,
  previous_status book_status
);
