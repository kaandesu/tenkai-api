-- +goose Up
-- One-off ("stealth") campaign: an invisible campaign auto-created the first time
-- a founder generates a one-off post on a platform, then reused for later one-offs.
ALTER TABLE campaigns ADD COLUMN one_off BOOLEAN NOT NULL DEFAULT false;

-- At most one one-off campaign per company.
CREATE UNIQUE INDEX uniq_one_off_campaign_per_company
    ON campaigns (company_id) WHERE one_off = true;

-- +goose Down
DROP INDEX IF EXISTS uniq_one_off_campaign_per_company;
ALTER TABLE campaigns DROP COLUMN IF EXISTS one_off;
