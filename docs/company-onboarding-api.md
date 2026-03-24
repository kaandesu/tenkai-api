# Company Onboarding & Docs API

All routes require:

```
Authorization: Bearer <access_token>
```

All responses follow:

```json
{ "message": "...", "data": {} }
```

---

## Onboarding at Sign-Up

You can optionally pass an `onboard` block in the sign-up payload. If provided, the API will automatically:

1. Create a company
2. Seed its agents
3. Generate 3 AI markdown docs (branding, design, preferences)

### POST /auth/signup

**Body**

```json
{
  "email": "kaan@example.com",
  "password": "supersecret",
  "onboard": {
    "name": "Mr Boss Guy",
    "about": "I am an incredible designer",
    "companyName": "ArcHub",
    "companyIdea": "A platform that puts mustaches on cats",
    "involvement": 5,
    "brandVibe": "raw",
    "selectedColors": ["cream", "teal", "yellow"]
  }
}
```

`onboard` is fully optional. If omitted, normal sign-up with just tokens.

**Response 201**

```json
{
  "message": "User created successfully",
  "data": {
    "access_token": "eyJ...",
    "refresh_token": "eyJ...",
    "expires_in": 900,
    "company": {
      "id": 1,
      "user_id": 1,
      "name": "ArcHub",
      "created_at": "...",
      "updated_at": "..."
    },
    "company_doc": {
      "id": 1,
      "user_id": 1,
      "company_id": 1,
      "user_name": "Mr Boss Guy",
      "about": "I am an incredible designer",
      "company_name": "ArcHub",
      "company_idea": "A platform that puts mustaches on cats",
      "involvement": 5,
      "brand_vibe": "raw",
      "selected_colors": ["cream", "teal", "yellow"],
      "branding_doc": "# ArcHub Branding Guide\n...",
      "design_doc": "# ArcHub Design System\n...",
      "preference_doc": "# Founder Preferences\n...",
      "created_at": "...",
      "updated_at": "..."
    }
  }
}
```

`company` and `company_doc` are only present when `onboard` was provided and succeeded.

---

## Company Docs

### POST /companies/:id/docs

Generate docs for an existing company. One-time only — returns `409` if docs already exist for this company.

**Body**

```json
{
  "user_name": "Mr Boss Guy",
  "company_name": "ArcHub",
  "about": "I am an incredible designer",
  "company_idea": "A platform that puts mustaches on cats",
  "involvement": 5,
  "brand_vibe": "raw",
  "selected_colors": ["cream", "teal", "yellow"]
}
```

| Field             | Type        | Required |
| ----------------- | ----------- | -------- |
| `user_name`       | string      | yes      |
| `company_name`    | string      | yes      |
| `about`           | string      | no       |
| `company_idea`    | string      | no       |
| `involvement`     | integer 1–5 | no       |
| `brand_vibe`      | string      | no       |
| `selected_colors` | string[]    | no       |

**Response 201** — full company doc object (see shape above)

**Response 404** — company not found or doesn't belong to you

**Response 409**

```json
{ "message": "Company docs already exist", "data": null }
```

---

### GET /companies/:id/docs

Retrieve the docs for a company.

**Response 200** — full company doc object

**Response 404**

```json
{ "message": "Company docs not found", "data": null }
```

---

### PATCH /companies/:id/docs/branding

Replace the branding doc content.

**Body**

```json
{ "content": "# New Branding Guide\n..." }
```

**Response 200**

```json
{ "message": "Branding doc updated successfully", "data": null }
```

**Response 404** — docs not found for this company

---

### PATCH /companies/:id/docs/design

Replace the design doc content.

**Body**

```json
{ "content": "# New Design System\n..." }
```

**Response 200**

```json
{ "message": "Design doc updated successfully", "data": null }
```

---

### PATCH /companies/:id/docs/preference

Replace the preference doc content.

**Body**

```json
{ "content": "# Updated Preferences\n..." }
```

**Response 200**

```json
{ "message": "Preference doc updated successfully", "data": null }
```

---

## Notes

- Doc generation calls GPT and can take up to a minute — handle accordingly on the frontend (loading state).
- The `involvement` field is an integer from 1 (low) to 5 (high).
- All three PATCH endpoints only update their respective field — the other two docs are untouched.
