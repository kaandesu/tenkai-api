# Company API — Single Company

Each user has exactly one company. Use `GET /companies/mine` to fetch it on login or app refresh instead of `GET /companies`.

## GET /companies/mine

Returns the authenticated user's company.

**Auth:** Bearer token required

**Response 200**
```json
{
  "message": "Company fetched successfully",
  "data": {
    "id": 1,
    "user_id": 42,
    "name": "Acme Inc",
    "description": "...",
    "landing_page_url": "https://...",
    "type": "saas",
    "logo_url": "https://..."
  }
}
```

**Response 404** — user has no company yet
```json
{ "message": "No company found", "data": null }
```

## Frontend usage

On login and token refresh, call `GET /companies/mine` to load the company into state. No need to handle an array — the response `data` is a single company object.

```ts
const { data } = await api.get('/companies/mine')
const company = data.data // single Company object
```

The existing `GET /companies` endpoint still works but returns an array — prefer `/mine` for the initial load.
