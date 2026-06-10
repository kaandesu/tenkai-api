-- +goose Up
-- Real brand logos for marketplace templates, served from the dashboard-icons
-- CDN (homarr-labs/dashboard-icons via jsDelivr). The emoji `icon` stays as a
-- fallback for clients that don't render the logo.

ALTER TABLE marketplace_templates
    ADD COLUMN IF NOT EXISTS logo_url TEXT NOT NULL DEFAULT '';

UPDATE marketplace_templates SET logo_url = 'https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/svg/n8n.svg',          updated_at = NOW() WHERE slug = 'n8n';
UPDATE marketplace_templates SET logo_url = 'https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/svg/pocketbase.svg',   updated_at = NOW() WHERE slug = 'pocketbase';
UPDATE marketplace_templates SET logo_url = 'https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/svg/nocodb.svg',       updated_at = NOW() WHERE slug = 'nocodb';
UPDATE marketplace_templates SET logo_url = 'https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/svg/metabase.svg',     updated_at = NOW() WHERE slug = 'metabase';
UPDATE marketplace_templates SET logo_url = 'https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/svg/plausible.svg',    updated_at = NOW() WHERE slug = 'plausible';
UPDATE marketplace_templates SET logo_url = 'https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/svg/umami.svg',        updated_at = NOW() WHERE slug = 'umami';
UPDATE marketplace_templates SET logo_url = 'https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/svg/uptime-kuma.svg',  updated_at = NOW() WHERE slug = 'uptime-kuma';
UPDATE marketplace_templates SET logo_url = 'https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/svg/vaultwarden.svg',  updated_at = NOW() WHERE slug = 'vaultwarden';
UPDATE marketplace_templates SET logo_url = 'https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/svg/gitea.svg',        updated_at = NOW() WHERE slug = 'gitea';
UPDATE marketplace_templates SET logo_url = 'https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/svg/postgresql.svg',   updated_at = NOW() WHERE slug = 'postgres';
UPDATE marketplace_templates SET logo_url = 'https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/svg/redis.svg',        updated_at = NOW() WHERE slug = 'redis';
UPDATE marketplace_templates SET logo_url = 'https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/svg/supabase.svg',     updated_at = NOW() WHERE slug = 'supabase';

-- +goose Down
ALTER TABLE marketplace_templates
    DROP COLUMN IF EXISTS logo_url;
