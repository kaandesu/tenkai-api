-- +goose Up
CREATE TABLE admin_configuration (
    key         TEXT PRIMARY KEY,
    value       TEXT NOT NULL,
    description TEXT,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO admin_configuration (key, value, description)
VALUES ('starting_credits', '500', 'Credits awarded to a new user on registration');

-- +goose Down
DROP TABLE admin_configuration;
