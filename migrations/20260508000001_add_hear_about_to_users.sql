-- +goose Up
ALTER TABLE users ADD COLUMN hear_about VARCHAR(64) DEFAULT NULL;

-- +goose Down
ALTER TABLE users DROP COLUMN hear_about;
