# Pages Documentation

A comprehensive guide to all pages in the application with their routes and descriptions.

## Authentication Pages

### Sign In

- **Route:** `/auth/sign-in`
- **File:** `app/pages/auth/sign-in.vue`
- **Description:** Authentication page for existing users. Displays email/password login form with optional social provider authentication buttons. Users can sign in with email and password, with validation for email format and minimum password length.
- **Layout:** `auth`

### Sign Up

- **Route:** `/auth/sign-up`
- **File:** `app/pages/auth/sign-up.vue`
- **Description:** User registration page with onboarding integration. Displays form for email, password confirmation, and terms acceptance. Shows animated loading overlay with random messages during account creation. Accepts onboarding data passed from onboarding flow to pre-populate user preferences.
- **Layout:** `auth`

---

## Onboarding Pages

### Landing / Onboarding Stepper

- **Route:** `/`
- **File:** `app/pages/index.vue`
- **Description:** Main landing page with multi-step onboarding flow (7 steps total). Users provide personal information including name, background, company details, involvement level (Ghost Mode to Founder Mode), brand vibe preference, and brand colors. First shows landing choice component, then transitions to onboarding stepper. Encodes onboarding data and passes to sign-up page upon completion.
- **Layout:** `false` (custom layout)

---

## Workspace Pages

### Main Workspace / Dashboard

- **Route:** `/workspace`
- **File:** `app/pages/workspace.vue`
- **Description:** Primary workspace hub featuring AI agent management. Displays grid of company agents (CEO, Developer, Social Media) with status indicators (Active, Inactive, Demo, Sleeping). Selected agent opens detailed view showing agent-specific content: Developer agents show landing pages, Social agents show LinkedIn posts, CEO agents show 3D office scene. Includes agent scheduling, deactivation, and landing page/social post generation features.
- **Layout:** `workspace`
- **Features:** Agent selection, fullscreen mode, scheduling, publishing, iterations

### Dashboard / Analytics

- **Route:** `/dashboard`
- **File:** `app/pages/dashboard.vue`
- **Description:** Business analytics dashboard showing key performance indicators (KPI cards) for MRR, Active Users, Conversion Rate, Churn Rate, and ARPU. Includes placeholder charts for Revenue Over Time, User Growth, Conversion Funnel, and Recent Activity. All content marked as "Coming Soon" for Q3 2025.
- **Layout:** `workspace`

### Billing & Credits

- **Route:** `/billing`
- **File:** `app/pages/billing.vue`
- **Description:** Billing management interface with credit balance tracking. Displays remaining credits (max 5000) with progress bar. Shows calendar heatmap of historical actions/usage. Lists recent credit-consuming actions with timestamps. Features coming soon: hourly spend tracking and credit top-up packages (1000, 5000, 10000, 25000 credits).
- **Layout:** `workspace`

---

## Company Management Pages

### Companies List

- **Route:** `/companies`
- **File:** `app/pages/companies/index.vue`
- **Description:** Dashboard showing all user companies in a grid layout. Each company card displays company information with options to edit settings or delete. Includes loading skeletons while fetching. Empty state prompts user to create first company. "Create Company" button in header.
- **Layout:** `workspace`

### Create Company

- **Route:** `/companies/create`
- **File:** `app/pages/companies/create.vue`
- **Description:** Multi-step company creation form (3 steps) for company details including name, idea/description, brand vibe, and brand colors. Currently disabled - automatically redirects to `/workspace` on mount. Would allow users to set up new company profiles with branding preferences.
- **Layout:** `workspace`
- **Status:** Disabled (DISABLED flag set to true)

### Company Detail

- **Route:** `/companies/[id]`
- **File:** `app/pages/companies/[id].vue`
- **Description:** Detailed company profile page showing company information and statistics. Displays company name, type badge, settings and delete buttons. Shows placeholder sections for Revenue, Growth, Active Users stats and charts including Revenue Chart, Agent Activity, and Performance Analytics. All data sections marked as "Coming Soon".
- **Layout:** `workspace`

