# Deployment API — Frontend Reference

All routes require `Authorization: Bearer <token>`.  
`:id` is the company **slug** (e.g. `my-company`).

---

## Route Summary

| Method | Path | Purpose |
|--------|------|---------|
| `POST` | `/companies/:id/deploy` | Queue a new deployment |
| `GET` | `/companies/:id/deploy/status` | Current deployment + latest task |
| `POST` | `/companies/:id/deploy/cancel` | Cancel active task (no infra change) |
| `GET` | `/companies/:id/deploy/tasks` | Paginated task history with errors |
| `DELETE` | `/companies/:id/deploy` | Permanently destroy the Coolify app |

---

## Status Reference

### `DeployTask.status`

| Status | Meaning |
|--------|---------|
| `queued` | Waiting for a worker |
| `in_progress` | Worker is actively deploying |
| `completed` | Coolify confirmed success |
| `failed` | All retries exhausted — check `error_msg` |
| `cancelled` | Cancelled by user |

### `CompanyDeployment.status`

| Status | Meaning |
|--------|---------|
| `creating_resource` | Worker is registering the app in Coolify |
| `deploying` | Coolify is building/starting the container |
| `running` | App is live |
| `failed` | Last deploy failed after all retries |
| `destroyed` | App was deleted via `DELETE /deploy` |

---

## POST `/companies/:id/deploy`

Queue a new deployment. Requires a completed build to exist first.

**Body:** none

**202 — Queued:**
```json
{ "message": "Deployment queued", "data": { "task_id": "uuid" } }
```

**400** — No completed build exists. Show: "Build the project first."  
**409** — A deploy is already running. Disable the deploy button and show the current task status.

Show a **Deploy** button when `deployment` is null, `deployment.status` is `running` or `failed`, or `task.status` is `cancelled`.  
Disable the button while `task.status` is `queued` or `in_progress`.  
After a 202, start polling `GET /deploy/status` every 5–10 seconds.

---

## GET `/companies/:id/deploy/status`

Single source of truth. Poll this to drive the UI.

**200:**
```json
{
  "message": "Deploy status",
  "data": {
    "deployment": {
      "id": "uuid",
      "company_slug": "my-company",
      "fqdn": "https://my-company.apps.kampai.cloud",
      "repo_url": "https://git.kampai.cloud/kampai/my-company",
      "branch": "main",
      "status": "running",
      "created_at": "2026-05-14T10:00:00Z",
      "updated_at": "2026-05-14T10:03:21Z"
    },
    "task": {
      "id": "uuid",
      "status": "completed",
      "error_msg": "",
      "retry_count": 0,
      "max_retries": 3,
      "created_at": "2026-05-14T10:00:00Z",
      "claimed_at": "2026-05-14T10:00:05Z",
      "completed_at": "2026-05-14T10:03:21Z",
      "updated_at": "2026-05-14T10:03:21Z"
    }
  }
}
```

`deployment` is `null` if never deployed. `task` is `null` if no task exists yet.

**What to show:**

| State | UI |
|-------|----|
| `deployment` null | "Not deployed yet" + Deploy button |
| `deployment.status == "running"` | Live URL (`fqdn`) as a link + Redeploy button |
| `task.status == "in_progress"` or `deployment.status == "deploying"` | Progress indicator + Cancel button |
| `task.status == "queued"` | "Waiting in queue…" + Cancel button |
| `task.status == "failed"` | Error message from `task.error_msg` + Retry button |
| `task.status == "cancelled"` | "Last deployment was cancelled." + Deploy button |
| `deployment.status == "destroyed"` | Treat as never deployed |

---

## POST `/companies/:id/deploy/cancel`

Cancel the active deploy task. Does **not** touch Coolify infrastructure — a running app stays running.

**Body:** none

**200 — Cancelled:**
```json
{ "message": "Deployment cancelled", "data": null }
```

**409** — No active task to cancel. Hide the Cancel button in this state.

**Cancellation behaviour:**
- `queued` → task is immediately stopped, nothing runs
- `in_progress` → the Coolify deployment is cancelled immediately via API; the app will not finish deploying

After a successful cancel, refetch `GET /deploy/status`. Show the Cancel button only when `task.status` is `queued` or `in_progress`.

---

## GET `/companies/:id/deploy/tasks`

Task history for a timeline or log view, including error messages from failed attempts.

**Query params:**

| Param | Default | Max | Description |
|-------|---------|-----|-------------|
| `limit` | `10` | `50` | Tasks per page |
| `offset` | `0` | — | Pagination offset |

**200:**
```json
{
  "message": "Deployment tasks",
  "data": {
    "tasks": [
      {
        "id": "uuid",
        "status": "completed",
        "error_msg": "",
        "retry_count": 0,
        "max_retries": 3,
        "created_at": "2026-05-14T10:00:00Z",
        "claimed_at": "2026-05-14T10:00:05Z",
        "completed_at": "2026-05-14T10:03:21Z",
        "updated_at": "2026-05-14T10:03:21Z"
      },
      {
        "id": "uuid",
        "status": "failed",
        "error_msg": "Coolify deployment failed with status=failed",
        "retry_count": 3,
        "max_retries": 3,
        "created_at": "2026-05-14T09:50:00Z",
        "claimed_at": "2026-05-14T09:50:05Z",
        "completed_at": null,
        "updated_at": "2026-05-14T10:00:00Z"
      }
    ],
    "limit": 10,
    "offset": 0
  }
}
```

Tasks are newest first. `error_msg` is empty string when there is no error. `tasks` is `[]` when no history exists.

Show a coloured badge per task: green = completed, red = failed, yellow = queued/in_progress, grey = cancelled.  
For failed tasks show `error_msg` inline (e.g. collapsed "Details").  
Load more by incrementing `offset` by `limit`.

---

## DELETE `/companies/:id/deploy`

Permanently destroy the Coolify application. Cannot be undone — removes all containers, volumes, and config.

**Body:** none

**200 — Destroyed:**
```json
{ "message": "Deployment destroyed", "data": null }
```

**404** — No deployment to destroy.  
**410** — Already destroyed. Hide the destroy button in this state.

Show this behind a confirmation dialog. Only show when `deployment.status` is `running` or `failed`.  
After success, treat the company as never deployed.
