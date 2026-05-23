-- +goose Up
ALTER TABLE users ADD COLUMN auth_provider VARCHAR(32) NOT NULL DEFAULT 'custom';

-- +goose Down
ALTER TABLE users DROP COLUMN auth_provider;
