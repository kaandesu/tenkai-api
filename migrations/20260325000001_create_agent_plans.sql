-- +goose Up
CREATE TABLE agent_plans (
    id          BIGSERIAL PRIMARY KEY,
    user_id     BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    company_id  BIGINT NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    type        TEXT NOT NULL DEFAULT 'landing_page',
    plan        TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE (company_id, type)
);

-- +goose Down
DROP TABLE IF EXISTS agent_plans;
