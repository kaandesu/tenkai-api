# Landing Page Publishing API

This doc covers the two new endpoints and the updated list response added for publishing.
For the base landing page endpoints (generate, list, get) see `landing-pages-api.md`.

---

## What changed in existing responses

### GET /companies/:id/landing-pages

The list entries now include publish fields:

```json
{
  "count": 2,
  "landing_pages": [
    {
      "id": 7,
      "created_at": "2026-03-25T10:00:00Z",
      "html": "<!DOCTYPE html>...",
      "published": true,
      "slug": "acme-corp-a3f2b1",
      "published_at": "2026-03-25T11:30:00Z"
    },
    {
      "id": 5,
      "created_at": "2026-03-24T09:00:00Z",
      "html": "<!DOCTYPE html>...",
      "published": false,
      "slug": "acme-corp-7d21cc",
      "published_at": null
    }
  ]
}
```

- `published` — whether this page is currently live
- `slug` — the URL-safe identifier used to serve the page publicly
- `published_at` — ISO timestamp of when it was last published, `null` if never published or after unpublishing

### POST /companies/:id/generate

The creation response now also includes `slug` and `published`:

```json
{
  "id": 8,
  "html": "<!DOCTYPE html>...",
  "published": false,
  "slug": "acme-corp-f91e44"
}
```

A slug is generated automatically from the company name on every generation. Pages start unpublished.

---

## New endpoints

### PATCH /companies/:id/landing-pages/:pageId/publish

Publish or unpublish a specific landing page. Requires auth.

**Request**

```
PATCH /companies/3/landing-pages/7/publish
Authorization: Bearer <access_token>
Content-Type: application/json

{ "published": true }
```

Set `published: false` to unpublish.

**Response 200**

```json
{ "published": true }
```

**Response 400** — body missing or malformed

```json
{ "error": "field 'published' (bool) is required" }
```

**Response 404** — page not found or doesn't belong to this company/user

```json
{ "error": "landing page not found" }
```

---

### GET /p/:slug  *(public — no auth)*

Serves the raw HTML of a published landing page. Used as the public URL you share.

```
GET /p/acme-corp-a3f2b1
```

**Response 200**

```
Content-Type: text/html; charset=utf-8

<!DOCTYPE html>...
```

**Response 404** — slug doesn't exist or the page is not published (no body)

---

## Frontend implementation notes

### Typical publish flow

1. User is on the landing pages list — each row shows `published` status and `slug`.
2. User clicks "Publish" on a row → `PATCH /companies/:id/landing-pages/:pageId/publish` with `{ "published": true }`.
3. On success update local state: set `published: true`, store the returned state.
4. Show the public URL: `https://yourdomain.com/p/<slug>` with a copy button.
5. "Unpublish" button does the same call with `{ "published": false }`.

### Multiple pages can be published at once

Each page has its own slug and its own `published` flag. Publishing page B does not unpublish page A. You can show all currently live pages.

### Public URL construction

```
https://yourdomain.com/p/<slug>
```

The slug is available from the list response and the generate response — no extra fetch needed.

### Legacy pages (no slug)

Pages that existed before this migration have `slug: ""`. They cannot be served until regenerated. In the UI, disable the Publish button and show a "Regenerate to enable publishing" tooltip when `slug === ""`.
