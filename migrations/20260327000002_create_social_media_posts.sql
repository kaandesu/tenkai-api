-- +goose Up
CREATE TABLE social_media_posts (
  id           BIGSERIAL PRIMARY KEY,
  user_id      BIGINT    NOT NULL,
  company_id   BIGINT    NOT NULL,
  platform     TEXT      NOT NULL DEFAULT 'linkedin',
  title        TEXT      NOT NULL DEFAULT '',
  caption      TEXT      NOT NULL DEFAULT '',
  image_prompt TEXT      NOT NULL DEFAULT '',
  image_url    TEXT      NOT NULL DEFAULT '',
  image_base64 TEXT      NOT NULL DEFAULT '',
  status       TEXT      NOT NULL DEFAULT 'completed',
  created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- +goose Down
DROP TABLE IF EXISTS social_media_posts;
