# Landing Page Generation — Workflow & Brainstorm

> Personal notes. Current state + ideas for where this should go.

---

## Current Workflow (as of now)

Every time `POST /companies/:id/landing-pages` is called, this full pipeline runs:

```
Request
  → handler.go
    → DB: fetch company doc (branding_doc, design_doc)
    → CallOrchestrator(idea, brandingDoc)        ← A2A → port 9091
    → CallFrontendAgent(planID, plan, designDoc)  ← A2A → port 9092
      → promptAgent (gpt-4.1-mini): plan → HTML prompt
      → runOpenAI (gpt-4.1): HTML prompt → index.html
    → DB: save landing page HTML
  → Response: { id, html }
```

---

## Step-by-Step Breakdown

### 1. Handler (`internal/landing/handler.go`)

**Inputs:**
- `company_id` from URL
- `user_id` from JWT
- `idea` string from request body

**What it does:**
1. Verifies company belongs to user
2. Fetches `CompanyDoc` from DB → extracts `branding_doc` and `design_doc` (if they exist — silently skips if not)
3. Calls orchestrator with the idea + branding doc
4. Calls frontend agent with the plan + design doc
5. Sanitizes + minifies the returned HTML
6. Saves to `landing_pages` table
7. Returns `{ id, html }`

---

### 2. Orchestrator Agent (`internal/a2a/orchestrator.go`, port 9091)

**Model:** `gpt-4.1-mini`

**Inputs it receives (inside the A2A message):**
```
---BRANDING---
<branding_doc from company_docs table>
---IDEA---
<idea from request body>
```
If no branding doc exists, just sends the raw idea string.

**What it creates:**
A structured markdown landing page plan containing:
- Product name & tagline
- Target audience
- 3-5 key features + what makes it unique
- Color palette & design identity (exact hex codes, fonts, mood) — pulled from branding doc if present, invented if not
- Page sections: hero, features, social proof, CTA/waitlist
- Copy for each section
- Technical notes (pure HTML/CSS/JS, single file)

**Output:** Markdown string (~3-5k chars), sent back to the handler.

---

### 3. Frontend Agent (`internal/a2a/frontend.go`, port 9092)

This agent has two sub-steps inside it.

**Inputs it receives (inside the A2A message):**
```
PLAN_ID:<uuid>
---DESIGN_DOC---
<design_doc from company_docs table>
---PLAN---
<plan from orchestrator>
```
If no design doc exists, sends just `PLAN_ID:<uuid>\n<plan>`.

#### Sub-step A: Prompt Agent (`gpt-4.1-mini`)

Takes the plan (+ design doc if present) and produces a detailed, self-contained prompt for the HTML generation model. This prompt includes exact hex colors, font stacks, spacing, animations, and instructs the model to build a pure HTML/CSS/JS single file with a waiting list modal.

**Why two steps?** The orchestrator plan is strategic (sections, copy, identity). The prompt agent translates that into precise technical instructions for the HTML model.

#### Sub-step B: `runOpenAI` (`gpt-4.1`)

Takes the derived HTML prompt and generates the raw `index.html`.

System message: output only raw HTML, no markdown, no explanation.

**Output:** Raw HTML string → sanitized (strips markdown fences, unescapes `\n`) → returned to handler.

---

### 4. Database

`landing_pages` table stores:
- `user_id`, `company_id`
- `html` — the full minified HTML
- `created_at`

Currently the **plan is not saved anywhere**. It's generated, used once, and thrown away.

---

## Where Branding and Design Docs Live

`company_docs` table, one row per company/user pair:

| field | content |
|---|---|
| `branding_doc` | Brand identity guide — colors, fonts, tone, logo usage |
| `design_doc` | UI/UX system — component styles, spacing, visual rules |
| `preference_doc` | Founder personalization — not currently used in landing page flow |

Generated once via `POST /companies/:id/docs` during onboarding. Can be updated via PATCH endpoints.

---

## Cost Per Landing Page (current)

| Step | Model | ~Tokens | ~Cost |
|---|---|---|---|
| Orchestrator | gpt-4.1-mini | 2k in / 4k out | ~$0.008 |
| Prompt agent | gpt-4.1-mini | 5k in / 2k out | ~$0.005 |
| HTML generation | gpt-4.1 | 3k in / 12k out | ~$0.10 |
| **Total** | | | **~$0.11** |

Most of the cost is the gpt-4.1 HTML generation step. The orchestrator and prompt agent are cheap.

---

