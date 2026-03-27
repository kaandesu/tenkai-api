-- +goose Up
ALTER TABLE landing_pages
  ADD COLUMN status TEXT NOT NULL DEFAULT 'completed';

-- +goose Down
ALTER TABLE landing_pages
  DROP COLUMN IF EXISTS status;
