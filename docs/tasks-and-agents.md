# Company Agents & Agent Tasks API

All endpoints require a Bearer token in the `Authorization` header.

```
Authorization: Bearer <access_token>
```

---

## Overview

Every company has **4 predefined agents** that are automatically created when the company is created. They start with `status: "sleeping"`.

| Agent Name | Title |
|---|---|
| Developer Agent | Software Developer |
| Market Research Agent | Market Research Analyst |
| Marketing Agent | Marketing Specialist |
| CEO Assistant | Executive Assistant |

---

## Endpoints

### GET /companies/:id/agents

Returns all agents for a company.

**Response `200`**
```json
{
  "message": "Company agents fetched successfully",
  "data": [
    {
      "id": 1,
      "user_id": 42,
      "company_id": 7,
      "title": "Software Developer",
      "name": "Developer Agent",
      "description": "",
      "status": "sleeping",
      "avatar_url": "",
      "meta": null,
      "created_at": "2026-03-23T10:00:00Z",
      "updated_at": "2026-03-23T10:00:00Z"
    },
    {
      "id": 2,
      "user_id": 42,
      "company_id": 7,
      "title": "Market Research Analyst",
      "name": "Market Research Agent",
      "description": "",
      "status": "sleeping",
      "avatar_url": "",
      "meta": null,
      "created_at": "2026-03-23T10:00:00Z",
      "updated_at": "2026-03-23T10:00:00Z"
    }
  ]
}
```

---

### PATCH /companies/:id/agents/:agentId

Updates the status of a specific agent.

**Request body**
```json
{
  "status": "active"
}
```

| Field | Type | Required | Values |
|---|---|---|---|
| `status` | string | yes | `active`, `sleeping`, `deactive` |

**Response `200`**
```json
{
  "message": "Agent status updated successfully",
  "data": null
}
```

**Response `400`** — invalid status value
```json
{
  "message": "Invalid status. Must be one of: active, sleeping, deactive",
  "data": null
}
```

**Response `404`** — agent not found or doesn't belong to this company/user
```json
{
  "message": "Agent not found",
  "data": null
}
```

---

### GET /companies/:id/agents/:agentId/tasks

Returns all tasks for a specific agent.

**Response `200`**
```json
{
  "message": "Tasks fetched successfully",
  "data": [
    {
      "id": 1,
      "agent_id": 2,
      "user_id": 42,
      "title": "Research top 5 competitors",
      "description": "Focus on pricing and feature comparison",
      "status": "planned",
      "meta": {
        "priority": "high"
      },
      "created_at": "2026-03-23T10:05:00Z",
      "updated_at": "2026-03-23T10:05:00Z"
    }
  ]
}
```

---

### POST /companies/:id/agents/:agentId/tasks

Creates a task for a specific agent.

**Request body**
```json
{
  "title": "Research top 5 competitors",
  "description": "Focus on pricing and feature comparison",
  "status": "planned",
  "meta": {
    "priority": "high"
  }
}
```

| Field | Type | Required | Notes |
|---|---|---|---|
| `title` | string | yes | |
| `description` | string | no | |
| `status` | string | no | Defaults to `"planned"` |
| `meta` | object | no | Free-form JSON for any extra data |

**Response `201`**
```json
{
  "message": "Task created successfully",
  "data": {
    "id": 1,
    "agent_id": 2,
    "user_id": 42,
    "title": "Research top 5 competitors",
    "description": "Focus on pricing and feature comparison",
    "status": "planned",
    "meta": {
      "priority": "high"
    },
    "created_at": "2026-03-23T10:05:00Z",
    "updated_at": "2026-03-23T10:05:00Z"
  }
}
```

**Response `400`** — missing required field or invalid agent ID
```json
{
  "message": "Key: 'Title' Error:Field validation for 'Title' failed on the 'required' tag",
  "data": null
}
```

---

## Response envelope

All responses follow this shape:

```json
{
  "message": "...",
  "data": { ... } | [ ... ] | null
}
```

---

## Agent statuses

| Status | Meaning |
|---|---|
| `sleeping` | Default state, agent is inactive |
| `active` | Agent is enabled and running |
| `deactive` | Agent has been explicitly disabled |

## Task statuses

There is no server-side validation on task status — use whatever values make sense for your UI. Suggested values:

| Status | Meaning |
|---|---|
| `planned` | Default, task not yet started |
| `in_progress` | Task is being worked on |
| `done` | Task completed |
| `cancelled` | Task was cancelled |
