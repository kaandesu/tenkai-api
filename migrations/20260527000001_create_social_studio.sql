-- +goose Up

-- Durable campaign records (replaces the frontend localStorage campaigns)
CREATE TABLE campaigns (
    id         BIGSERIAL PRIMARY KEY,
    user_id    BIGINT NOT NULL,
    company_id BIGINT NOT NULL,
    name       TEXT NOT NULL DEFAULT '',
    brief      TEXT NOT NULL DEFAULT '',
    voice      TEXT NOT NULL DEFAULT '',
    platforms  JSONB NOT NULL DEFAULT '[]'::jsonb,
    status     TEXT NOT NULL DEFAULT 'draft'
               CHECK (status IN ('draft', 'generating', 'ready')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_campaigns_company ON campaigns (company_id);

-- Every generated piece of media/copy — the Library source
CREATE TABLE social_artifacts (
    id          BIGSERIAL PRIMARY KEY,
    user_id     BIGINT NOT NULL,
    company_id  BIGINT NOT NULL,
    campaign_id BIGINT,
    platform    TEXT NOT NULL,
    type        TEXT NOT NULL CHECK (type IN ('video', 'image', 'text')),
    caption     TEXT NOT NULL DEFAULT '',
    public_url  TEXT NOT NULL DEFAULT '',
    object_key  TEXT NOT NULL DEFAULT '',
    meta        JSONB NOT NULL DEFAULT '{}'::jsonb,
    status      TEXT NOT NULL DEFAULT 'queued'
                CHECK (status IN ('queued', 'rendering', 'completed', 'failed')),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_social_artifacts_company ON social_artifacts (company_id, campaign_id);

-- Durable ffmpeg render queue, drained by cmd/video-editor
CREATE TABLE render_jobs (
    id           TEXT PRIMARY KEY,
    artifact_id  BIGINT NOT NULL,
    company_id   BIGINT NOT NULL,
    status       TEXT NOT NULL DEFAULT 'queued'
                 CHECK (status IN ('queued', 'in_progress', 'completed', 'failed')),
    spec         JSONB NOT NULL DEFAULT '{}'::jsonb,
    worker_id    TEXT,
    error_msg    TEXT,
    retry_count  INTEGER NOT NULL DEFAULT 0,
    max_retries  INTEGER NOT NULL DEFAULT 3,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    claimed_at   TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_render_jobs_queued ON render_jobs (created_at) WHERE status = 'queued';

-- +goose Down
DROP TABLE IF EXISTS render_jobs;
DROP TABLE IF EXISTS social_artifacts;
DROP TABLE IF EXISTS campaigns;
