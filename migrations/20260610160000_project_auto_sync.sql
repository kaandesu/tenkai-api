-- +goose Up
-- Auto-sync: per-project opt-in. When true, a push to the project's default
-- branch (delivered via the GitHub App webhook) triggers an agentless
-- merge + redeploy. Free, no agent run.

ALTER TABLE projects
    ADD COLUMN IF NOT EXISTS auto_sync_enabled BOOLEAN NOT NULL DEFAULT false;

-- Webhook routing is by github_repo_id; index it for fast lookups.
CREATE INDEX IF NOT EXISTS idx_projects_github_repo_id ON projects(github_repo_id);

-- +goose Down
DROP INDEX IF EXISTS idx_projects_github_repo_id;

ALTER TABLE projects
    DROP COLUMN IF EXISTS auto_sync_enabled;
