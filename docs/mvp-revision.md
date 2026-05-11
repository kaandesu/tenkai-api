# MVP Revision & Re-run — Frontend Reference

After a build completes (or stalls), the user can submit a revision request before re-running, or re-run the build as-is. This doc covers the API and the UX.

---

## Endpoints

### Save a revision

```
PUT /companies/:slug/build/revision
```

Writes a `REVISION.md` to the project repo. The agent reads it on the next run and treats it as priority instructions. Idempotent — calling it again overwrites the previous revision.

**Request**
```json
{
  "revision": "Feature Request: Add a dashboard export button that downloads data as CSV.\nError Fix: The login page crashes on mobile Safari.\nChange: Replace the current blue color scheme with a dark theme."
}
```

**Response** — `200 OK` on success. No data payload.

> The `revision` field is plain text. No schema required — the agent reads it as freeform instructions. Structure it however is useful.

---

### Trigger a build

```
POST /companies/:slug/build
```

Same endpoint as the initial build. Works for re-runs too — as long as no build is currently active (`status: queued | running`), you can call this again. The agent will pull the latest repo state (including any saved revision) and continue from where progress left off.

Returns `409 Conflict` if a build is already running.

---

### Check build status

```
GET /companies/:slug/build/status
```

Use this to determine whether a re-run button should be enabled. A re-run is only possible when the build is not active.

**Status values:** `queued`, `running`, `completed`, `failed`

---

## UX — Revision Tab

The build section should have two tabs: **Tickets** (the existing issues list) and **Revision**.

### Revision tab layout

Don't show a single generic text area. Instead, show a structured feedback form with three named sections — the user fills in whichever apply:

| Section | Label | Placeholder hint |
|---|---|---|
| Feature Request | "Feature Request" | What should be added? |
| Error Fix | "Error Fix" | What's broken or wrong? |
| Change | "Change" | What should be different? |

Each section is an independent textarea or input. All three are optional. On submit, assemble them into a single string:

```
Feature Request: <value>
Error Fix: <value>
Change: <value>
```

Skip any section the user left empty. Send the assembled string as `revision` to `PUT .../build/revision`.

After saving, show a confirmation ("Revision saved") and enable the **Run** button so the user can trigger the build immediately or later.

---

### Re-run without revision

If the build status is `completed` or `failed` (not `queued` or `running`), show a **Run** button at the bottom of both tabs (Tickets and Revision). This calls `POST .../build` directly with no preceding revision save.

---

### States

| Build status | Revision form | Run button |
|---|---|---|
| `queued` or `running` | Disabled / read-only | Hidden |
| `completed` or `failed` | Editable | Visible |
| No build yet | Editable | Visible (first run) |

The Run button label can be "Run Again" after a completed build and "Run" for the first time.

---

## Flow

```
User fills in revision sections (any or none)
  ↓
Submit → PUT /build/revision (assembled string)
  ↓
Confirmation shown → Run button enabled
  ↓
User clicks Run → POST /build
  ↓
Build starts → switch to Tickets tab, begin polling
```

Or, if no revision needed:

```
All tickets completed, build done
  ↓
User clicks Run → POST /build directly
  ↓
Build starts
```
