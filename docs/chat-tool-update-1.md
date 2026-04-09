# Chat Tool Update 1 — Frontend Implementation Guide

## Overview

The chat WebSocket now supports a new server-sent message type (`navigate`) and the AI assistant has new action tools. This document describes all frontend changes required.

---

## 1. Navigation via `<cmd>` Tags in the Stream

Navigation commands are embedded directly in the `stream_delta` content as `<cmd>` tags. No new WebSocket message type is needed.

### What it looks like

When the AI navigates, one of the `stream_delta` messages will contain:

```
<cmd>{"action":"navigate","route":"/billing"}</cmd>
```

This arrives as a normal `stream_delta` message:

```json
{ "type": "stream_delta", "content": "<cmd>{\"action\":\"navigate\",\"route\":\"/billing\"}</cmd>" }
```

### Frontend implementation

When processing `stream_delta` content, check if a chunk contains `<cmd>...</cmd>`. If it does:
1. **Do not render it** — strip it from the displayed text
2. Parse the JSON inside and execute the action

```typescript
function processStreamDelta(content: string): string {
  // Match <cmd>...</cmd> anywhere in the content
  const cmdRegex = /<cmd>([\s\S]*?)<\/cmd>/g
  let match
  while ((match = cmdRegex.exec(content)) !== null) {
    try {
      const cmd = JSON.parse(match[1])
      if (cmd.action === 'navigate' && cmd.route) {
        router.push(cmd.route)
      }
    } catch (e) {
      console.warn('Failed to parse cmd:', match[1])
    }
  }
  // Return content with all <cmd> blocks stripped
  return content.replace(cmdRegex, '')
}

ws.onmessage = (event) => {
  const msg = JSON.parse(event.data)

  if (msg.type === 'stream_delta') {
    const clean = processStreamDelta(msg.content ?? '')
    if (clean) {
      // append clean to message display
    }
  }
  // ... other message types unchanged
}
```

**Important:** The `<cmd>` block is injected at the moment the tool is called, so it may appear mid-stream before the agent's text response. Always strip it before rendering.

---

## 2. New AI Tools (No Frontend Changes Required)

These tools run server-side and trigger background jobs. The AI will describe what happened in its text response. No special frontend handling is needed — they are documented here for awareness.

### `generate_landing_page`
Starts a new landing page generation in the background. The AI will mention it has started and typically navigates to `/landing-pages` afterwards so the user can track progress.

### `generate_social_post`
Starts a new social media post generation in the background. The AI will confirm it has started.

### `update_agent_schedule`
Pauses, resumes, or changes the frequency (runs per day) of an agent schedule. The AI handles all validation and responds with the result.

---

## 3. ServerMessage Type (Unchanged)

No changes to the WebSocket message type union. Navigation is handled within `stream_delta` content.

```typescript
interface ServerMessage {
  type: 'history' | 'stream_start' | 'stream_delta' | 'stream_end' | 'error'
  content?: string
  messages?: HistoryMessage[]
}
```

---

## 4. Available Navigation Targets

These are the page IDs the AI can navigate to, mapped to their routes:

| Page ID           | Route              | Description                            |
|-------------------|--------------------|----------------------------------------|
| `workspace`       | `/workspace`       | Main agent management hub              |
| `dashboard`       | `/dashboard`       | Analytics dashboard (Coming Soon)      |
| `billing`         | `/billing`         | Credit balance and usage history       |
| `landing_pages`   | `/landing-pages`   | Landing page and social content manager|
| `waiting_list`    | `/waitinglist`     | Waiting list signups                   |
| `docs`            | `/docs`            | Documentation hub                      |
| `docs_branding`   | `/docs/branding`   | Branding document editor               |
| `docs_design`     | `/docs/design`     | Design document editor                 |
| `docs_preferences`| `/docs/preference` | Preferences document editor            |
| `companies`       | `/companies`       | Companies list                         |

---

## 5. Summary of Changes

| Area          | Change                                                                 |
|---------------|------------------------------------------------------------------------|
| WebSocket     | New message type `navigate` with `route` field                         |
| Chat handler  | Emits `navigate` message when AI calls `navigate_to_page` tool         |
| AI tools      | 4 new tools: generate_landing_page, generate_social_post, update_agent_schedule, navigate_to_page |
| TypeScript    | Add `navigate` to message type union, add optional `route` field       |
