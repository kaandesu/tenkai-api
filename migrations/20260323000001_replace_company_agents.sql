-- +goose Up
DROP TABLE IF EXISTS company_agents;

CREATE TABLE IF NOT EXISTS company_agents (
    id         BIGSERIAL PRIMARY KEY,
    user_id    BIGINT       NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    company_id BIGINT       NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    title      VARCHAR(255) NOT NULL,
    name       VARCHAR(255) NOT NULL,
    description TEXT,
    status     VARCHAR(50)  NOT NULL DEFAULT 'sleeping',
    avatar_url TEXT,
    meta       JSONB,
    created_at TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

-- +goose Down
DROP TABLE IF EXISTS company_agents;
