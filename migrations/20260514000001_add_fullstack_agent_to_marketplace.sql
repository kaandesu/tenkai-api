-- +goose Up
INSERT INTO marketplace_agents (id, available, visible) VALUES
    ('fullstack-agent', false, true)
ON CONFLICT (id) DO NOTHING;

-- +goose Down
DELETE FROM marketplace_agents WHERE id = 'fullstack-agent';
