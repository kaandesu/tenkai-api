# Future Architecture: Async Landing Page Generation with Polling

## Problem

`POST /companies/:id/generate` currently blocks the HTTP connection for the entire duration of the generation pipeline (orchestrator + Claude Code), which can take several minutes. This causes timeout issues for clients and holds a server connection.

## Proposed Architecture

### Phase 1 — Job submission

`POST /companies/:id/generate` returns immediately with a job ID:

```json
{"job_id": "550e8400-e29b-41d4-a716-446655440000"}
```

A background goroutine runs the full pipeline and writes the result to the DB on completion.

### Phase 2 — Polling

`GET /companies/:id/landing-page/jobs/:jobId` returns the job status:

```json
{"status": "pending"}
```

```json
{"status": "done", "html": "<!DOCTYPE html>..."}
```

```json
{"status": "error", "error": "orchestrator failed: ..."}
```

## DB Schema Addition

```sql
CREATE TABLE landing_page_jobs (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    company_id BIGINT NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    status     TEXT NOT NULL DEFAULT 'pending', -- pending | done | error
    error      TEXT,
    html       TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_landing_page_jobs_company ON landing_page_jobs (company_id, created_at DESC);
```

## Implementation Notes

- Use a Go channel or a DB-backed queue to decouple submission from execution
- Background goroutine: `go func() { plan, _ := a2a.CallOrchestrator(idea); html, _ := a2a.CallFrontendAgent(planID, plan); db.UpdateJobDone(jobID, html) }()`
- Update `updated_at` on every status transition
- Consider a worker pool to limit concurrent Claude Code invocations
- Polling interval recommendation: 5–10 seconds from the client
