# Scheduler Service

Agents can now run on automatic schedules — instead of only triggering on user API calls, they produce content (landing pages, social posts) autonomously throughout the day.

---

## How It Works

```
[Scheduler Service]  →  POST /internal/schedule/run  →  [API Service]  →  generation goroutine
      ↓                                                        ↓
  reads DB                                              deducts credits
  every 60s                                             dispatches agent
```

1. **User enables a schedule** via `POST /companies/:id/schedule`. Requires `run_background` permission on the account (admin-set).
2. A `scheduled_jobs` row is created with `next_run_at` set based on `runs_per_day` (e.g. 3x/day → every 8h).
3. The **scheduler service** (separate process/container) ticks every 60 seconds. It queries jobs where `status = 'active' AND next_run_at <= now + 10min`.
4. Each due job is dispatched with a **random jitter** offset (0–10 minutes, second precision) so 100 jobs never fire at the same instant.
5. The scheduler POSTs to an internal API endpoint with a shared secret header. The API deducts credits and triggers the agent generation.
6. After the dispatch, `next_run_at` is advanced by the interval. If credits are insufficient, the job is paused as `paused_no_credits`.

---

## Job Statuses

| Status | Meaning |
|--------|---------|
| `active` | Running normally |
| `paused` | Manually paused by user |
| `paused_no_credits` | Automatically paused — out of credits |
| `disabled` | Permanently disabled (via DELETE) |

---

## Agent Defaults (`runs_per_day`)

| Agent | Default runs/day | Interval |
|-------|-----------------|---------|
| Developer Agent | 1 | every 24h |
| Social Media Agent | 3 | every 8h |
| Market Research Agent | 1 | every 24h |
| Marketing Agent | 1 | every 24h |
| CEO Assistant | 1 | every 24h |

Users can override `runs_per_day` when enabling or updating a schedule.

---

## API Reference

All schedule endpoints require authentication (`Authorization: Bearer <token>`).

---

### Enable Schedule

```
POST /companies/:id/schedule
```

Requires `run_background` permission on the account. Creates a scheduled job for the given agent.

**Request body:**
```json
{
  "agent_name": "Social Media Agent",
  "runs_per_day": 3,
  "meta": {
    "platform": "linkedin"
  }
}
```

| Field | Required | Description |
|-------|----------|-------------|
| `agent_name` | Yes | Must match an agent name exactly |
| `runs_per_day` | No | Overrides the agent default |
| `meta` | No | Agent-specific params. Developer Agent uses `idea`, Social Media Agent uses `platform` |

**Response `201`:**
```json
{
  "id": 1,
  "user_id": 42,
  "company_id": 7,
  "agent_name": "Social Media Agent",
  "status": "active",
  "runs_per_day": 3,
  "next_run_at": "2026-04-06T16:00:00Z",
  "last_run_at": null,
  "last_status": null,
  "meta": { "platform": "linkedin" },
  "created_at": "2026-04-06T08:00:00Z",
  "updated_at": "2026-04-06T08:00:00Z"
}
```

**Error `403`:** Account does not have `run_background` enabled.  
**Error `409`:** A schedule already exists for this agent on this company.

---

### List Schedules

```
GET /companies/:id/schedule
```

Returns all scheduled jobs for a company.

**Response `200`:**
```json
{
  "count": 2,
  "schedules": [
    {
      "id": 1,
      "agent_name": "Social Media Agent",
      "status": "active",
      "runs_per_day": 3,
      "next_run_at": "2026-04-06T16:00:00Z",
      "last_run_at": "2026-04-06T08:00:00Z",
      "last_status": "completed"
    }
  ]
}
```

---

### Update Schedule

```
PATCH /companies/:id/schedule/:agentName
```

Pause, resume, or change frequency. Use URL-encode the agent name (e.g. `Social%20Media%20Agent`).

**Pause a job:**
```json
{ "action": "pause" }
```

**Resume a paused job (including `paused_no_credits`):**
```json
{ "action": "resume" }
```

**Change frequency:**
```json
{ "runs_per_day": 5 }
```

**Resume and change frequency at once:**
```json
{ "action": "resume", "runs_per_day": 2 }
```

**Response `200`:** Updated `ScheduledJob` object (same shape as enable response).

---

### Disable Schedule

```
DELETE /companies/:id/schedule/:agentName
```

Sets the job to `disabled`. Does not delete the row — history is preserved.

**Response `200`:**
```json
{ "status": "disabled" }
```

---

## Meta Field Guide

The `meta` field passes agent-specific parameters for each scheduled run.

**Developer Agent:**
```json
{ "idea": "a landing page for our Q2 product launch" }
```
If `idea` is empty, the agent generates from company context.

**Social Media Agent:**
```json
{ "platform": "linkedin" }
```
If `platform` is empty, falls back to the `social.default_platform` in app config (`linkedin`).

---

## Config Reference (`app.yaml`)

```yaml
scheduler:
  tick_interval_seconds: 60    # how often the scheduler checks for due jobs
  jitter_window_minutes: 10    # max random delay applied to spread out concurrent jobs
```

---

## Credit Behavior

- Credits are deducted **at dispatch time** (same atomic logic as on-demand generation).
- If a user has insufficient credits when a job fires, the job is automatically set to `paused_no_credits`.
- **Resume is manual**: the user must call `PATCH` with `action: resume` after adding credits.
- Cost per run is the same as on-demand: **Developer Agent = 50 credits, Social Media Agent = 50 credits**.
