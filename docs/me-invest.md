# User Invest Endpoints

## GET /users/me

Returns basic profile info for the authenticated user.

**Auth:** Bearer token required

**Response 200:**
```json
{
  "user": {
    "id": 1,
    "email": "user@example.com",
    "invested": false
  }
}
```

---

## POST /users/me/invest

Claims the one-time investment bonus: sets `invested = true` and credits the account with **500 credits**.

**Auth:** Bearer token required

**Body:** empty (or `{}`)

**Response 200:**
```json
{ "message": "Investment claimed successfully" }
```

**Response 409** — already claimed:
```json
{ "message": "Investment already claimed" }
```

> On a 409, treat it as idempotent — set `invested = true` on the client and refresh credits as usual.
