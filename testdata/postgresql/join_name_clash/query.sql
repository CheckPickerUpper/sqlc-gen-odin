-- name: ListBooksWithAuthors :many
SELECT authors.id, authors.name, books.id, books.name
FROM books
JOIN authors ON authors.id = books.author_id;
