-- +goose Up
CREATE TABLE agent_prompts (
  id         BIGSERIAL PRIMARY KEY,
  type       TEXT           NOT NULL,
  prompt     TEXT           NOT NULL,
  version    INT            NOT NULL DEFAULT 1,
  created_at TIMESTAMPTZ    NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_agent_prompts_type ON agent_prompts(type);
CREATE INDEX idx_agent_prompts_type_version ON agent_prompts(type, version DESC);

-- +goose Down
DROP TABLE IF EXISTS agent_prompts;
