# Social Media API

Generates LinkedIn "Building in Public" posts (text + DALL-E image) for a company.

---

## Table Schema

| Column | Type | Description |
|---|---|---|
| `id` | BIGSERIAL | Primary key |
| `user_id` | BIGINT | Owner user ID |
| `company_id` | BIGINT | Associated company ID |
| `platform` | TEXT | Social platform (`linkedin`) |
| `title` | TEXT | Short headline for the post |
| `caption` | TEXT | Full post text (building-in-public tone) |
| `image_prompt` | TEXT | DALL-E prompt used to generate the image |
| `image_url` | TEXT | OpenAI-hosted image URL (temporary, may expire) |
| `image_base64` | TEXT | Base64-encoded image (persistent, use this for rendering) |
| `status` | TEXT | `"ongoing"` \| `"completed"` \| `"failed"` |
| `created_at` | TIMESTAMPTZ | Creation timestamp |

---

## Status Values

| Status | Meaning |
|---|---|
| `"ongoing"` | Background generation in progress |
| `"completed"` | Post and image successfully generated |
| `"failed"` | Generation failed at some step (all text fields empty) |

---

## Endpoints

### Generate a Post

```
POST /companies/:id/social-media/generate
Authorization: Bearer <token>
Content-Type: application/json

{
  "platform": "linkedin"   // optional, defaults to "linkedin"
}
```

**Response: 202 Accepted**
```json
{
  "id": 42,
  "status": "ongoing"
}
```

Generation happens asynchronously. Poll the status endpoint until `status !== "ongoing"`.

---

### Get a Post

```
GET /companies/:id/social-media/:postId
Authorization: Bearer <token>
```

**Response: 200 OK**
```json
{
  "id": 42,
  "user_id": 1,
  "company_id": 7,
  "platform": "linkedin",
  "title": "We just shipped our first beta feature 🚀",
  "caption": "Three weeks in and we shipped our first real feature today...",
  "image_prompt": "Clean product screenshot mockup on a dark background with purple gradient...",
  "image_url": "https://oaidalleapiprodscus.blob.core.windows.net/...",
  "image_base64": "iVBORw0KGgoAAAANSUhEUgAA...",
  "status": "completed",
  "created_at": "2026-03-27T12:00:00Z"
}
```

**Polling pattern:**
```js
async function waitForPost(companyId, postId) {
  while (true) {
    const res = await fetch(`/companies/${companyId}/social-media/${postId}`, { headers });
    const post = await res.json();
    if (post.status !== 'ongoing') return post;
    await new Promise(r => setTimeout(r, 2000));
  }
}
```

---

### List Posts

```
GET /companies/:id/social-media
Authorization: Bearer <token>
```

**Response: 200 OK**
```json
{
  "count": 3,
  "posts": [
    { "id": 42, "status": "completed", "title": "...", ... },
    { "id": 41, "status": "completed", "title": "...", ... },
    { "id": 40, "status": "failed",    "title": "",    ... }
  ]
}
```

Posts are ordered by `created_at DESC`.

---

## Rendering the Image

Use `image_base64` for persistent rendering. `image_url` is a temporary OpenAI-hosted URL that may expire.

```html
<img src="data:image/png;base64,{image_base64}" alt="Post image" />
```

```js
// React example
<img src={`data:image/png;base64,${post.image_base64}`} alt="Post image" />
```

---

## Platform Values

| Value | Status |
|---|---|
| `"linkedin"` | Supported |

More platforms coming soon.

---

## Background Pipeline

1. **Orchestrator** (port 9091) — generates a `social_media` strategy plan (cached per company; reused on subsequent requests)
2. **Social Agent** (port 9093) — generates JSON with `title`, `caption`, `image_prompt` from the strategy
3. **DALL-E 2** — generates a 256×256 image from `image_prompt`
4. Image is fetched and stored as both `image_url` and `image_base64`
