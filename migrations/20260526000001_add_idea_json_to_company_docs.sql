-- +goose Up
ALTER TABLE company_docs ADD COLUMN idea_json JSONB;

-- +goose Down
ALTER TABLE company_docs DROP COLUMN idea_json;
