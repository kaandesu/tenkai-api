# Kampai API — Frontend Reference

This document covers authentication and the landing page generation endpoints.

---

## Authentication

All protected endpoints require a Bearer token in the `Authorization` header.

### Sign Up

```
POST /auth/signup
```

**Request body:**
```json
{
  "email": "user@example.com",
  "password": "your-password"
}
```

**Response 201:**
```json
{
  "access_token": "<jwt>",
  "refresh_token": "<jwt>",
  "expires_in": 3600
}
```

---

### Log In

```
POST /auth/login
```

**Request body:**
```json
{
  "email": "user@example.com",
  "password": "your-password"
}
```

**Response 200:**
```json
{
  "access_token": "<jwt>",
  "refresh_token": "<jwt>",
  "expires_in": 3600
}
```

---

### Using the token

Include the `access_token` in all authenticated requests:

```
Authorization: Bearer <access_token>
```

---

## Landing Page Endpoints

### Generate a Landing Page

```
POST /companies/:id/generate
```

**Auth:** Required

**Request body:**
```json
{
  "idea": "string"
}
```

**Responses:**

| Status | Meaning |
|--------|---------|
| 201 | Landing page generated successfully |
| 400 | Missing `idea` field |
| 404 | Company not found, or does not belong to the authenticated user |
| 500 | Orchestrator or frontend agent failed |

**Response 201:**
```json
{
  "id": 1,
  "html": "<!DOCTYPE html><html>...</html>"
}
```

The `html` field is a complete, self-contained `index.html` minified to a single line. It is safe to write directly to a file or inject into an iframe via `srcdoc`.

#### Timing

**This endpoint is slow.** It runs two AI agents sequentially (an orchestrator followed by a Claude Code frontend agent). Expect the request to take **2–10 minutes** under normal conditions.

The HTTP connection is held open for the full duration. The server allows up to **20 minutes** before timing out. Set your HTTP client timeout accordingly — do not use a short default timeout or the request will be cancelled before the response arrives.

**curl example:**

```bash
curl -X POST https://api.kampai.com/companies/7/generate \
  -H "Authorization: Bearer <access_token>" \
  -H "Content-Type: application/json" \
  -d '{"idea": "A B2B SaaS tool that helps small law firms automate client intake forms and document collection"}' \
  --max-time 1200
```

---

### Get the Latest Landing Page

```
GET /companies/:id/landing-page
```

**Auth:** Required

Returns the most recently generated landing page for the given company.

**Responses:**

| Status | Meaning |
|--------|---------|
| 200 | Landing page found |
| 404 | Company not found, or no landing page has been generated yet |

**Response 200:**
```json
{
  "id": 1,
  "user_id": 42,
  "company_id": 7,
  "html": "<!DOCTYPE html><html>...</html>",
  "created_at": "2026-03-20T16:53:04Z"
}
```

**curl example:**

```bash
curl https://api.kampai.com/companies/7/landing-page \
  -H "Authorization: Bearer <access_token>"
```

---

## LandingPage Object

```json
{
  "id": 1,
  "user_id": 42,
  "company_id": 7,
  "html": "<!DOCTYPE html><html>...</html>",
  "created_at": "2026-03-20T16:53:04Z"
}
```

| Field | Type | Notes |
|-------|------|-------|
| `id` | number | Unique identifier for this landing page |
| `user_id` | number | ID of the user who generated it |
| `company_id` | number | ID of the associated company |
| `html` | string | Complete `index.html`, minified to a single line |
| `created_at` | string | ISO 8601 UTC timestamp |
