# Deployment Logic

## The core principle

**Coolify owns everything about running the app.** The deployer's only job is to tell Coolify "this repo exists, deploy it" and track the state. The deployer does NOT clone repos, does NOT run `docker compose`, does NOT touch YAML files. Coolify pulls from Gitea directly, executes the compose, handles SSL, handles routing.

---

## Two tables, two concerns

### `company_deployments` — persistent infra state
One row per company. Created on first deploy, lives forever. This is your source of truth for what's running where.

| Column | What it holds |
|--------|--------------|
| `coolify_app_uuid` | The Coolify app UUID — used for every future redeploy and delete |
| `fqdn` | e.g. `https://my-co.apps.kampai.cloud` |
| `repo_url` | The Gitea repo URL |
| `status` | `creating_resource` → `deploying` → `running` / `failed` / `destroyed` |

### `deploy_tasks` — ephemeral event queue
One row per deploy event. Created every time you hit `POST /deploy`. This is what the worker processes. After completion it stays as history.

| Status | Meaning |
|--------|---------|
| `queued` | Waiting for a worker |
| `in_progress` | A worker is handling it |
| `completed` | Worker finished, Coolify reported success |
| `failed` | All retries exhausted |

---

## Full flow

### First deploy

```
POST /companies/my-co/deploy
  ↓
Handler: verify auth, check completed build exists, create deploy_task (queued)
  ↓
Worker claims task (FOR UPDATE SKIP LOCKED)
  ↓
Worker: look up company_deployments — nothing found
  ↓
Coolify API: GET /api/v1/applications — check if app already exists by name
  ↓
Coolify API: POST /api/v1/applications/public
  body: {
    name: "my-co",
    git_repository: "https://gitea-token@git.host/kampai/my-co",
    git_branch: "main",
    build_pack: "dockercompose",
    docker_compose_location: "docker-compose.yml",
    domains: "https://my-co.apps.kampai.cloud",
    project_uuid: "...",
    server_uuid: "...",
    is_auto_deploy_enabled: false,
    instant_deploy: false
  }
  → returns { uuid: "abc123" }
  ↓
Save to company_deployments (coolify_app_uuid = "abc123", status = "creating_resource")
  ↓
Coolify API: GET /api/v1/deploy?uuid=abc123
  → returns { deployments: [{ deployment_uuid: "dep456" }] }
  ↓
Update company_deployments.status = "deploying"
  ↓
Poll: GET /api/v1/deployments/dep456 every 10s (up to 10 minutes)
  status: pending → running → success
  ↓
Update company_deployments.status = "running"
Update deploy_tasks.status = "completed"
  ↓
App live at https://my-co.apps.kampai.cloud
```

### Redeploy (CI/CD)

```
POST /companies/my-co/deploy
  ↓
Worker claims task
  ↓
Worker: look up company_deployments — finds row, coolify_app_uuid = "abc123"
  ↓
Coolify API: GET /api/v1/deploy?uuid=abc123
  (Coolify pulls latest from Gitea automatically, rebuilds, restarts)
  ↓
Poll deployment until success
  ↓
Done — NO compose patching, NO re-creating the app, NO local git
```

### Delete

```
DELETE /companies/my-co/deploy
  ↓
Look up company_deployments.coolify_app_uuid
  ↓
Coolify API: DELETE /api/v1/applications/abc123?delete_configurations=true&delete_volumes=true
  ↓
Update company_deployments.status = "destroyed"
```

---

## Where you see it in Coolify

1. Log into your Coolify dashboard
2. Open the project you created for kampai companies (e.g. `kampai-companies`)
3. Each deployed company appears as an application named by its slug
4. Click any application to see:
   - **Deployments tab** — history of every deploy, with logs per deployment
   - **Logs tab** — live container logs
   - **Environment tab** — env vars (if you need to add secrets per company)
   - **Domains tab** — the FQDN, SSL cert status
   - **Restart button** — manual redeploy trigger

When something goes wrong, the first place to look is the **Deployments tab** — it shows exactly what Coolify did and any error output.

---

## Routes

| Method | Path | What it does |
|--------|------|--------------|
| `POST` | `/companies/:slug/deploy` | Queue a deployment |
| `GET` | `/companies/:slug/deploy/status` | Returns `{ deployment, task }` — infra state + latest task |
| `DELETE` | `/companies/:slug/deploy` | Destroy the Coolify app (cleanup) |

