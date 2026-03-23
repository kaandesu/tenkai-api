-- +goose Up
CREATE TABLE IF NOT EXISTS agent_tasks (
    id          BIGSERIAL PRIMARY KEY,
    agent_id    BIGINT       NOT NULL REFERENCES company_agents(id) ON DELETE CASCADE,
    user_id     BIGINT       NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title       VARCHAR(255) NOT NULL,
    description TEXT,
    status      VARCHAR(50)  NOT NULL DEFAULT 'planned',
    meta        JSONB,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

-- +goose Down
DROP TABLE IF EXISTS agent_tasks;