---

## Agent Pages

### Agents List

- **Route:** `/agents`
- **File:** `app/pages/agents/index.vue`
- **Description:** Redirects to `/workspace` on mount. This page is disabled and routes users to the main workspace where agents are managed.
- **Layout:** `workspace`

### Create Agent

- **Route:** `/agents/create`
- **File:** `app/pages/agents/create.vue`
- **Description:** Disabled agent creation page. Currently redirects to `/workspace`. Would allow users to create custom AI agents for their companies.
- **Layout:** `workspace`
- **Status:** Disabled

### Agent Detail

- **Route:** `/agents/[id]`
- **File:** `app/pages/agents/[id].vue`
- **Description:** Redirects to `/agents`. This page is disabled and routes users to the agents list page.
- **Layout:** `workspace`

---

## Content Management Pages

### Docs Index

- **Route:** `/docs`
- **File:** `app/pages/docs/index.vue`
- **Description:** Documentation hub displaying company documentation sections (Branding, Design, Preferences) as interactive cards. Shows "Coming Soon" reports section (Growth Report, Financial Summary, Agent Activity). Empty state when no company docs exist. Each doc type links to its detail page.
- **Layout:** `workspace`

### Doc Detail / Editor

- **Route:** `/docs/[type]`
- **File:** `app/pages/docs/[type].vue`
- **Description:** Markdown document editor and viewer for company documentation. Types include: branding, design, preference. Shows markdown preview in view mode with rendered HTML. Edit mode provides textarea for markdown editing with save/cancel buttons. Automatically strips markdown code block wrappers. Safe HTML rendering with `marked` library.
- **Layout:** `workspace`
- **Modes:** View (markdown preview), Edit (textarea editor)

---

## Landing Pages & Social Media

### Landing Pages Manager

- **Route:** `/landing-pages`
- **File:** `app/pages/landing-pages/index.vue`
- **Description:** Comprehensive landing page and social media content management interface. Features three sections: Generating (in-progress pages), Published (live pages), and Versions (all completed pages). Includes landing page browser previews with iframes. Shows social media LinkedIn posts in grid. Displays publish confirmation dialog with page preview. Polling system tracks generation progress with "Done ✓" and "Live" status badges. Supports iteration on designs and bulk view of all versions.
- **Layout:** `workspace`
- **Features:** Page generation, publishing, iteration, social post generation, preview, publish dialog

---

## User Engagement Pages

### Waiting List

- **Route:** `/waitinglist`
- **File:** `app/pages/waitinglist.vue`
- **Description:** Waiting list management interface displaying signups to the product. Shows table of entries with Name, Email, Joined date, and Source URL. Includes hover card with detailed information (join date, source, message). Features email contact link for reaching out. Loading skeletons while fetching. Empty state for products with no signups. Shows total signup count. "Coming Soon" badge when no data.
- **Layout:** `workspace`
- **Features:** Email integration, hover details, source tracking, bulk view

### Landing Page (Unknown)

- **Route:** `/landing-page`
- **File:** `app/pages/landing-page.vue`
- **Description:** Unknown purpose page. Likely placeholder or redirect page.
- **Layout:** `workspace`

---

## Layout Types

### `workspace` Layout

Primary layout for authenticated application pages. Includes sidebar navigation, main content area, and various workspace features.

### `auth` Layout

Authentication-focused layout for sign-in and sign-up pages with minimal UI.

### `false` (Custom)

Used for onboarding/landing page with full-screen custom layout.

---

## Summary Statistics

- **Total Pages:** 17
- **Authenticated Pages (Workspace):** 13
- **Auth Pages:** 2
- **Public Pages:** 2
- **Disabled Pages:** 2 (Company Create, Agent Create)
- **Redirect Pages:** 2 (Agents List, Agents Detail)
