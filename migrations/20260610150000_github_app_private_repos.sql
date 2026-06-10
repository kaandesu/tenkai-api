-- +goose Up
-- GitHub App: private-repo deploys.
-- Stores App installations per user, plus the GitHub identity of private
-- projects so resync can mint tokens and (later) webhooks can route pushes.

CREATE TABLE IF NOT EXISTS github_installations (
    id              BIGSERIAL PRIMARY KEY,
    user_id         BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    installation_id BIGINT NOT NULL UNIQUE,
    account_login   TEXT NOT NULL,
    account_type    TEXT NOT NULL,            -- 'User' | 'Organization'
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_github_installations_user ON github_installations(user_id);

ALTER TABLE projects
    ADD COLUMN IF NOT EXISTS github_installation_id BIGINT,        -- nullable; set for private repos
    ADD COLUMN IF NOT EXISTS github_repo_full_name  TEXT,          -- 'owner/repo' (webhook routing later)
    ADD COLUMN IF NOT EXISTS github_repo_id         BIGINT,        -- stable id (webhook routing later)
    ADD COLUMN IF NOT EXISTS is_private             BOOLEAN NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE projects
    DROP COLUMN IF EXISTS github_installation_id,
    DROP COLUMN IF EXISTS github_repo_full_name,
    DROP COLUMN IF EXISTS github_repo_id,
    DROP COLUMN IF EXISTS is_private;

DROP TABLE IF EXISTS github_installations;
