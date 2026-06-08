-- +goose Up
-- Shared PostHog project analytics. Each deployed app is represented as a group
-- inside one configured PostHog project instead of creating a project per app.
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
