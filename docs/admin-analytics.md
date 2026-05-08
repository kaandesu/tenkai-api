# Admin Analytics — New Endpoints

## GET /admin/analytics

Aggregated counts for the hear-about survey and next-features votes.

**Auth:** Bearer token, admin role required.

**Response**
```json
{
  "message": "Analytics fetched successfully",
  "data": {
    "hear_about": [
      { "hear_about": "X / Twitter", "count": 42 },
      { "hear_about": "Friend", "count": 18 }
    ],
    "next_features": [
      { "feature": "agent-integrations", "count": 34 },
      { "feature": "onboard-existing", "count": 21 },
      { "feature": "mobile-app", "count": 15 },
      { "feature": "social-connections", "count": 9 }
    ]
  }
}
```

- `hear_about` — sorted by count DESC, only users who provided a value
- `next_features` — sorted by count DESC, each selected option counted separately

---

## GET /admin/next-features

Paginated raw list of all next-features submissions.

**Auth:** Bearer token, admin role required.

**Query params**
| Param | Default | Max |
|-------|---------|-----|
| `page` | 1 | — |
| `page_size` | 20 | 100 |

**Response**
```json
{
  "message": "Next features fetched successfully",
  "data": {
    "entries": [
      {
        "id": 1,
        "company_id": 7,
        "user_id": 3,
        "features": ["agent-integrations", "mobile-app"],
        "other": "Would love Slack integration",
        "created_at": "2026-05-08T12:00:00Z"
      }
    ],
    "total": 84,
    "page": 1,
    "page_size": 20
  }
}
```

- `features` — array of selected values from the fixed list below
- `other` — free text, max 200 chars, nullable

**Valid feature values**
| Value | Label |
|-------|-------|
| `onboard-existing` | Onboard existing projects |
| `agent-integrations` | Hire agents to integrate with your stack |
| `mobile-app` | Kampai mobile app |
| `social-connections` | Social connections & collaboration |
