# Analytics & Survey — Backend Requirements

Two new survey endpoints needed to support the onboarding "hear about" step and the workspace "What's Next?" feature.

---

## 1. Where did you hear about Kampai?

### How it's captured

During onboarding, the user selects a source (e.g. "X / Twitter", "Friend", "Product Hunt"). The selection is serialised into the base64-encoded `onboarding` JSON payload sent to the sign-up endpoint as the `hearAbout` field.

The existing sign-up endpoint already receives this JSON blob. It just needs to persist the `hearAbout` field.

### DB migration

Add column to the `users` table (or `companies` table if preferred):

```sql
ALTER TABLE users ADD COLUMN hear_about VARCHAR(64) DEFAULT NULL;
```

### Endpoint change

**`POST /auth/sign-up`** (existing) — decode the `onboarding` JSON and store `hearAbout` → `hear_about`.

No new endpoint needed; just extend the sign-up handler to read and persist the field.

---

## 2. What's Next? — Feature Voting

### How it's captured

In the workspace roadmap the user opens the "What's Next?" dialog and selects one or more feature options plus an optional free-text "Other" field (max 200 chars). The selection is submitted via:

```
POST /companies/{companyId}/next-features
```

### Request body

```json
{
  "features": ["onboard-existing", "agent-integrations"],
  "other": "Optional free text, max 200 chars"
}
```

### Possible `features` values

| Value                | Label                                    |
| -------------------- | ---------------------------------------- |
| `onboard-existing`   | Onboard existing projects                |
| `agent-integrations` | Hire agents to integrate with your stack |
| `mobile-app`         | Kampai mobile app                        |
| `social-connections` | Social connections & collaboration       |

### DB migration

New table to store one row per submission:

```sql
CREATE TABLE company_next_features (
    id          BIGSERIAL PRIMARY KEY,
    company_id  BIGINT NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    user_id     BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    features    TEXT[] NOT NULL DEFAULT '{}',
    other       TEXT CHECK (char_length(other) <= 200),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_company_next_features_company_id ON company_next_features(company_id);
```

### Response

```json
{ "data": null, "message": "Feedback submitted" }
```

Return `200 OK`. Duplicate submissions (same `company_id` + `user_id`) can be upserted or rejected — either is fine; the UI only calls it once per session.

### Auth

Bearer token required. The `user_id` should be extracted from the token, not trusted from the request body.
