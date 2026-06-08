-- +goose Up
-- Track the origin commit hash that was last scaffolded by the agent.
-- Used by the smart resync to skip spawning an agent when only non-scaffold
-- files changed since the last successful analyze run.
ALTER TABLE projects
  ADD COLUMN IF NOT EXISTS last_scaffold_commit TEXT NOT NULL DEFAULT '';

-- Distinguish analyze (full agent run) from resync (deterministic pull+check)
-- build tasks so the supervisor can route them without an extra table.
ALTER TABLE build_tasks
  ADD COLUMN IF NOT EXISTS task_type TEXT NOT NULL DEFAULT 'analyze';

-- +goose Down
ALTER TABLE projects DROP COLUMN IF EXISTS last_scaffold_commit;
ALTER TABLE build_tasks DROP COLUMN IF EXISTS task_type;
