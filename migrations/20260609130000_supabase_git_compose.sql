-- +goose Up
-- Supabase is now deployed from the official vendored docker-compose tree via the
-- git-compose build pack (DeploySupabase), not Coolify's native service type and not
-- the stale compose_yaml stored on the template row. Reclassify it out of the
-- "database" category (so it can never fall into ProvisionDatabaseTemplate) and drop
-- the unused compose_yaml. The row stays for marketplace listing (name/icon/desc).
UPDATE marketplace_templates
SET category = 'backend', compose_yaml = NULL, updated_at = NOW()
WHERE slug = 'supabase';

-- +goose Down
UPDATE marketplace_templates
SET category = 'database', updated_at = NOW()
WHERE slug = 'supabase';
