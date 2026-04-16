-- +goose Up
CREATE TABLE IF NOT EXISTS marketplace_agents (
    id         TEXT        PRIMARY KEY,
    available  BOOLEAN     NOT NULL DEFAULT true,
    visible    BOOLEAN     NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO marketplace_agents (id) VALUES
    ('developer-agent'),
    ('market-research-agent'),
    ('marketing-agent'),
    ('social-media-agent'),
    ('ceo-assistant')
ON CONFLICT (id) DO NOTHING;

-- +goose Down
DROP TABLE IF EXISTS marketplace_agents;
