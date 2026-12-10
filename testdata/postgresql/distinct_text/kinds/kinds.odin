// The project's own types for a document's digest, which the case's
// column_types declares its digest columns as, and for a query's name, which
// its query_name_type declares Query_Error's query_name as.
package postgresql_distinct_text_kinds

// Digest is a document's SHA-256, as lowercase hexadecimal text.
Digest :: distinct string

// Query_Name is the name of a query in the project's SQL files.
Query_Name :: distinct string
