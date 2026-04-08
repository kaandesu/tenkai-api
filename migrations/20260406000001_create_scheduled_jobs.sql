-- +goose Up
CREATE TABLE scheduled_jobs (
    id            BIGSERIAL PRIMARY KEY,
    user_id       BIGINT NOT NULL REFERENCES users(id),
    company_id    BIGINT NOT NULL REFERENCES companies(id),
    agent_name    TEXT NOT NULL,
    status        TEXT NOT NULL DEFAULT 'active',
    runs_per_day  INT NOT NULL DEFAULT 1,
    next_run_at   TIMESTAMPTZ NOT NULL,
    last_run_at   TIMESTAMPTZ,
    last_status   TEXT,
    meta          JSONB DEFAULT '{}',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX idx_scheduled_jobs_unique_agent ON scheduled_jobs (user_id, company_id, agent_name);
CREATE INDEX idx_scheduled_jobs_due ON scheduled_jobs (status, next_run_at) WHERE status = 'active';

-- +goose Down
DROP TABLE IF EXISTS scheduled_jobs;
