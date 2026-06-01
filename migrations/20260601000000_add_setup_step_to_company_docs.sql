-- +goose Up
ALTER TABLE company_docs ADD COLUMN setup_step TEXT;

-- +goose Down
ALTER TABLE company_docs DROP COLUMN setup_step;
