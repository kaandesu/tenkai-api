-- +goose Up
CREATE TABLE company_docs (
    id              BIGSERIAL PRIMARY KEY,
    user_id         BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    company_id      BIGINT NOT NULL REFERENCES companies(id) ON DELETE CASCADE,

    -- onboarding input
    user_name       TEXT NOT NULL,
    about           TEXT,
    company_name    TEXT NOT NULL,
    company_idea    TEXT,
    involvement     INTEGER CHECK (involvement >= 1 AND involvement <= 5),
    brand_vibe      TEXT,
    selected_colors TEXT[],

    -- AI-generated docs
    branding_doc    TEXT,
    design_doc      TEXT,
    preference_doc  TEXT,

    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE (company_id)
);

-- +goose Down
DROP TABLE IF EXISTS company_docs;
