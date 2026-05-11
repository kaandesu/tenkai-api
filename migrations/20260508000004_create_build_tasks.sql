-- +goose Up
CREATE TABLE IF NOT EXISTS build_tasks (
    id              TEXT PRIMARY KEY,
    company_id      BIGINT NOT NULL,
    company_slug    TEXT NOT NULL,
    repo_url        TEXT NOT NULL,
    status          TEXT NOT NULL DEFAULT 'queued'
                    CHECK (status IN ('queued', 'in_progress', 'completed', 'failed', 'cancelled')),
    worker_id       TEXT,
    idea_hash       TEXT,
    plan            JSONB,
    progress        JSONB,
    config          JSONB DEFAULT '{}',
    error_msg       TEXT,
    retry_count     INTEGER DEFAULT 0,
    max_retries     INTEGER DEFAULT 3,
    created_at      TIMESTAMPTZ DEFAULT NOW(),
    claimed_at      TIMESTAMPTZ,
    completed_at    TIMESTAMPTZ,
    updated_at      TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_build_tasks_queued ON build_tasks (created_at) WHERE status = 'queued';
CREATE INDEX IF NOT EXISTS idx_build_tasks_company ON build_tasks (company_slug);

-- +goose Down
DROP TABLE IF EXISTS build_tasks;
