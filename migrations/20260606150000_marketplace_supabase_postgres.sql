-- +goose Up
-- Add database/serverless templates used by the Tenkai marketplace.

INSERT INTO marketplace_templates (slug, name, description, icon, category, compose_yaml, enabled, updated_at)
VALUES
('postgres', 'PostgreSQL', 'Self-hosted PostgreSQL database with persistent storage.', 'DB', 'database',
$compose$
services:
  postgres:
    image: postgres:16-alpine
    restart: unless-stopped
    ports:
      - "5432:5432"
    environment:
      POSTGRES_USER: ${SERVICE_USER_POSTGRES}
      POSTGRES_PASSWORD: ${SERVICE_PASSWORD_POSTGRES}
      POSTGRES_DB: ${POSTGRES_DB:-app}
    volumes:
      - postgres_data:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U ${SERVICE_USER_POSTGRES} -d ${POSTGRES_DB:-app}"]
      interval: 10s
      timeout: 5s
      retries: 5
volumes:
  postgres_data:
$compose$, TRUE, NOW()),

('supabase', 'Supabase', 'Self-hosted Supabase stack: Postgres, Auth, REST, Realtime, Storage, Studio, and API gateway.', 'SB', 'backend',
$compose$
services:
  supabase-kong-config:
    image: alpine:3.20
    restart: "no"
    command:
      - sh
      - -c
      - |
        cat >/config/kong.yml <<'EOF'
        _format_version: '2.1'
        _transform: true
        consumers:
          - username: anon
            keyauth_credentials:
              - key: ${SUPABASE_ANON_KEY}
          - username: service_role
            keyauth_credentials:
              - key: ${SUPABASE_SERVICE_KEY}
          - username: dashboard
            basicauth_credentials:
              - username: ${DASHBOARD_USERNAME}
                password: ${DASHBOARD_PASSWORD}
        acls:
          - consumer: anon
            group: anon
          - consumer: service_role
            group: admin
        services:
          - name: auth-v1-open
            url: http://supabase-auth:9999
            routes:
              - name: auth-v1-open
                strip_path: true
                paths: [/auth/v1/verify, /auth/v1/callback, /auth/v1/authorize]
          - name: auth-v1
            url: http://supabase-auth:9999
            routes:
              - name: auth-v1
                strip_path: true
                paths: [/auth/v1/]
            plugins:
              - name: key-auth
              - name: acl
                config:
                  hide_groups_header: true
                  allow: [admin, anon]
          - name: rest-v1
            url: http://supabase-rest:3000
            routes:
              - name: rest-v1
                strip_path: true
                paths: [/rest/v1/]
            plugins:
              - name: key-auth
              - name: acl
                config:
                  hide_groups_header: true
                  allow: [admin, anon]
          - name: realtime-v1
            url: http://supabase-realtime:4000/socket
            routes:
              - name: realtime-v1
                strip_path: true
                paths: [/realtime/v1/]
            plugins:
              - name: key-auth
              - name: acl
                config:
                  hide_groups_header: true
                  allow: [admin, anon]
          - name: storage-v1
            url: http://supabase-storage:5000
            routes:
              - name: storage-v1
                strip_path: true
                paths: [/storage/v1/]
            plugins:
              - name: key-auth
              - name: acl
                config:
                  hide_groups_header: true
                  allow: [admin, anon]
          - name: studio
            url: http://supabase-studio:3000
            routes:
              - name: studio
                strip_path: true
                paths: [/]
            plugins:
              - name: basic-auth
                config:
                  hide_credentials: true
        EOF
    volumes:
      - supabase_kong:/config

  supabase-kong:
    image: kong:2.8.1
    restart: unless-stopped
    ports:
      - "8000:8000"
    environment:
      KONG_DATABASE: "off"
      KONG_DECLARATIVE_CONFIG: /home/kong/kong.yml
      KONG_DNS_ORDER: LAST,A,CNAME
      KONG_PLUGINS: request-transformer,cors,key-auth,acl,basic-auth
      SUPABASE_ANON_KEY: ${SERVICE_SUPABASEANON_KEY}
      SUPABASE_SERVICE_KEY: ${SERVICE_SUPABASESERVICE_KEY}
      DASHBOARD_USERNAME: ${SERVICE_USER_ADMIN}
      DASHBOARD_PASSWORD: ${SERVICE_PASSWORD_ADMIN}
    volumes:
      - supabase_kong:/home/kong:ro
    depends_on:
      - supabase-kong-config
      - supabase-auth
      - supabase-rest
      - supabase-realtime
      - supabase-storage
      - supabase-studio

  supabase-studio:
    image: supabase/studio:2025.06.02-sha-8f2993d
    restart: unless-stopped
    environment:
      STUDIO_PG_META_URL: http://supabase-meta:8080
      POSTGRES_PASSWORD: ${SERVICE_PASSWORD_POSTGRES}
      DEFAULT_ORGANIZATION_NAME: Tenkai
      DEFAULT_PROJECT_NAME: Tenkai Project
      SUPABASE_URL: http://supabase-kong:8000
      SUPABASE_PUBLIC_URL: ${SERVICE_FQDN_SUPABASEKONG}
      SUPABASE_ANON_KEY: ${SERVICE_SUPABASEANON_KEY}
      SUPABASE_SERVICE_KEY: ${SERVICE_SUPABASESERVICE_KEY}
      AUTH_JWT_SECRET: ${SERVICE_PASSWORD_JWT}
    depends_on:
      - supabase-meta

  supabase-db:
    image: supabase/postgres:15.8.1.060
    restart: unless-stopped
    environment:
      POSTGRES_HOST: /var/run/postgresql
      PGPORT: 5432
      POSTGRES_PORT: 5432
      PGPASSWORD: ${SERVICE_PASSWORD_POSTGRES}
      POSTGRES_PASSWORD: ${SERVICE_PASSWORD_POSTGRES}
      PGDATABASE: postgres
      POSTGRES_DB: postgres
      JWT_SECRET: ${SERVICE_PASSWORD_JWT}
      JWT_EXP: 3600
    volumes:
      - supabase_db:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U postgres -h localhost"]
      interval: 10s
      timeout: 5s
      retries: 10

  supabase-auth:
    image: supabase/gotrue:v2.174.0
    restart: unless-stopped
    environment:
      GOTRUE_API_HOST: 0.0.0.0
      GOTRUE_API_PORT: 9999
      API_EXTERNAL_URL: ${SERVICE_FQDN_SUPABASEKONG}
      GOTRUE_DB_DRIVER: postgres
      GOTRUE_DB_DATABASE_URL: postgres://supabase_auth_admin:${SERVICE_PASSWORD_POSTGRES}@supabase-db:5432/postgres
      GOTRUE_SITE_URL: ${SITE_URL:-http://localhost:3000}
      GOTRUE_URI_ALLOW_LIST: ${ADDITIONAL_REDIRECT_URLS}
      GOTRUE_DISABLE_SIGNUP: ${DISABLE_SIGNUP:-false}
      GOTRUE_JWT_ADMIN_ROLES: service_role
      GOTRUE_JWT_AUD: authenticated
      GOTRUE_JWT_DEFAULT_GROUP_NAME: authenticated
      GOTRUE_JWT_EXP: 3600
      GOTRUE_JWT_SECRET: ${SERVICE_PASSWORD_JWT}
      GOTRUE_EXTERNAL_EMAIL_ENABLED: ${ENABLE_EMAIL_SIGNUP:-true}
      GOTRUE_MAILER_AUTOCONFIRM: ${ENABLE_EMAIL_AUTOCONFIRM:-false}
      GOTRUE_SMTP_ADMIN_EMAIL: ${SMTP_ADMIN_EMAIL}
      GOTRUE_SMTP_HOST: ${SMTP_HOST}
      GOTRUE_SMTP_PORT: ${SMTP_PORT:-587}
      GOTRUE_SMTP_USER: ${SMTP_USER}
      GOTRUE_SMTP_PASS: ${SMTP_PASS}
      GOTRUE_SMTP_SENDER_NAME: ${SMTP_SENDER_NAME}
    depends_on:
      supabase-db:
        condition: service_healthy

  supabase-rest:
    image: postgrest/postgrest:v12.2.12
    restart: unless-stopped
    environment:
      PGRST_DB_URI: postgres://authenticator:${SERVICE_PASSWORD_POSTGRES}@supabase-db:5432/postgres
      PGRST_DB_SCHEMAS: public,storage,graphql_public
      PGRST_DB_ANON_ROLE: anon
      PGRST_JWT_SECRET: ${SERVICE_PASSWORD_JWT}
      PGRST_DB_USE_LEGACY_GUCS: "false"
      PGRST_APP_SETTINGS_JWT_SECRET: ${SERVICE_PASSWORD_JWT}
      PGRST_APP_SETTINGS_JWT_EXP: 3600
    depends_on:
      supabase-db:
        condition: service_healthy

  supabase-realtime:
    image: supabase/realtime:v2.34.47
    restart: unless-stopped
    environment:
      PORT: 4000
      DB_HOST: supabase-db
      DB_PORT: 5432
      DB_USER: supabase_admin
      DB_PASSWORD: ${SERVICE_PASSWORD_POSTGRES}
      DB_NAME: postgres
      DB_AFTER_CONNECT_QUERY: "SET search_path TO _realtime"
      DB_ENC_KEY: ${SERVICE_BASE64_32_REALTIME}
      API_JWT_SECRET: ${SERVICE_PASSWORD_JWT}
      SECRET_KEY_BASE: ${SERVICE_BASE64_64_SECRET}
      ERL_AFLAGS: -proto_dist inet_tcp
      DNS_NODES: "''"
    depends_on:
      supabase-db:
        condition: service_healthy

  supabase-storage:
    image: supabase/storage-api:v1.23.0
    restart: unless-stopped
    environment:
      ANON_KEY: ${SERVICE_SUPABASEANON_KEY}
      SERVICE_KEY: ${SERVICE_SUPABASESERVICE_KEY}
      POSTGREST_URL: http://supabase-rest:3000
      PGRST_JWT_SECRET: ${SERVICE_PASSWORD_JWT}
      DATABASE_URL: postgres://supabase_storage_admin:${SERVICE_PASSWORD_POSTGRES}@supabase-db:5432/postgres
      FILE_SIZE_LIMIT: 52428800
      STORAGE_BACKEND: file
      FILE_STORAGE_BACKEND_PATH: /var/lib/storage
      TENANT_ID: stub
      REGION: stub
      GLOBAL_S3_BUCKET: stub
      IMGPROXY_URL: http://supabase-imgproxy:5001
    volumes:
      - supabase_storage:/var/lib/storage
    depends_on:
      - supabase-rest
      - supabase-imgproxy

  supabase-imgproxy:
    image: darthsim/imgproxy:v3.8.0
    restart: unless-stopped
    environment:
      IMGPROXY_BIND: ":5001"
      IMGPROXY_LOCAL_FILESYSTEM_ROOT: /
      IMGPROXY_USE_ETAG: "true"
    volumes:
      - supabase_storage:/var/lib/storage

  supabase-meta:
    image: supabase/postgres-meta:v0.89.3
    restart: unless-stopped
    environment:
      PG_META_PORT: 8080
      PG_META_DB_HOST: supabase-db
      PG_META_DB_PORT: 5432
      PG_META_DB_NAME: postgres
      PG_META_DB_USER: supabase_admin
      PG_META_DB_PASSWORD: ${SERVICE_PASSWORD_POSTGRES}
    depends_on:
      supabase-db:
        condition: service_healthy

volumes:
  supabase_kong:
  supabase_db:
  supabase_storage:
$compose$, TRUE, NOW())
ON CONFLICT (slug) DO UPDATE SET
  name = EXCLUDED.name,
  description = EXCLUDED.description,
  icon = EXCLUDED.icon,
  category = EXCLUDED.category,
  compose_yaml = EXCLUDED.compose_yaml,
  enabled = EXCLUDED.enabled,
  updated_at = NOW();

-- +goose Down
DELETE FROM marketplace_templates WHERE slug = 'supabase';
