-- +goose Up
ALTER TABLE landing_pages
  ADD COLUMN published    BOOLEAN     NOT NULL DEFAULT FALSE,
  ADD COLUMN slug         TEXT,
  ADD COLUMN published_at TIMESTAMPTZ;

-- Backfill unique slugs for any existing rows using their id
UPDATE landing_pages SET slug = 'legacy-' || id::text WHERE slug IS NULL;

ALTER TABLE landing_pages ALTER COLUMN slug SET NOT NULL;
ALTER TABLE landing_pages ALTER COLUMN slug SET DEFAULT '';
ALTER TABLE landing_pages ADD CONSTRAINT landing_pages_slug_key UNIQUE (slug);

CREATE INDEX idx_landing_pages_slug ON landing_pages (slug);

-- +goose Down
ALTER TABLE landing_pages
  DROP COLUMN IF EXISTS published,
  DROP COLUMN IF EXISTS slug,
  DROP COLUMN IF EXISTS published_at;

DROP INDEX IF EXISTS idx_landing_pages_slug;
