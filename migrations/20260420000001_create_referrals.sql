-- +goose Up
CREATE TABLE IF NOT EXISTS referrals (
    id          TEXT PRIMARY KEY,
    user_id     BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    uses_count  INT NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX idx_referrals_user_id ON referrals (user_id);

ALTER TABLE users ADD COLUMN IF NOT EXISTS referred_by TEXT REFERENCES referrals(id) ON DELETE SET NULL;

INSERT INTO admin_configuration (key, value, description) VALUES
    ('referral_referrer_credits', '50', 'Credits awarded to the user who shared a referral link'),
    ('referral_signup_credits',   '50', 'Credits awarded to a new user who signs up via a referral link')
ON CONFLICT (key) DO NOTHING;

-- +goose Down
DELETE FROM admin_configuration WHERE key IN ('referral_referrer_credits', 'referral_signup_credits');
ALTER TABLE users DROP COLUMN IF EXISTS referred_by;
DROP TABLE IF EXISTS referrals;
