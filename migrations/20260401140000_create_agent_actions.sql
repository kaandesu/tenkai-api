-- +goose Up
CREATE TABLE IF NOT EXISTS agent_actions (
    id          BIGSERIAL PRIMARY KEY,
    agent_id    BIGINT      NOT NULL REFERENCES company_agents(id) ON DELETE CASCADE,
    operation   TEXT        NOT NULL,
    credit_cost INTEGER     NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- +goose Down
DROP TABLE IF EXISTS agent_actions;
