# Social Media API — Twitter & LinkedIn

All social media generation (LinkedIn and Twitter/X) goes through a single unified route tree. The platform is a URL segment.

---

## Base URL pattern

```
/companies/:companyId/social-media/:media/...
```

`:media` values:
| Value | Platform |
|---|---|
| `linkedin` | LinkedIn post (title, caption, Pexels image) |
| `twitter` | X/Twitter tweet (posted live to X, Day N format) |

---

## Authentication

All endpoints require a JWT access token:

```
Authorization: Bearer <access_token>
```

---

## Endpoints

### Generate a post

```
POST /companies/:id/social-media/:media/generate
```

Returns `202 Accepted` immediately. Generation runs in the background. Poll the get endpoint until `status` is `completed` or `failed`.

**Request body:** empty `{}` (no body required)

**Response — 202:**

```json
{
  "id": 42,
  "status": "ongoing",
  "platform": "twitter"
}
```

**Response — 402** — insufficient credits  
**Response — 404** — company not found

---

### Get a single post

```
GET /companies/:id/social-media/:media/:postId
```

**Response — 200:**

```json
{
  "id": 42,
  "user_id": 1,
  "company_id": 7,
  "platform": "twitter",
  "title": "Day 3: Shipped the onboarding...",
  "caption": "Day 3: Shipped the onboarding flow. Cut signup steps from 7 to 3. 10 beta users. Live at https://api.agentcompany.cloud/p/my-slug #BuildWithKampai #BuildInPublic",
  "image_prompt": "",
  "image_url": "https://images.pexels.com/...",
  "image_base64": "",
  "tweet_id": "1912345678901234567",
  "posted_at": "2026-04-15T13:45:00Z",
  "status": "completed",
  "created_at": "2026-04-15T13:44:30Z"
}
```

**Status values:**
| Value | Meaning |
|---|---|
| `ongoing` | Generation / posting in progress |
| `completed` | Done — post is live |
| `failed` | Something went wrong |

**Platform-specific fields:**

_LinkedIn posts:_

- `title` — headline
- `caption` — full post text
- `image_prompt` — the DALL-E prompt used internally
- `image_url` — Pexels stock photo URL

_Twitter posts:_

- `caption` — the full tweet text that was posted to X
- `tweet_id` — real X tweet ID (empty until completed)
- `posted_at` — when the tweet went live on X
- `image_url` — Pexels image (stored for display, not attached to the tweet)
- `image_prompt` — empty (not used for Twitter)

---

### List posts for a platform

```
GET /companies/:id/social-media/:media
```

Returns posts for the specified platform only, newest first.

**Response — 200:**

```json
{
  "count": 3,
  "posts": [ ...array of post objects... ]
}
```

---

## Polling pattern

```
POST /companies/:id/social-media/twitter/generate
  → { "id": 42, "status": "ongoing" }

loop:
  GET /companies/:id/social-media/twitter/42
    → status "ongoing"  → wait 2s, retry
    → status "completed" → done
    → status "failed"    → show error
```

---

## What gets generated

### LinkedIn pipeline

1. Calls the orchestrator (CEO Assistant) to build a social media strategy plan
2. Plan is cached — subsequent calls for the same company reuse it
3. Calls the Social Media Agent (A2A, port 9093) → gets `{title, caption, image_prompt, search_query}`
4. Searches Pexels with `search_query` → stores `image_url`
5. Saves post as `completed`

### Twitter pipeline

1. Counts existing twitter posts for the company → derives Day N
2. Gathers real company data: waitlist signups, social posts created, landing pages built, published page URL, active agents, founder info
3. Calls the orchestrator for a twitter-specific strategy plan (cached separately from LinkedIn)
4. Calls the Social Media Agent with real data + day number → gets `{tweet, search_query}`
5. Searches Pexels with `search_query` → stores `image_url` (for display only, not attached to tweet)
6. Posts the tweet to X via OAuth 1.0a
7. Saves post as `completed` with `tweet_id` and `posted_at`

---

## Scheduling

The Twitter Agent and Social Media Agent both support scheduling through the existing `/companies/:id/schedule` system.

Enable schedule:

```
POST /companies/:id/schedule
{ "agent_name": "Social Media Agent" }   // LinkedIn
{ "agent_name": "Twitter Agent" }        // Twitter
```

Both route through `POST /internal/schedule/run` (scheduler service only).

---

## Required env vars

```
# Pexels (for image lookup — both platforms)
PEXELS_API_KEY=...

# OpenAI (for DALL-E — LinkedIn only, legacy /generate endpoint)
OPENAI_API_KEY=...

# Twitter / X (for posting tweets)
TWITTER_API_KEY=...
TWITTER_API_SECRET=...
TWITTER_ACCESS_TOKEN=...
TWITTER_ACCESS_TOKEN_SECRET=...
```

Twitter credentials need **Read and Write** permissions in the X Developer Portal. After changing permissions, regenerate your Access Token and Secret — existing tokens don't pick up the new permissions.

---

## Customizing AI behavior

The Social Media Agent prompt is in `internal/config/agents.yaml` under `"Social Media Agent"` → `system_prompt`. Edit the YAML and restart the server — no code changes needed. The prompt handles both platforms via a PLATFORM branch.

**Credits cost:** 50 credits per generation (both platforms).
