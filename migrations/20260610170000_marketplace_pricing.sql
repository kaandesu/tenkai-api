-- +goose Up
-- Per-template marketplace pricing. deploy_cost = 0 means "fall back to
-- billing.deploy_cost". Also drops the Ghost template from the catalog.

ALTER TABLE marketplace_templates
    ADD COLUMN IF NOT EXISTS deploy_cost INT NOT NULL DEFAULT 0;

UPDATE marketplace_templates SET deploy_cost = 300, updated_at = NOW() WHERE slug = 'supabase';
UPDATE marketplace_templates SET deploy_cost = 150, updated_at = NOW() WHERE slug = 'postgres';
UPDATE marketplace_templates SET deploy_cost = 100, updated_at = NOW() WHERE slug = 'n8n';

DELETE FROM marketplace_templates WHERE slug = 'ghost';

-- +goose Down
ALTER TABLE marketplace_templates
    DROP COLUMN IF EXISTS deploy_cost;
-- (Ghost is not restored on rollback.)
