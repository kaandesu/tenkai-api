-- +goose Up
-- Move applied databases from per-PostHog-project analytics to one shared
-- PostHog project with one company group per deployed app.
ALTER TABLE projects
  ADD COLUMN IF NOT EXISTS analytics_enabled BOOLEAN NOT NULL DEFAULT FALSE,
  ADD COLUMN IF NOT EXISTS posthog_group_key TEXT NOT NULL DEFAULT '';

ALTER TABLE projects DROP COLUMN IF EXISTS posthog_project_id;

-- +goose Down
ALTER TABLE projects
  ADD COLUMN IF NOT EXISTS posthog_project_id TEXT NOT NULL DEFAULT '';

ALTER TABLE projects
  DROP COLUMN IF EXISTS analytics_enabled,
  DROP COLUMN IF EXISTS posthog_group_key;