## Brainstorm / Ideas for Where This Should Go

### Idea 1: Cache the Plan, Don't Re-Run Orchestrator Every Time

**The problem:** The orchestrator is called on every single landing page generation. But the product plan (name, audience, features, identity) barely changes between generations. You're paying for it every time and it's also slow.

**The proposal:**
- Save the generated plan to the DB (new column on `landing_pages`, or a separate `landing_page_plans` table with one row per company)
- On `POST /companies/:id/landing-pages`:
  1. Check if a plan already exists for this company
  2. If yes → skip the orchestrator, use the cached plan
  3. If no → call the orchestrator, save the plan, then continue

This means the orchestrator only runs once per company (unless the user explicitly regenerates the plan). The ~$0.008 orchestrator cost and ~10s latency disappear on all subsequent generations.

**Implementation sketch:**
- Add `plan` text column to `landing_pages` table, or a `landing_page_plans` table with `company_id`, `user_id`, `plan` text, `created_at`
- `GetLatestPlanByCompany(companyID, userID)` → returns plan string or `gorm.ErrRecordNotFound`
- Handler: try to fetch plan → if not found, call orchestrator and save it

---

### Idea 2: Update Mode — Frontend Agent Reads the Last HTML

**The problem:** Right now every generation starts from scratch. If the user already has a decent landing page and just wants a small tweak or a refresh, you're burning $0.10 to regenerate the whole thing.

**The proposal:**
- In the frontend agent flow, before calling `runOpenAI`:
  1. Fetch the last saved `index.html` for this company from the DB
  2. If it exists, pass it to the HTML generation model as context with a different instruction: "Here is the existing page. Review it against the design doc and plan. If it looks good, return it unchanged. If there are improvements to make, apply them."
  3. If it doesn't exist, run the normal creation flow

**The tricky part:** The model needs to know whether it's in "create" or "update" mode. Two different system prompts, roughly:
- Create: "Generate a complete index.html from scratch based on this spec."
- Update: "Here is an existing index.html and the current design spec. Improve it if needed. If it already matches the spec well, return it as-is."

This makes re-generation cheap — the model mostly returns the existing HTML with minor tweaks, using far fewer output tokens.

**When to force a fresh creation:** If the plan changed significantly, or if the user explicitly passes `"force": true` in the request body.

---

### Idea 3: Should Branding/Design Docs Stay in `company_docs`?

**Current situation:** `branding_doc` and `design_doc` are columns on `company_docs` alongside onboarding metadata like `brand_vibe`, `selected_colors`, `involvement`. The landing page flow reaches into `company_docs` just to pull two text fields.

**The argument for keeping them there:** It's simple. One table, one fetch. During onboarding you generate all three docs at once, they're co-located with the company info that produced them.

**The argument for moving them:** `company_docs` mixes two concerns — raw onboarding input (brand vibe, involvement, selected colors) and derived AI output (the three doc strings). If you ever want to show users their design system separately, or allow editing it via a design-focused UI, it gets messy pulling it out of a general onboarding table.

**Possible middle ground:** Keep `company_docs` as-is for now since it works. When you build a "design settings" screen, introduce a `company_brand` table at that point with just `branding_doc`, `design_doc`, and maybe a `color_palette` JSON column. Migrate the data then. Don't over-engineer it now.

---

### Idea 4: The Two-Step Prompt Architecture (Is It Necessary?)

Right now the pipeline is:
```
plan → prompt agent (gpt-4.1-mini) → derived HTML prompt → gpt-4.1 → HTML
```

The prompt agent's job is to translate a strategic plan into a precise technical spec. This costs ~$0.005 and adds latency.

**Could you skip it?** Possibly — you could send the plan directly to gpt-4.1 with a well-crafted system message. But the intermediate step has value: the plan from the orchestrator is prose-heavy and strategic, while the HTML model responds better to explicit technical instructions ("use hex #1a1a2e for background", "hero section: 100vh, centered flex", etc.). The prompt agent handles that translation.

**Keep it for now.** If quality ever feels inconsistent, that's the layer to tune first.

---

## Recommended Next Steps (Priority Order)

1. **Save the plan to DB** (Idea 1) — easiest win, cuts orchestrator calls to one-per-company
2. **Update mode for frontend agent** (Idea 2) — cuts HTML generation cost significantly for repeat users
3. **Keep branding/design in `company_docs` for now** — revisit when a design settings UI is needed
4. **Leave the two-step prompt architecture alone** — it's doing its job
