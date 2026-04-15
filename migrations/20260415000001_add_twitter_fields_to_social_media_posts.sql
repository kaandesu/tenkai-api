-- +goose Up
ALTER TABLE social_media_posts
  ADD COLUMN IF NOT EXISTS tweet_id  TEXT        NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS posted_at TIMESTAMPTZ;

-- +goose Down
ALTER TABLE social_media_posts
  DROP COLUMN IF EXISTS tweet_id,
  DROP COLUMN IF EXISTS posted_at;
