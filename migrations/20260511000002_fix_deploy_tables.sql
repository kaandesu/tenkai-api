-- +goose Up

-- Drop old deploy_tasks (had repo_url, coolify fields — no longer needed here)
DROP TABLE IF EXISTS deploy_tasks;
DROP TABLE IF EXISTS company_deployments;

-- Persistent infra state: one row per company, survives across deploys
CREATE TABLE company_deployments (
    id                   TEXT PRIMARY KEY,
    company_id           BIGINT NOT NULL,
    company_slug         TEXT NOT NULL UNIQUE,
    coolify_app_uuid     TEXT NOT NULL,
    coolify_project_uuid TEXT,
    repo_url             TEXT NOT NULL,
    branch               TEXT NOT NULL DEFAULT 'main',
    fqdn                 TEXT NOT NULL,
    status               TEXT NOT NULL DEFAULT 'creating_resource'
                         CHECK (status IN ('creating_resource', 'deploying', 'running', 'failed', 'destroyed')),
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_company_deployments_slug ON company_deployments (company_slug);

-- Ephemeral queue: one row per deploy event
CREATE TABLE deploy_tasks (
    id           TEXT PRIMARY KEY,
    company_id   BIGINT NOT NULL,
    company_slug TEXT NOT NULL,
    status       TEXT NOT NULL DEFAULT 'queued'
                 CHECK (status IN ('queued', 'in_progress', 'completed', 'failed', 'cancelled')),
    worker_id    TEXT,
    error_msg    TEXT,
    retry_count  INTEGER NOT NULL DEFAULT 0,
    max_retries  INTEGER NOT NULL DEFAULT 3,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    claimed_at   TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_deploy_tasks_queued  ON deploy_tasks (created_at) WHERE status = 'queued';
CREATE INDEX idx_deploy_tasks_company ON deploy_tasks (company_slug);

-- +goose Down
DROP TABLE IF EXISTS deploy_tasks;
DROP TABLE IF EXISTS company_deployments;
