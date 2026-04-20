# Admin Configuration API

The admin configuration feature provides a runtime key-value store for application-wide settings. Admins can read and update these values without redeploying. Currently the primary setting is `starting_credits` — the number of credits given to each newly registered user.

---

## Common response envelope

```json
{
  "message": "Human-readable result",
  "data": { ... }
}
```

---

## Configuration object

```json
{
  "key": "starting_credits",
  "value": "500",
  "description": "Credits awarded to a new user on registration",
  "created_at": "2026-04-17T00:00:00Z",
  "updated_at": "2026-04-17T00:00:00Z"
}
```

### Field reference

| Field | Type | Description |
|-------|------|-------------|
| `key` | string | Unique config key |
| `value` | string | Current value (always a string — parse to the expected type) |
| `description` | string | Human-readable explanation of the setting |
| `created_at` | string | ISO 8601 timestamp |
| `updated_at` | string | ISO 8601 timestamp, updated on every write |

### Available keys

| Key | Value type | Default | Description |
|-----|-----------|---------|-------------|
| `starting_credits` | integer | 500 | Credits given to every newly registered user |

---

## Admin endpoints

All endpoints require authentication **and** `role: "admin"`.

**Header:** `Authorization: Bearer <token>`

---

### Get current configuration

Returns all configuration entries.

```
GET /admin/configuration
```

**Response 200**

```json
{
  "message": "Configuration fetched successfully",
  "data": [
    {
      "key": "starting_credits",
      "value": "500",
      "description": "Credits awarded to a new user on registration",
      "created_at": "2026-04-17T00:00:00Z",
      "updated_at": "2026-04-17T00:00:00Z"
    }
  ]
}
```

| Status | Meaning |
|--------|---------|
| 200 | Success |
| 401 | Not authenticated |
| 403 | Not an admin |
| 500 | Database error |

---

### Update configuration

Updates one or more configuration values. Only keys present in the request body are changed.

```
PATCH /admin/configuration
```

**Request body**

```json
{
  "starting_credits": 1000
}
```

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `starting_credits` | integer | at least one field required | New credits for newly registered users. Must be `>= 0`. |

**Response 200** — returns the full updated configuration array

```json
{
  "message": "Configuration updated successfully",
  "data": [
    {
      "key": "starting_credits",
      "value": "1000",
      "description": "Credits awarded to a new user on registration",
      "created_at": "2026-04-17T00:00:00Z",
      "updated_at": "2026-04-17T12:34:56Z"
    }
  ]
}
```

| Status | Meaning |
|--------|---------|
| 200 | Updated successfully |
| 400 | No fields provided, or `starting_credits` is negative |
| 401 | Not authenticated |
| 403 | Not an admin |
| 500 | Database error |

---

## Effect on user registration

When a new user signs up via `POST /auth/signup`, the server reads `starting_credits` from the `admin_configuration` table and sets `users.credits` to that value. If the DB read fails for any reason, it falls back to the value in `app.yaml` (`user.starting_credits`).

New users also have `run_background` set to `true` by default.
