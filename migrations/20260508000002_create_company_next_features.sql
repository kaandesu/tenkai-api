-- +goose Up
CREATE TABLE company_next_features (
    id         BIGSERIAL PRIMARY KEY,
    company_id BIGINT NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    features   TEXT[] NOT NULL DEFAULT '{}',
    other      TEXT CHECK (char_length(other) <= 200),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_company_next_features_company_id ON company_next_features(company_id);

-- +goose Down
DROP TABLE IF EXISTS company_next_features;
