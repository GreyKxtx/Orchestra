-- name: ListNotes :many
SELECT id, body FROM notes WHERE pinned = 1;

-- name: AddTag :exec
INSERT INTO tags (note_id, tag, color) VALUES (?, ?, ?);