`GET /deploy/status` returns two objects:
- `deployment` — the `company_deployments` row (persistent, what's running)
- `task` — the latest `deploy_tasks` row (event, with error message if failed)

---

## Where things live in the codebase

```
cmd/deployer/main.go               binary entry point
internal/deployer/
  config.go                        reads env vars, builds Config struct
  deployer.go                      worker loop + runDeploy + pollDeployment
  coolify.go                       Coolify API client (create, trigger, poll, delete)
internal/deploy/
  handler.go                       HTTP handlers (Trigger, GetStatus, Delete)
  coolify.go                       thin delete-only HTTP client for handler
internal/server/routes.go          route registration (search "Deploy pipeline")
models/deploy_task.go              deploy_tasks DB model
models/company_deployment.go       company_deployments DB model
migrations/20260511000001_...sql   both tables schema
```

---

## How to test it

### 1. Apply the migration

```bash
make migrate-up
# or: goose -dir migrations postgres "$DB_URL" up
```

### 2. Set env vars

```env
COOLIFY_TOKEN=your-api-token
COOLIFY_PROJECT_UUID=xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx
COOLIFY_SERVER_UUID=xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx
GITEA_TOKEN=your-gitea-token
```

### 3. Run the deployer

```bash
go run cmd/deployer/main.go
# → [deployer] started 2 workers
```

### 4. Trigger a build first, then deploy

```bash
# 1. Build (supervisor must be running)
curl -X POST -H "Authorization: Bearer $JWT" \
  https://api.kampai.dev/companies/test-co/build

# 2. Poll until completed
curl -H "Authorization: Bearer $JWT" \
  https://api.kampai.dev/companies/test-co/build/status

# 3. Deploy
curl -X POST -H "Authorization: Bearer $JWT" \
  https://api.kampai.dev/companies/test-co/deploy

# 4. Poll deploy status
curl -H "Authorization: Bearer $JWT" \
  https://api.kampai.dev/companies/test-co/deploy/status
# → { "deployment": { "status": "running", "fqdn": "https://test-co.apps.kampai.cloud" }, ... }

# 5. Hit the app
curl https://test-co.apps.kampai.cloud
```

### 5. Test redeploy

```bash
# Hit deploy again — deployer reuses the existing Coolify app UUID
curl -X POST -H "Authorization: Bearer $JWT" \
  https://api.kampai.dev/companies/test-co/deploy
```

### 6. Test cleanup

```bash
curl -X DELETE -H "Authorization: Bearer $JWT" \
  https://api.kampai.dev/companies/test-co/deploy
```

---

## Coolify setup TODO

### ☐ 1. Get API token → `COOLIFY_TOKEN`

1. Coolify dashboard → top-right avatar → **Profile**
2. Scroll to **API Tokens** section
3. **Create new token** → name it `kampai-deployer`
4. Copy it immediately (shown only once)

### ☐ 2. Get Server UUID → `COOLIFY_SERVER_UUID`

1. Coolify → **Servers** in left sidebar
2. Click your VPS
3. Copy the UUID from the URL bar:
   `https://coolify.yourhost.com/servers/XXXXXXXX-XXXX-XXXX-XXXX-XXXXXXXXXXXX`

### ☐ 3. Create a project, get its UUID → `COOLIFY_PROJECT_UUID`

1. Coolify → **Projects** → **New Project**
2. Name: `kampai-companies`
3. Click into the project
4. Copy UUID from URL:
   `https://coolify.yourhost.com/project/XXXXXXXX-XXXX-XXXX-XXXX-XXXXXXXXXXXX`

> Use **one project** for all company apps. Do not create a project per company.

### ☐ 4. Set up wildcard DNS

In your DNS provider (Cloudflare, etc.):

```
Type: A
Name: *.apps.kampai.cloud
Value: <your VPS IP>
TTL: auto
```

Coolify's proxy (Traefik/Caddy) will route each subdomain to the right container automatically.

### ☐ 5. Update template repo convention

Use the prompt in `plans/fullstack-convention.md` to update the Gitea template repo:
- Main service named `app`
- Listens on port 3000
- No host port bindings in `docker-compose.yml`

### ☐ 6. Add env vars to the kampai-api Coolify app

In Coolify, open the `kampai-api` application → **Environment** tab → add:

```
COOLIFY_TOKEN=...
COOLIFY_PROJECT_UUID=...
COOLIFY_SERVER_UUID=...
GITEA_TOKEN=...
```

---

## Error handling

- Failed deploys retry up to 3 times (configurable via `MaxRetries`)
- After 3 failures: `deploy_tasks.status = failed`, `company_deployments.status = failed`
- Stale `in_progress` tasks (>3h) are reset to `queued` by the recovery goroutine every 5 minutes
- When a deploy fails, check `task.error_msg` in `GET /deploy/status` — it shows the exact Coolify error
- For Coolify-side failures, check the Deployments tab in Coolify UI for full logs
