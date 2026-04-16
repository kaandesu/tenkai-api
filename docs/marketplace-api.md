# Marketplace API

The marketplace lets users browse available AI agents and hire them into a specific company. Each agent has a one-time `hire_cost` (credits) to add to a company, and a `cost_per_run` charged on every operation.

---

## Common response envelope

```json
{
  "message": "Human-readable result",
  "data": { ... }
}
```

---

## Agent object

All marketplace endpoints return agents in this shape:

```json
{
  "id": "developer-agent",
  "name": "Developer Agent",
  "title": "Software Developer",
  "role": "Full-Stack Builder",
  "department": "Engineering",
  "tier": "SENIOR",
  "metrics": {
    "speed": 4,
    "quality": 5,
    "creativity": 3,
    "autonomy": 4
  },
  "hire_cost": 100,
  "cost_per_run": 50,
  "image": "https://placehold.co/300x200/1a0a2e/6ee7b7?text=DA",
  "panel_image": "https://placehold.co/480x160/1a0a2e/6ee7b7?text=Developer+Agent",
  "about": "Designs and ships production-ready landing pages...",
  "capabilities": [
    "Landing page creation",
    "HTML/CSS generation",
    "Responsive layout design",
    "Copy writing and CTA optimization",
    "A/B test variant creation"
  ],
  "available": true
}
```

### Field reference

| Field | Type | Description |
|-------|------|-------------|
| `id` | string | Stable slug identifier (e.g. `"developer-agent"`) |
| `name` | string | Human-readable display name |
| `title` | string | Job title shown on the agent card |
| `role` | string | Short role label (e.g. `"Full-Stack Builder"`) |
| `department` | string | Department grouping (Engineering, Marketing, Research, Operations) |
| `tier` | string | `"MID"`, `"SENIOR"`, or `"LEAD"` |
| `metrics` | object | Scores 1–5: `speed`, `quality`, `creativity`, `autonomy` |
| `hire_cost` | int | One-time credits to add the agent to a company |
| `cost_per_run` | int | Credits deducted each time the agent runs a task |
| `image` | string | Card thumbnail URL (300×200) |
| `panel_image` | string | Detail panel banner URL (480×160) |
| `about` | string | Agent description paragraph |
| `capabilities` | string[] | Bullet-point list of what the agent can do |
| `available` | bool | Whether the agent can currently be hired (toggled by admin) |
| `visible` | bool | Whether the agent appears in the public marketplace listing (toggled by admin) |

### Available agents

| ID | Name | Hire cost | Per-run cost |
|----|------|-----------|--------------|
| `developer-agent` | Developer Agent | 100 | 50 |
| `market-research-agent` | Market Research Agent | 150 | 75 |
| `marketing-agent` | Marketing Agent | 200 | 100 |
| `social-media-agent` | Social Media Agent | 80 | 40 |
| `ceo-assistant` | CEO Assistant | 0 | 25 |

> **Note:** `ceo-assistant` is automatically seeded into every company on creation (hire cost: 0). Attempting to hire it again returns `409 Conflict`.

---

## User endpoints

Require a valid Bearer JWT token (`Authorization: Bearer <token>`).

---

### List available agents

Returns only agents where `visible: true`. Each agent in the response still includes the `available` field so the frontend can disable the hire button when `available: false`.

```
GET /marketplace
```

**Response 200**

```json
{
  "message": "Marketplace agents fetched successfully",
  "data": [ /* array of agent objects */ ]
}
```

---

### Hire an agent

Pays the agent's `hire_cost` from the user's credit balance and adds the agent to the specified company. The hired agent immediately appears in `GET /companies/:id/agents`.

```
POST /marketplace/:agentId/hire
```

**Path param**

| Param | Description |
|-------|-------------|
| `agentId` | Agent slug, e.g. `developer-agent` |

**Request body**

```json
{
  "company_id": 123
}
```

**Responses**

| Status | Meaning |
|--------|---------|
| 201 | Agent hired — returns the new `company_agent` object |
| 400 | `company_id` missing |
| 402 | Insufficient credits |
| 403 | Agent not available, or company doesn't belong to the user |
| 404 | Agent ID not found in config |
| 409 | Agent already hired for this company |

**201 response body**

```json
{
  "message": "Agent hired successfully",
  "data": {
    "id": 42,
    "user_id": 7,
    "company_id": 123,
    "name": "Developer Agent",
    "title": "Software Developer",
    "status": "sleeping",
    "created_at": "2026-04-16T10:00:00Z",
    "updated_at": "2026-04-16T10:00:00Z"
  }
}
```

After hiring, the agent is available under `GET /companies/:id/agents` and can be activated via `PATCH /companies/:id/agents/:agentId`.

---

## Admin endpoints

Require authentication **and** `role: "admin"`.

---

### List all marketplace agents (admin)

Returns all agents including those with `available: false`.

```
GET /admin/marketplace
```

**Response 200**

```json
{
  "message": "Marketplace agents fetched successfully",
  "data": [ /* array of agent objects, including available: false entries */ ]
}
```

---

### Toggle agent availability or visibility

Flips the current boolean value of `available` or `visible` for an agent. No request body needed — the server reads the current DB value and inverts it.

```
PATCH /admin/marketplace/:agentId/:field
```

**Path params**

| Param | Values | Effect |
|-------|--------|--------|
| `agentId` | Agent slug, e.g. `social-media-agent` | Identifies the agent |
| `field` | `availability` | Toggles `available` (hire button on/off) |
| | `visibility` | Toggles `visible` (show/hide in public listing) |

**Two distinct behaviours**

- `visibility` — controls whether the agent appears in `GET /marketplace`. Hidden agents (`visible: false`) are not returned to users at all.
- `availability` — the agent is still visible in the listing but the hire button should be disabled. `POST /marketplace/:agentId/hire` returns 403 when `available: false`.

**No request body required.**

**Responses**

| Status | Meaning |
|--------|---------|
| 200 | Toggled successfully |
| 400 | `field` is not `availability` or `visibility` |
| 404 | Agent ID not found in `marketplace_agents` table |

**Examples**

```
PATCH /admin/marketplace/social-media-agent/visibility
PATCH /admin/marketplace/developer-agent/availability
```

---

## Credit flow

1. User calls `POST /marketplace/:agentId/hire` with a `company_id`.
2. Server atomically deducts `hire_cost` credits from `users.credits` (fails with 402 if balance is too low).
3. A `company_agents` row is created — the agent is now part of the company.
4. Each time the agent runs a task (landing page generation, social post, etc.), `cost_per_run` credits are deducted via the credits middleware.

---

## DB tables affected

| Table | Change |
|-------|--------|
| `marketplace_agents` | New table — one row per agent slug, stores `available` toggle |
| `company_agents` | A new row is inserted here when a user hires an agent |
| `users.credits` | `hire_cost` is deducted atomically on hire |
