-- +goose Up
ALTER TABLE social_artifacts ADD COLUMN published_at TIMESTAMPTZ NULL;

-- +goose Down
ALTER TABLE social_artifacts DROP COLUMN IF EXISTS published_at;
