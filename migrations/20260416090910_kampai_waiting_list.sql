-- +goose Up
CREATE TABLE kampai_waiting_list (
    id              BIGSERIAL PRIMARY KEY,
    email           TEXT NOT NULL,
    idea            TEXT,
    budget          BIGINT DEFAULT 0,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- +goose Down
DROP TABLE IF EXISTS kampai_waiting_list;
