# Build Supervisor API

The build supervisor lets Kampai automatically build a full-stack MVP for a company using Claude Code CLI agents. This doc covers everything the frontend needs to trigger, monitor, and interact with a build.

---

## How it works (overview)

1. User creates a company → a Gitea repo is automatically forked from the template (background, ~10–30s)
2. User (or frontend) triggers a build → a job is queued
3. The supervisor binary picks up the job, clones the repo, generates a plan, and spawns a Claude Code agent
4. The agent writes code, commits, and pushes autonomously
5. When the agent needs a secret (API key etc.) it raises a Gitea issue → the frontend shows it as an "issue" the user must respond to
6. When done, the task status changes to `completed`

---

## Authentication

All build endpoints require a valid JWT Bearer token (same as all other `/companies/*` routes).

```
Authorization: Bearer <access_token>
```

---

## Endpoints

### 1. Create company (repo is created automatically)

```
POST /companies
```

**Body:**
```json
{
  "name": "My Startup",
  "description": "A SaaS for managing invoices with Stripe payments and email notifications."
}
```

**Response `201`:**
```json
{
  "message": "Company created successfully",
  "data": {
    "id": 42,
    "slug": "my-startup",
    "name": "My Startup",
    "description": "...",
    "created_at": "2026-05-08T12:00:00Z"
  }
}
```

> **Important:** After the response is returned, the system forks the Gitea template repo and writes `IDEA.md` in the background (~10–30s). The build can be triggered immediately — the build endpoint will also ensure the repo exists before queuing.

The **slug** is auto-generated from the name (lowercase, non-alphanumeric → `-`). Use the slug for all build endpoints below.

---

### 2. Trigger a build

```
POST /companies/:slug/build
```

No request body needed.

**Response `202`:**
```json
{
  "message": "Build queued",
  "data": {
    "task_id": "a1b2c3d4-..."
  }
}
```

**Response `409`** (already building):
```json
{
  "message": "A build is already in progress for this company"
}
```

> This is the **FullStack Agent trigger button**. One click → call this endpoint.

---

### 3. Poll build status

```
GET /companies/:slug/build/status
```

Poll this every **5 seconds** to show progress to the user.

**Response `200`:**
```json
{
  "message": "Build status",
  "data": {
    "id": "a1b2c3d4-...",
    "company_slug": "my-startup",
    "status": "in_progress",
    "retry_count": 0,
    "max_retries": 3,
    "error_msg": "",
    "plan": { ... },
    "progress": { ... },
    "created_at": "2026-05-08T12:00:00Z",
    "claimed_at": "2026-05-08T12:00:05Z",
    "completed_at": null
  }
}
```

**Status values:**

| Status | Meaning |
|--------|---------|
| `queued` | Job is waiting for a worker to pick it up |
| `in_progress` | Worker claimed it — agent is running |
| `completed` | Agent finished, code pushed to Gitea |
| `failed` | All retries exhausted, see `error_msg` |
| `cancelled` | Manually cancelled (not implemented yet) |

**`plan` field** (once generated, ~30s after `in_progress`):
```json
{
  "milestones": [
    {
      "id": "m1",
      "title": "Database schema + auth",
      "tasks": [...],
      "estimated_turns": 30
    }
  ],
  "estimated_total_turns": 150
}
```

**`progress` field:**
```json
{
  "current_milestone": "m2",
  "completed_milestones": ["m1"],
  "status": "in_progress",
  "last_updated": "2026-05-08T12:05:00Z"
}
```

**Response `404`**: No build has been triggered yet for this company.

---

### 4. List pending issues (env/approval requests)

```
GET /companies/:slug/build/issues
```

The agent may need API keys or user approvals during the build. Poll this alongside `/build/status` to show the user what they need to provide.

**Response `200`:**
```json
{
  "message": "Issues fetched",
  "data": [
    {
      "id": 12,
      "type": "env",
      "title": "[my-startup][env][stripe] STRIPE_SECRET_KEY",
      "body": "The build agent needs STRIPE_SECRET_KEY...",
      "status": ["requested"]
    },
    {
      "id": 13,
      "type": "approval",
      "title": "[my-startup][approval] Ready to deploy to staging?",
      "body": "...",
      "status": ["pending"]
    }
  ]
}
```

**Issue types:**

| `type` | What it means |
|--------|---------------|
| `env` | Agent needs an environment variable (API key, secret, etc.) |
| `approval` | Agent needs a yes/no decision before continuing |

