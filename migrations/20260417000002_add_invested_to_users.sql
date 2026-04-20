-- +goose Up
ALTER TABLE users ADD COLUMN invested BOOLEAN NOT NULL DEFAULT FALSE;

-- +goose Down
ALTER TABLE users DROP COLUMN invested;
