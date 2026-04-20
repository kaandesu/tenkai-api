# Waiting List API

Endpoints for collecting and retrieving waiting list sign-ups from generated landing pages.

---

## Base URL

| Environment | Base URL                  |
| ----------- | ------------------------- |
| Development | `http://localhost:8313`   |
| Production  | `https://page.kampai.dev` |

The server selects the correct base URL automatically based on the `APP_ENVIRONMENT` environment variable.

---

## Endpoints

### POST `/public/waiting-list`

Submit a new waiting list entry. **No authentication required.** This endpoint is called directly from generated landing pages.

**Request body** (`application/json`):

```json
{
  "company_id": 1,
  "landing_page_id": 42,
  "email": "user@example.com",
  "name": "Jane Doe",
  "message": "Can't wait to try this!",
  "source_url": "https://myproduct.com"
}
```

| Field             | Type    | Required | Description                                                           |
| ----------------- | ------- | -------- | --------------------------------------------------------------------- |
| `company_id`      | integer | Yes      | ID of the company whose landing page was viewed                       |
| `landing_page_id` | integer | No       | ID of the specific landing page (nullable)                            |
| `email`           | string  | Yes      | Visitor's email address                                               |
| `name`            | string  | No       | Visitor's name                                                        |
| `message`         | string  | No       | Optional message from the visitor                                     |
| `source_url`      | string  | No       | URL of the page where the form was submitted (`window.location.href`) |

**Responses:**

`201 Created`

```json
{ "id": 7 }
```

`400 Bad Request` — missing `company_id` or `email`

```json
{ "error": "fields 'company_id' and 'email' are required" }
```

`404 Not Found` — company not found

```json
{ "error": "company not found" }
```

`500 Internal Server Error`

```json
{ "error": "failed to save entry" }
```

---

### GET `/companies/:id/waiting-list`

Retrieve all waiting list entries for a company. **Authentication required** (`Authorization: Bearer <token>`).

**Path parameter:** `:id` — company ID

**Responses:**

`200 OK`

```json
{
  "count": 2,
  "entries": [
    {
      "id": 7,
      "company_id": 1,
      "landing_page_id": 42,
      "user_id": 3,
      "email": "user@example.com",
      "name": "Jane Doe",
      "message": "Can't wait!",
      "source_url": "https://myproduct.com",
      "created_at": "2026-03-25T12:00:00Z"
    }
  ]
}
```

`404 Not Found` — company not found or not owned by the authenticated user

`500 Internal Server Error`

---

## Example — fetch() call from a landing page

This is exactly what the generated landing pages use:

```javascript
async function submitWaitingList(email, name, message) {
  const response = await fetch("https://page.kampai.dev/public/waiting-list", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      company_id: 1, // hard-coded at page generation time
      email: email,
      name: name || undefined,
      message: message || undefined,
      source_url: window.location.href,
    }),
  });

  if (!response.ok) {
    throw new Error("Submission failed");
  }
  return response.json(); // { id: 7 }
}
```

---

## Notes

- `user_id` in stored entries is the **owner** of the company, not the visitor. It is resolved server-side from the `company_id` — visitors never need to supply it.
- `landing_page_id` is optional and nullable. Generated pages that don't know their own ID can omit it.
- The `source_url` is captured as `window.location.href` at submission time so you know which page each sign-up came from.
