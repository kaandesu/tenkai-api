-- +goose Up
UPDATE marketplace_templates SET category = 'database', updated_at = NOW() WHERE slug = 'supabase';

-- +goose Down
UPDATE marketplace_templates SET category = 'backend', updated_at = NOW() WHERE slug = 'supabase';
