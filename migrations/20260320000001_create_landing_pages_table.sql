-- +goose Up
CREATE TABLE IF NOT EXISTS landing_pages (
    id         BIGSERIAL PRIMARY KEY,
    user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    company_id BIGINT NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    html       TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_landing_pages_company_created ON landing_pages (company_id, created_at DESC);

-- +goose Down
DROP TABLE IF EXISTS landing_pages;
