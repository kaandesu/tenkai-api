# Companies API

Base URL: `http://localhost:8080`

All routes are protected — require:
```
Authorization: Bearer <access_token>
```

---

## Companies

### POST /companies
Create a new company.

**Body**
```json
{
  "name": "Acme Inc",           // required
  "description": "...",
  "landing_page_url": "https://acme.com",
  "type": "startup",
  "logo_url": "https://acme.com/logo.png"
}
```

**Response 201**
```json
{
  "id": 1,
  "user_id": 1,
  "name": "Acme Inc",
  "description": "...",
  "landing_page_url": "https://acme.com",
  "type": "startup",
  "logo_url": "https://acme.com/logo.png",
  "created_at": "...",
  "updated_at": "..."
}
```

---

### GET /companies
List all companies for the authenticated user.

**Response 200** — array of company objects

---

### GET /companies/:id
Get a single company (must belong to the authenticated user).

**Response 200** — company object
**Response 404** — not found

---

### PATCH /companies/:id
Partially update a company. Only include fields to change.

**Body** (all optional)
```json
{
  "name": "New Name",
  "description": "New description",
  "landing_page_url": "https://new.com",
  "type": "enterprise",
  "logo_url": "https://new.com/logo.png"
}
```

**Response 200** — updated company object
**Response 404** — not found

---

### DELETE /companies/:id
Delete a company.

**Response 200**
**Response 404** — not found

---

## Company Agents

### POST /companies/:id/agents
Assign an agent to a company.

**Body**
```json
{ "agent_id": 2 }
```

**Response 201**
```json
{
  "id": 1,
  "user_id": 1,
  "company_id": 1,
  "agent_id": 2,
  "created_at": "..."
}
```

**Response 404** — company not found
**Response 409** — agent already assigned to this company

---

### GET /companies/:id/agents
List all agents assigned to a company.

**Response 200** — array of company_agent objects

---

### DELETE /companies/:id/agents/:agentId
Remove an agent from a company.

**Response 200**
**Response 404** — assignment not found

---

## Response format

All responses follow this shape:

```json
{
  "message": "...",
  "data": {}
}
```
