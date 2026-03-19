# API Documentation

Base URL: `http://localhost:8080`

All protected routes require:
```
Authorization: Bearer <access_token>
```

---

## Auth

### POST /auth/signup
Create a new account.

**Body**
```json
{ "email": "user@example.com", "password": "secret123" }
```

**Response 201**
```json
{ "access_token": "...", "refresh_token": "...", "expires_in": 900 }
```

---

### POST /auth/login
Log in and get tokens.

**Body**
```json
{ "email": "user@example.com", "password": "secret123" }
```

**Response 200**
```json
{ "access_token": "...", "refresh_token": "...", "expires_in": 900 }
```

---

### POST /auth/refresh
Get a new access token using a refresh token.

**Body**
```json
{ "refresh_token": "..." }
```

**Response 200**
```json
{ "access_token": "...", "expires_in": 900 }
```

---

### POST /auth/logout
Clear auth cookie.

**Response 200**

---

### POST /auth/change-password
🔒 Protected

**Body**
```json
{ "current_password": "old", "new_password": "new" }
```

**Response 200**

---

## Agents

All agent routes are 🔒 Protected.

### POST /agents
Create a new agent.

**Body**
```json
{
  "name": "My Agent",          // required
  "description": "...",
  "role": "...",
  "settings": {},
  "configuration": {}
}
```

**Response 201**
```json
{
  "id": 1,
  "user_id": 1,
  "name": "My Agent",
  "description": "...",
  "role": "...",
  "settings": {},
  "configuration": {},
  "created_at": "...",
  "updated_at": "..."
}
```

---

### GET /agents
List all agents for the authenticated user.

**Response 200** — array of agent objects

---

### GET /agents/:id
Get a single agent by ID (must belong to the authenticated user).

**Response 200** — agent object
**Response 404** — agent not found or belongs to another user

---

### DELETE /agents/:id
Delete an agent by ID (must belong to the authenticated user).

**Response 200**
**Response 404** — agent not found

---

### PATCH /agents/:id
Partially update an agent. Only include fields you want to change.

**Body** (all fields optional)
```json
{
  "name": "New Name",
  "description": "New description",
  "role": "New role",
  "settings": {},
  "configuration": {}
}
```

**Response 200** — updated agent object
**Response 404** — agent not found

---

## Response format

All responses follow this shape:

```json
{
  "message": "...",
  "data": { }
}
```