**Status labels for `env` issues:**

| Label | Meaning |
|-------|---------|
| `requested` | Waiting for user to provide the value |
| `inputed` | User submitted the value, supervisor processing |
| `validated` | Supervisor wrote the value to `.env`, agent will pick it up |
| `in-progress` | Agent is using the value |
| `completed` | Done |

**Status labels for `approval` issues:**

| Label | Meaning |
|-------|---------|
| `pending` | Waiting for user decision |
| `approved` | User approved |
| `rejected` | User rejected |

---

### 5. Respond to an issue

```
POST /companies/:slug/build/issues/:issueId/respond
```

**For `env` issues** (provide the secret value):
```json
{
  "envs": [{ "STRIPE_SECRET_KEY": "sk_test_abc123" }]
}
```

Multiple keys at once:
```json
{
  "envs": [
    { "STRIPE_SECRET_KEY": "sk_test_abc123" },
    { "STRIPE_PUBLISHABLE_KEY": "pk_test_def456" }
  ]
}
```

**For `approval` issues:**
```json
{ "decision": "approved" }
```
or
```json
{ "decision": "rejected" }
```

**Response `200`:**
```json
{ "message": "Response submitted" }
```

After this call the label on the Gitea issue changes and the supervisor writes the value to the workspace `.env` file. The agent reads it on its next iteration (~30s delay max).

---

### 6. Update idea mid-build

```
PATCH /companies/:slug/idea
```

Update the IDEA.md in the Gitea repo. The agent will see the updated requirements on its next file read.

**Body:**
```json
{
  "description": "Updated product description with new requirements..."
}
```

**Response `200`:**
```json
{ "message": "Idea updated" }
```

---

## FullStack Agent

The FullStack Agent is available in the marketplace (`id: "fullstack-agent"`). Users hire it from the marketplace. Once hired, show a **"Build MVP"** button on the company page.

The button calls:
```
POST /companies/:slug/build
```

That's it. The backend handles everything else.

**Polling loop for the build UI:**
```
every 5s: GET /companies/:slug/build/status
every 10s: GET /companies/:slug/build/issues
```

Show the user:
- Current status badge (`queued` → `in_progress` → `completed`)
- Milestone progress (from `data.progress.completed_milestones`)
- Any pending issues that need their input

---

## Hiring the FullStack Agent

The FullStack Agent is in the marketplace like other agents. Use the existing hire flow:

```
POST /marketplace/fullstack-agent/hire
```

Body:
```json
{ "company_id": 42 }
```

Since `hire_cost: 0`, this succeeds for any user. Once hired, the company has the agent and the "Build MVP" button should appear.

Check if hired:
```
GET /companies/:id/agents
```
Look for `agent_id` matching `fullstack-agent` in the response.

---

## Workspace and Git

- Repo lives at: `https://git.agentcompany.cloud/kampaiadmin/{slug}`
- Local workspace on the server: `/workspace/{slug}/`
- The workspace persists between builds (second build does `git pull` not fresh clone)
- Up to **2 companies** can build simultaneously (configured in `supervisor.worker_count`)
- Each company always uses its own isolated directory — no cross-company conflicts

---

## Error states

If `status = "failed"`, show `data.error_msg` to the user. Common causes:
- Agent ran out of turns (Claude hit `--max-turns` limit) — retry is automatic up to 3x
- Gitea auth failure (GITEA_TOKEN expired)
- Anthropic API error

After 3 failed retries the task stays `failed` permanently. The user can trigger a new build (it will create a new task row and continue from where the code is in the repo).

---

## curl examples

```bash
TOKEN="your-jwt-token"
SLUG="my-startup"
BASE="http://localhost:8080"

# Trigger build
curl -X POST "$BASE/companies/$SLUG/build" \
  -H "Authorization: Bearer $TOKEN"

# Poll status
curl "$BASE/companies/$SLUG/build/status" \
  -H "Authorization: Bearer $TOKEN" | jq .data.status

# Check for pending issues
curl "$BASE/companies/$SLUG/build/issues" \
  -H "Authorization: Bearer $TOKEN" | jq .

# Respond with an API key
curl -X POST "$BASE/companies/$SLUG/build/issues/12/respond" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"envs": [{"STRIPE_SECRET_KEY": "sk_test_abc123"}]}'

# Update idea
curl -X PATCH "$BASE/companies/$SLUG/idea" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"description": "A todo app with Stripe billing and email notifications."}'
```
