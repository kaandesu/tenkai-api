# Actions & Credit Tracking

This document covers the agent actions system and credit tracking endpoints added to the API.

---

## Overview

Every time an agent completes an operation (e.g. generating a landing page), an **agent action** is automatically recorded with the operation name and its credit cost. You can then query these actions and get a breakdown of credits spent per company.

---

## Endpoints

### `GET /actions` 🔒
Returns all agent actions for the authenticated user across all companies.

**Response `200`**
```json
{
  "count": 3,
  "actions": [
    {
      "id": 1,
      "agent_id": 10,
      "operation": "landing page creation",
      "credit_cost": 100,
      "created_at": "2026-04-01T14:05:00Z"
    }
  ]
}
```

---

### `GET /actions/paginated` 🔒
Same as above with row-index pagination.

**Query Params**

| Param | Type | Default | Description |
|-------|------|---------|-------------|
| `start` | int | `0` | Row offset (inclusive) |
| `end` | int | `50` | End index (exclusive), must be > `start` |

**Example:** `GET /actions/paginated?start=0&end=20`

**Response `200`** — same shape as `GET /actions`

---

### `GET /users/me/credits` 🔒
Returns the authenticated user's current credit balance.

**Response `200`**
```json
{
  "credits": 1500
}
```

---

### `GET /users/me/credit-summary` 🔒
Returns total credits spent grouped by company.

**Response `200`**
```json
{
  "summary": [
    {
      "company_id": 1,
      "company_name": "Acme Inc",
      "total_credits": 350
    },
    {
      "company_id": 2,
      "company_name": "Beta Corp",
      "total_credits": 125
    }
  ]
}
```

---

## Automatic Action Recording

Actions are recorded automatically — you don't need to call anything. Currently triggered when:

| Event | Operation | Agent | Credit Cost |
|-------|-----------|-------|-------------|
| Landing page generated successfully | `"landing page creation"` | Marketing Agent | `100` |

More agents will record actions as they are activated.

---

## Agent Action Object

```json
{
  "id": 1,
  "agent_id": 10,
  "operation": "landing page creation",
  "credit_cost": 100,
  "created_at": "2026-04-01T14:05:00Z"
}
```

| Field | Type | Description |
|-------|------|-------------|
| `id` | int | Unique action ID |
| `agent_id` | int | ID of the company agent that performed the action |
| `operation` | string | Human-readable description of what was done |
| `credit_cost` | int | Credits deducted for this operation |
| `created_at` | timestamp | When the action occurred |

---

## Credit Costs Reference

| Operation | Agent | Cost |
|-----------|-------|------|
| `"landing page creation"` | Marketing Agent | 100 |
| `"created a social post"` | Social Media Agent | 50 |
| `"market research"` | Market Research Agent | 75 |
| `"developer task"` | Developer Agent | 50 |
| `"executive assistance"` | CEO Assistant | 25 |
