-- +goose Up
ALTER TABLE projects ADD COLUMN IF NOT EXISTS template_slug TEXT;

-- +goose Down
ALTER TABLE projects DROP COLUMN IF EXISTS template_slug;
