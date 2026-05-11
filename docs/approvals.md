# Build Tickets / Approvals — Frontend Reference

When a build is running, the agent may need input from the user before it can proceed. These are exposed as **tickets** — structured issues that the user fills in. There are two types: `ENV` (a value the user must provide, usually an API key or config) and `APPROVAL` (a yes/no decision).

The frontend should have a dedicated page for this — something like a checklist or task list the user works through. Poll the list endpoint while a build is active. When all tickets are `COMPLETED`, the build can proceed without interruption.

---

## Endpoints

All routes are authenticated (`Authorization: Bearer <token>`) and scoped to a company slug.

---

### Get tickets

```
GET /companies/:slug/build/issues
```

Returns all tickets — both open and completed — for this company's build.

**Response**
```json
{
  "message": "Issues fetched",
  "data": [
    {
      "id": 42,
      "type": "ENV",
      "key": "OPENAI_API_KEY",
      "milestone": "m8-ai-integration",
      "title": "[my-co][ENV:OPENAI_API_KEY][m8-ai-integration] OpenAI API Key",
      "body": "{\n  \"key\": \"OPENAI_API_KEY\",\n  \"description\": \"OpenAI API key for AI features...\",\n  \"required_by_milestone\": \"m8-ai-integration\",\n  \"setup_steps\": \"Create account at platform.openai.com → API Keys → ...\"\n}",
      "labels": ["requested"],
      "status": "OPEN"
    },
    {
      "id": 43,
      "type": "APPROVAL",
      "key": "enable-stripe",
      "milestone": "",
      "title": "[my-co][APPROVAL:enable-stripe] Enable Stripe Payments?",
      "body": "{\n  \"slug\": \"enable-stripe\",\n  \"title\": \"Enable Stripe Payments?\",\n  \"reason\": \"The agent needs to know whether to scaffold the payments module.\"\n}",
      "labels": ["pending"],
      "status": "OPEN"
    }
  ]
}
```

**Fields**

| Field | Values | Notes |
|-------|--------|-------|
| `type` | `ENV`, `APPROVAL` | Determines what input to render |
| `key` | e.g. `OPENAI_API_KEY`, `enable-stripe` | Machine identifier for the item |
| `milestone` | e.g. `m8-ai-integration` or `""` | Which build phase needs this |
| `body` | JSON string | Parse it — contains `description` and optionally `setup_steps` |
| `status` | `OPEN`, `COMPLETED` | `COMPLETED` = the build agent has picked it up |
| `labels` | array of strings | Workflow state; use `status` instead for display |

---

### Submit a response

```
POST /companies/:slug/build/issues/:id/respond
```

**For ENV tickets** — provide the value(s). The key is the `key` field from the ticket.

```json
{
  "envs": [{ "OPENAI_API_KEY": "sk-..." }]
}
```

**For APPROVAL tickets** — provide the decision.

```json
{
  "decision": "approved"
}
```

or

```json
{
  "decision": "rejected"
}
```

**Response** — `200 OK` on success. No data payload.

> Values are encrypted server-side before storage. Send plaintext — the API handles it.

---

## Interaction model

- Poll `GET .../build/issues` on an interval while the build is active (every 10–15 seconds is fine).
- Show `OPEN` tickets as actionable items. Show `COMPLETED` tickets as done/greyed out.
- The `body` field is a JSON string. Parse it to get `description` and `setup_steps` for display — don't show the raw JSON to the user.
- `ENV` tickets → render a text input (password input for anything that looks like a key/secret). The label is the `key` field, the description is `body.description`. If `body.setup_steps` exists, show it as a helper/guide below the input.
- `APPROVAL` tickets → render two buttons: Approve / Reject. The prompt is `body.reason` or `body.title`.
- A ticket becomes `COMPLETED` once the build agent picks up the value, not immediately after the user submits. There will be a delay (up to ~30 seconds). Show a "waiting for build to confirm" state between submission and `COMPLETED`.
- `COMPLETED` tickets don't need to be removed — they're useful context showing what was already resolved.

---

## Ticket lifecycle

```
[requested]  →  user submits value  →  [inputed]  →  agent picks up  →  COMPLETED (closed)
[pending]    →  user approves/rejects  →  [approved] or [rejected]  →  agent picks up  →  COMPLETED (closed)
```

The `labels` array reflects internal workflow state. For display, just use `status: OPEN | COMPLETED`.
