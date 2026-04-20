# Referral API

## Overview

Each authenticated user has a single permanent referral link. When a new user signs up using that link, both the referrer and the new user receive credits (configurable by admin). The credit amounts are stored in `admin_configuration` and can be updated at any time.

---

## Endpoints

### Get or Create Referral Link

`POST /referral`

Returns the user's referral ID (creates one if it doesn't exist yet). Idempotent — calling it multiple times always returns the same ID.

**Headers:** `Authorization: Bearer <access_token>`

**Response `200 OK`:**
```json
{
  "message": "Referral link ready",
  "data": {
    "id": "a1b2c3d4e5f67890"
  }
}
```

---

### Get Referral Stats

`GET /referral/me`

Returns the user's referral ID and how many people have signed up via their link.

**Headers:** `Authorization: Bearer <access_token>`

**Response `200 OK`:**
```json
{
  "message": "Referral info fetched",
  "data": {
    "id": "a1b2c3d4e5f67890",
    "uses_count": 3
  }
}
```

---

### Sign Up with Referral

`POST /auth/signup`

The existing sign-up endpoint accepts an optional `invite_id` field. If provided and valid, credits are awarded to both the referrer and the new user.

**Body:**
```json
{
  "email": "newuser@example.com",
  "password": "secret123",
  "invite_id": "a1b2c3d4e5f67890",
  "onboard": { ... }
}
```

`invite_id` is optional. If omitted or invalid, sign-up proceeds normally with no referral applied.

---

## Frontend Integration Guide

### Step 1: Get the user's referral ID

After the user logs in, call `POST /referral` to get (or create) their ID.

Construct the shareable link as:
```
https://kampai.dev/invite/<id>
```

Display this link in the UI for the user to copy/share.

---

### Step 2: Handle `/invite/:id` on the frontend

When a visitor lands on `https://kampai.dev/invite/<id>`, the frontend should:

1. Read `:id` from the URL.
2. Redirect to: `https://kampai.dev/auth/sign-up?invite=<id>`
   - Alternatively, redirect directly to onboarding first (see step 3).

---

### Step 3: Onboarding flow with invite propagation

Route the visitor through onboarding while preserving the invite ID:

```
/invite/:id
  → /onboarding?invite=<id>
  → /auth/sign-up?invite=<id>&onboarding=<base64-encoded-answers>
```

The frontend should:
1. Read `invite` from the query string on `/onboarding`.
2. After onboarding completes, encode the answers as base64 and append both params to the sign-up URL.
3. On the sign-up page, pre-fill the onboarding data from the `onboarding` param and include `invite_id` in the sign-up POST body.

---

### Step 4: Include `invite_id` in the sign-up POST request

```ts
const payload = {
  email,
  password,
  invite_id: searchParams.get("invite") ?? undefined,
  onboard: decodeOnboarding(searchParams.get("onboarding")),
};

await fetch("/auth/signup", { method: "POST", body: JSON.stringify(payload) });
```

`invite_id` is optional — omit the field (or pass `undefined`) if no invite param is present.

---

## Edge Cases

| Scenario | Behaviour |
|---|---|
| `invite_id` is invalid or doesn't exist | Sign-up succeeds; referral silently ignored |
| Self-referral (user uses their own link) | Sign-up succeeds; no credits awarded |
| New user already has a referral applied | Idempotent — second claim is silently ignored |
| `invite_id` omitted entirely | Normal sign-up, no referral applied |

---

## Admin Configuration

Referral credit amounts are stored in `admin_configuration` and can be changed without a deploy.

| Key | Default | Description |
|-----|---------|-------------|
| `referral_referrer_credits` | `50` | Credits awarded to the user who shared the link |
| `referral_signup_credits` | `50` | Credits awarded to the new user who signed up |

### Update referral credit amounts

`PATCH /admin/configuration/referral`

**Headers:** `Authorization: Bearer <admin_access_token>`

**Body** (both fields optional, but at least one required):
```json
{
  "referrer_credits": 100,
  "signup_credits": 25
}
```

**Response `200 OK`:**
```json
{
  "message": "Referral configuration updated successfully",
  "data": {
    "referrer_credits": 100,
    "signup_credits": 25
  }
}
```

Changes take effect immediately for all subsequent sign-ups.

---

### View all config (includes referral keys)

`GET /admin/configuration`

Returns all `admin_configuration` rows including `referral_referrer_credits` and `referral_signup_credits`.
