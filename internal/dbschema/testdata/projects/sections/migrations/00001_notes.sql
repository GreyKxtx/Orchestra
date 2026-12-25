-- +goose Up
CREATE TABLE notes (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    body TEXT NOT NULL DEFAULT ''
);

-- +goose StatementBegin
CREATE TRIGGER notes_touch AFTER UPDATE ON notes BEGIN
    UPDATE notes SET body = new.body WHERE id = new.id;
END;
-- +goose StatementEnd

-- +goose Down
DROP TABLE notes;
