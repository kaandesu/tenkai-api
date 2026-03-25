# Landing Pages API

All routes require:

```
Authorization: Bearer <access_token>
```

---

### POST /companies/:id/generate

Generate a new landing page for a company.

**Body**

```json
{ "idea": "A SaaS tool for scheduling cat grooming appointments" }
```

**Response 201**

```json
{ "id": 7, "html": "<!DOCTYPE html>..." }
```

---

### GET /companies/:id/landing-pages

List all landing pages created for a company — returns count and a lightweight list (no HTML).

**Response 200**

```json
{
  "count": 3,
  "landing_pages": [
    { "id": 7, "created_at": "2026-03-24T11:00:00Z" },
    { "id": 5, "created_at": "2026-03-23T09:30:00Z" },
    { "id": 2, "created_at": "2026-03-20T14:15:00Z" }
  ]
}
```

Ordered newest first.

**Response 404** — company not found

---

### GET /companies/:id/landing-pages/:pageId

Fetch a specific landing page by ID, including the full HTML.

**Response 200**

```json
{
  "id": 7,
  "user_id": 1,
  "company_id": 3,
  "html": "<!DOCTYPE html>...",
  "created_at": "2026-03-24T11:00:00Z"
}
```

**Response 404** — landing page not found (or doesn't belong to this company/user)

---

### GET /companies/:id/landing-page

Returns the most recently generated landing page (existing route, unchanged).

**Response 200** — full landing page object (same shape as above)

**Response 404** — no landing page exists yet
