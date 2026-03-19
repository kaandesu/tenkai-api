# Frontend Plan

All backend is complete and working. This document describes every page, flow, and API interaction the frontend needs to implement.

Base API URL: `http://localhost:8080`

---

## Auth

### Token storage
- Store `access_token` and `refresh_token` in memory or localStorage.
- Attach `Authorization: Bearer <access_token>` to every protected request.
- On any 401 response, call `POST /auth/refresh` with the `refresh_token` to get a new `access_token`. If refresh also fails, redirect to `/login`.

### Pages

**`/login`**
- Form: email, password
- On submit: `POST /auth/login`
- On success: store tokens, redirect to `/dashboard` (or `/companies`)

**`/signup`**
- Form: email, password
- On submit: `POST /auth/signup`
- On success: store tokens, redirect to app

**Logout**
- Call `POST /auth/logout`, clear stored tokens, redirect to `/login`

---

## Agents

**`/agents`** — Agent list page
- On load: `GET /agents` → render list of agent cards
- Each card shows: name, role, description
- "New Agent" button → opens create form/modal
- Each card has Edit and Delete actions

**Create agent (modal or inline form)**
- Fields: name (required), description, role, settings (JSON), configuration (JSON)
- On submit: `POST /agents`
- On success: add to list

**Edit agent (modal pre-filled)**
- Fields: same as create, all optional
- On submit: `PATCH /agents/:id` with only changed fields
- On success: update list item

**Delete agent**
- Confirm dialog → `DELETE /agents/:id`
- On success: remove from list

---

## Companies

**`/companies`** — Company list page
- On load: `GET /companies` → render list of company cards
- Each card shows: name, type, description, logo (if present)
- "New Company" button → opens create form/modal
- Each card has Edit, Delete, and "View" (→ detail page) actions

**Create company (modal or inline form)**
- Fields: name (required), description, landing_page_url, type, logo_url
- On submit: `POST /companies`
- On success: add to list

**Edit company (modal pre-filled)**
- Fields: same as create, all optional
- On submit: `PATCH /companies/:id` with only changed fields
- On success: update list item

**Delete company**
- Confirm dialog → `DELETE /companies/:id`
- On success: remove from list

---

## Company Detail

**`/companies/:id`** — Company detail page

**Company info section**
- On load: `GET /companies/:id`
- Show: name, type, description, landing_page_url (clickable), logo

**Assigned agents section**
- On load: `GET /companies/:id/agents` → list of agent assignments
- For each entry show: agent_id (ideally resolve name via the agents list)
- "Assign Agent" button → dropdown of user's agents (from `GET /agents`) → on select: `POST /companies/:id/agents` with `{ "agent_id": N }`
- Each assignment has a Remove button → `DELETE /companies/:id/agents/:agentId`
- Handle 409 conflict: show "Agent already assigned" message

---

## Shared requirements

- **Protected routes**: any route other than `/login` and `/signup` should redirect to `/login` if no token is stored
- **Global error handling**: show a toast or inline message for 4xx/5xx responses using the `message` field from the response body
- **Loading states**: show spinners/skeletons while fetching data
- **Empty states**: show a friendly message when lists are empty (e.g. "No agents yet — create your first one")

---

## API response shape (for reference)

All responses:
```json
{ "message": "...", "data": { } }
```
`data` is `null` on errors or actions with no return value (delete, logout).
