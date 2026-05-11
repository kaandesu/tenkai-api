-- +goose Up
ALTER TABLE companies ADD COLUMN IF NOT EXISTS slug VARCHAR(255);

UPDATE companies
SET slug = sub.final_slug
FROM (
    SELECT id,
        CASE WHEN rn = 1
             THEN base_slug
             ELSE base_slug || '-' || rn::text
        END AS final_slug
    FROM (
        SELECT id,
            TRIM(BOTH '-' FROM LOWER(REGEXP_REPLACE(name, '[^a-zA-Z0-9]+', '-', 'g'))) AS base_slug,
            ROW_NUMBER() OVER (
                PARTITION BY TRIM(BOTH '-' FROM LOWER(REGEXP_REPLACE(name, '[^a-zA-Z0-9]+', '-', 'g')))
                ORDER BY id
            ) AS rn
        FROM companies
    ) ranked
) sub
WHERE companies.id = sub.id;

UPDATE companies SET slug = 'company-' || id::text WHERE slug IS NULL OR slug = '';

ALTER TABLE companies ALTER COLUMN slug SET NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS idx_companies_slug ON companies(slug);

-- +goose Down
DROP INDEX IF EXISTS idx_companies_slug;
ALTER TABLE companies DROP COLUMN IF EXISTS slug;
