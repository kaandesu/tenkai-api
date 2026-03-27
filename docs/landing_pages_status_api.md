# Landing Pages — Status Field & Async Generation

## Status values

| Value | Meaning |
|---|---|
| `"ongoing"` | Generation is running in the background |
| `"completed"` | HTML is ready |
| `"failed"` | Generation encountered an error; `html` will be empty |

All existing rows default to `"completed"`.

---

## POST /companies/:id/generate — now returns 202

The endpoint returns immediately with `202 Accepted`:

```json
{ "id": 42, "status": "ongoing" }
```

Generation continues in the background. Poll until `status !== "ongoing"`.

---

## Polling pattern

```
POST /companies/:id/generate
→ 202 { "id": 42, "status": "ongoing" }

loop:
  GET /companies/:id/landing-pages/42
  → 200 { "id": 42, "status": "ongoing", "html": "", ... }   // still running
  wait N seconds

GET /companies/:id/landing-pages/42
→ 200 { "id": 42, "status": "completed", "html": "<!DOCTYPE html>...", ... }
```

Recommended poll interval: 5–10 seconds.

---

## Status in all responses

`status` is included in every landing page response:

- `GET /companies/:id/landing-pages` (list) — each entry contains `"status"`
- `GET /companies/:id/landing-pages/:pageId` — single page contains `"status"`
- `GET /companies/:id/landing-pages/latest` — latest completed page contains `"status"`

Note: `GET /latest` only returns pages with `status = "completed"`, so it will 404 while generation is in progress.
