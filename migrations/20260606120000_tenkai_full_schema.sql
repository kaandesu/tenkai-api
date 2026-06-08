-- +goose Up
-- ════════════════════════════════════════════════════════════════════════
-- Tenkai consolidated schema. Single base migration for a fresh database.
-- Contains only what Tenkai needs (auth, projects, deploys, chat, billing).
-- ════════════════════════════════════════════════════════════════════════

-- Users / auth ------------------------------------------------------------
CREATE TABLE users (
    id            BIGSERIAL PRIMARY KEY,
    email         VARCHAR(255) NOT NULL UNIQUE,
    password      TEXT,
    auth_provider VARCHAR(32) NOT NULL DEFAULT 'custom',
    credits       BIGINT NOT NULL DEFAULT 0,
    role          TEXT NOT NULL DEFAULT 'user',
    run_background BOOLEAN NOT NULL DEFAULT FALSE,
    invested      BOOLEAN NOT NULL DEFAULT FALSE,
    referred_by   TEXT,
    hear_about    TEXT,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Admin-configurable key/value (starting_credits, referral config, ...) ----
CREATE TABLE admin_configuration (
    key         TEXT PRIMARY KEY,
    value       TEXT NOT NULL,
    description TEXT,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Referrals ----------------------------------------------------------------
CREATE TABLE referrals (
    id          TEXT PRIMARY KEY,
    user_id     BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    uses_count  INT NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX idx_referrals_user_id ON referrals (user_id);
ALTER TABLE users ADD CONSTRAINT fk_users_referred_by
    FOREIGN KEY (referred_by) REFERENCES referrals(id) ON DELETE SET NULL;
INSERT INTO admin_configuration (key, value, description) VALUES
    ('referral_referrer_credits', '50', 'Credits to the referrer'),
    ('referral_signup_credits',   '50', 'Credits to a referred signup');

-- Projects (Tenkai deployments) -------------------------------------------
CREATE TABLE projects (
    id               BIGSERIAL PRIMARY KEY,
    user_id          BIGINT NOT NULL,
    slug             TEXT NOT NULL UNIQUE,
    name             TEXT NOT NULL,
    source           TEXT NOT NULL DEFAULT 'github',
    origin_url       TEXT,
    gitea_repo_url   TEXT,
    default_branch   TEXT DEFAULT 'main',
    stack            JSONB,
    status           TEXT NOT NULL DEFAULT 'importing',
    fqdn             TEXT,
    coolify_app_uuid TEXT,
    last_error       TEXT,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_projects_user_id ON projects(user_id);

CREATE TABLE project_envs (
    id              BIGSERIAL PRIMARY KEY,
    project_id      BIGINT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    key             TEXT NOT NULL,
    value_encrypted TEXT,
    is_secret       BOOLEAN NOT NULL DEFAULT TRUE,
    source          TEXT NOT NULL DEFAULT 'user',
    required        BOOLEAN NOT NULL DEFAULT FALSE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (project_id, key)
);

CREATE TABLE project_addons (
    id                    BIGSERIAL PRIMARY KEY,
    project_id            BIGINT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    type                  TEXT NOT NULL,
    coolify_resource_uuid TEXT,
    status                TEXT NOT NULL DEFAULT 'provisioning',
    injected_keys         JSONB,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_project_addons_project_id ON project_addons(project_id);

CREATE TABLE marketplace_templates (
    id           BIGSERIAL PRIMARY KEY,
    slug         TEXT NOT NULL UNIQUE,
    name         TEXT NOT NULL,
    description  TEXT,
    icon         TEXT,
    category     TEXT,
    compose_yaml TEXT,
    default_env  JSONB,
    enabled      BOOLEAN NOT NULL DEFAULT TRUE,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Build / deploy worker queues (slug-keyed; project_id links to projects) ---
CREATE TABLE build_tasks (
    id           TEXT PRIMARY KEY,
    company_id   BIGINT NOT NULL DEFAULT 0,
    company_slug TEXT NOT NULL,
    project_id   BIGINT,
    repo_url     TEXT NOT NULL,
    status       TEXT NOT NULL DEFAULT 'queued'
                 CHECK (status IN ('queued','in_progress','completed','failed','cancelled')),
    worker_id    TEXT,
    idea_hash    TEXT,
    plan         JSONB,
    progress     JSONB,
    config       JSONB DEFAULT '{}',
    error_msg    TEXT,
    retry_count  INTEGER DEFAULT 0,
    max_retries  INTEGER DEFAULT 3,
    created_at   TIMESTAMPTZ DEFAULT NOW(),
    claimed_at   TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    updated_at   TIMESTAMPTZ DEFAULT NOW()
);
CREATE INDEX idx_build_tasks_queued  ON build_tasks (created_at) WHERE status = 'queued';
CREATE INDEX idx_build_tasks_company ON build_tasks (company_slug);

CREATE TABLE company_deployments (
    id                   TEXT PRIMARY KEY,
    company_id           BIGINT NOT NULL DEFAULT 0,
    company_slug         TEXT NOT NULL UNIQUE,
    coolify_app_uuid     TEXT NOT NULL,
    coolify_project_uuid TEXT,
    repo_url             TEXT NOT NULL,
    branch               TEXT NOT NULL DEFAULT 'main',
    fqdn                 TEXT NOT NULL,
    status               TEXT NOT NULL DEFAULT 'creating_resource'
                         CHECK (status IN ('creating_resource','deploying','running','failed','destroyed')),
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_company_deployments_slug ON company_deployments (company_slug);

CREATE TABLE deploy_tasks (
    id           TEXT PRIMARY KEY,
    company_id   BIGINT NOT NULL DEFAULT 0,
    company_slug TEXT NOT NULL,
    project_id   BIGINT,
    status       TEXT NOT NULL DEFAULT 'queued'
                 CHECK (status IN ('queued','in_progress','completed','failed','cancelled')),
    worker_id    TEXT,
    error_msg    TEXT,
    retry_count  INTEGER NOT NULL DEFAULT 0,
    max_retries  INTEGER NOT NULL DEFAULT 3,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    claimed_at   TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_deploy_tasks_queued  ON deploy_tasks (created_at) WHERE status = 'queued';
CREATE INDEX idx_deploy_tasks_company ON deploy_tasks (company_slug);

-- Project-scoped agent chat (project_id NULL = the user's General thread) ---
CREATE TABLE tenkai_messages (
    id         BIGSERIAL PRIMARY KEY,
    user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    project_id BIGINT REFERENCES projects(id) ON DELETE CASCADE,
    role       TEXT NOT NULL,
    content    TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_tenkai_messages_thread ON tenkai_messages (user_id, project_id, created_at);

-- Signed credit ledger -----------------------------------------------------
CREATE TABLE credit_transactions (
    id            BIGSERIAL PRIMARY KEY,
    user_id       BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    amount        BIGINT NOT NULL,
    balance_after BIGINT NOT NULL,
    kind          TEXT NOT NULL,
    reference     TEXT,
    project_id    BIGINT,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_credit_transactions_user ON credit_transactions (user_id, created_at DESC);
CREATE UNIQUE INDEX idx_credit_transactions_stripe_ref ON credit_transactions (reference) WHERE kind = 'stripe';

-- Marketplace seed — curated self-hosted apps ---------------------------------
INSERT INTO marketplace_templates (slug, name, description, icon, category, compose_yaml, enabled) VALUES

('n8n', 'n8n', 'Workflow automation — connect anything to everything without writing code.', '⚡', 'automation',
$compose$
services:
  app:
    image: n8nio/n8n:latest
    restart: always
    ports: ["5678:5678"]
    environment:
      - N8N_PORT=5678
      - N8N_PROTOCOL=https
    volumes: ["n8n_data:/home/node/.n8n"]
volumes:
  n8n_data:
$compose$, TRUE),

('ghost', 'Ghost', 'Modern publishing platform for newsletters, blogs, and memberships.', '👻', 'cms',
$compose$
services:
  app:
    image: ghost:5-alpine
    restart: always
    ports: ["2368:2368"]
    environment:
      - NODE_ENV=production
    volumes: ["ghost_data:/var/lib/ghost/content"]
volumes:
  ghost_data:
$compose$, TRUE),

('pocketbase', 'Pocketbase', 'Open-source backend-as-a-service with database, auth, and realtime in one binary.', '🗄️', 'backend',
$compose$
services:
  app:
    image: ghcr.io/muchobien/pocketbase:latest
    restart: always
    ports: ["8090:8090"]
    volumes: ["pb_data:/pb_data"]
volumes:
  pb_data:
$compose$, TRUE),

('nocodb', 'NocoDB', 'Turn any database into a smart Airtable-like spreadsheet.', '📊', 'database',
$compose$
services:
  app:
    image: nocodb/nocodb:latest
    restart: always
    ports: ["8080:8080"]
    environment:
      - NC_DB=sqlite3:///usr/app/data/noco.db
    volumes: ["nocodb_data:/usr/app/data"]
volumes:
  nocodb_data:
$compose$, TRUE),

('metabase', 'Metabase', 'Open-source business intelligence tool — dashboards and charts from any database.', '📈', 'analytics',
$compose$
services:
  app:
    image: metabase/metabase:latest
    restart: always
    ports: ["3000:3000"]
    volumes: ["metabase_data:/metabase-data"]
volumes:
  metabase_data:
$compose$, TRUE),

('plausible', 'Plausible', 'Privacy-first, lightweight Google Analytics alternative.', '📉', 'analytics',
$compose$
services:
  app:
    image: ghcr.io/plausible/community-edition:v2
    restart: always
    ports: ["8000:8000"]
    environment:
      - BASE_URL=http://localhost
      - SECRET_KEY_BASE=changeme-64chars
    volumes: ["plausible_data:/var/lib/plausible"]
volumes:
  plausible_data:
$compose$, TRUE),

('umami', 'Umami', 'Simple, fast, privacy-focused website analytics.', '🔍', 'analytics',
$compose$
services:
  app:
    image: ghcr.io/umami-software/umami:postgresql-latest
    restart: always
    ports: ["3000:3000"]
    environment:
      - DATABASE_URL=postgresql://umami:umami@db:5432/umami
      - APP_SECRET=changeme
$compose$, TRUE),

('uptime-kuma', 'Uptime Kuma', 'Self-hosted monitoring tool to watch your services and get alerts.', '🔔', 'tools',
$compose$
services:
  app:
    image: louislam/uptime-kuma:latest
    restart: always
    ports: ["3001:3001"]
    volumes: ["uptime_data:/app/data"]
volumes:
  uptime_data:
$compose$, TRUE),

('vaultwarden', 'Vaultwarden', 'Lightweight Bitwarden-compatible server — self-hosted password manager.', '🔒', 'tools',
$compose$
services:
  app:
    image: vaultwarden/server:latest
    restart: always
    ports: ["80:80"]
    environment:
      - WEBSOCKET_ENABLED=true
    volumes: ["vw_data:/data"]
volumes:
  vw_data:
$compose$, TRUE),

('gitea', 'Gitea', 'Lightweight self-hosted Git service — your own GitHub.', '🐙', 'tools',
$compose$
services:
  app:
    image: gitea/gitea:latest
    restart: always
    ports: ["3000:3000", "22:22"]
    environment:
      - GITEA__database__DB_TYPE=sqlite3
      - GITEA__database__PATH=/data/gitea/gitea.db
    volumes: ["gitea_data:/data"]
volumes:
  gitea_data:
$compose$, TRUE),

('postgres', 'Postgres', 'The world''s most advanced open-source relational database.', '🐘', 'database',
$compose$
services:
  app:
    image: postgres:16-alpine
    restart: always
    ports: ["5432:5432"]
    environment:
      - POSTGRES_PASSWORD=changeme
      - POSTGRES_USER=tenkai
      - POSTGRES_DB=main
    volumes: ["pg_data:/var/lib/postgresql/data"]
volumes:
  pg_data:
$compose$, TRUE),

('redis', 'Redis', 'In-memory data store for caching, queues, and real-time data.', '⚡', 'database',
$compose$
services:
  app:
    image: redis:7-alpine
    restart: always
    ports: ["6379:6379"]
    command: redis-server --requirepass changeme
    volumes: ["redis_data:/data"]
volumes:
  redis_data:
$compose$, TRUE);

-- +goose Down
DROP TABLE IF EXISTS credit_transactions;
DROP TABLE IF EXISTS tenkai_messages;
DROP TABLE IF EXISTS deploy_tasks;
DROP TABLE IF EXISTS company_deployments;
DROP TABLE IF EXISTS build_tasks;
DROP TABLE IF EXISTS marketplace_templates;
DROP TABLE IF EXISTS project_addons;
DROP TABLE IF EXISTS project_envs;
DROP TABLE IF EXISTS projects;
ALTER TABLE users DROP CONSTRAINT IF EXISTS fk_users_referred_by;
DROP TABLE IF EXISTS referrals;
DROP TABLE IF EXISTS admin_configuration;
DROP TABLE IF EXISTS users;
