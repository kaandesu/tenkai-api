-- +goose Up
UPDATE company_agents SET status = 'active' WHERE status != 'active';
ALTER TABLE company_agents ALTER COLUMN status SET DEFAULT 'active';

-- +goose Down
ALTER TABLE company_agents ALTER COLUMN status SET DEFAULT 'sleeping';
