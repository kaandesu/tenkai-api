# CEO Assistant Chatbot — Frontend Integration Guide

## Overview

The CEO Assistant is a real-time chatbot powered by GPT-4.1-mini. It has read-only access to all company data (landing pages, social posts, waiting list, branding, agents, schedules, credits) and can answer questions about the user's company.

Communication happens over WebSocket with token-based streaming.

---

## WebSocket Connection

### Endpoint

```
ws://<host>/ws/chat?token=<jwt_access_token>
```

The JWT access token is the same one used for REST API calls (from `/auth/login` or `/auth/refresh`).

### Connection Flow

```
Client                          Server
  |                               |
  |-- WS connect with ?token ---->|
  |                               |-- validate JWT
  |<-- connection established ----|
  |                               |
  |-- {"type":"init",            |
  |    "company_id": 123} ------>|
  |                               |-- validate company ownership
  |<-- {"type":"history",        |
  |     "messages": [...]} ------|
  |                               |
  |-- {"type":"message",         |
  |    "content":"..."} -------->|
  |                               |
  |<-- {"type":"stream_start"} --|
  |<-- {"type":"stream_delta",   |
  |     "content":"Hello"} ------|
  |<-- {"type":"stream_delta",   |
  |     "content":" there"} -----|
  |<-- {"type":"stream_end",     |
  |     "content":"Hello there"} |
  |                               |
```

---

## Message Types

### Client -> Server

| Type | Fields | Description |
|------|--------|-------------|
| `init` | `company_id` (number) | **Required first message.** Sets which company the chat is about. |
| `message` | `content` (string) | User chat message. |

### Server -> Client

| Type | Fields | Description |
|------|--------|-------------|
| `history` | `messages` (array of `{role, content, created_at}`) | Sent after `init`. Contains the last 50 messages. |
| `stream_start` | — | Agent started generating a response. |
| `stream_delta` | `content` (string) | A text token from the agent's response. Append to the current message. |
| `stream_end` | `content` (string) | Full assembled response text. |
| `error` | `content` (string) | Error message. |

---

## Frontend Implementation Guide

### 1. Connection Setup

```typescript
const token = getAccessToken(); // from your auth store
const ws = new WebSocket(`ws://${API_HOST}/ws/chat?token=${token}`);

ws.onopen = () => {
  ws.send(JSON.stringify({ type: "init", company_id: selectedCompanyId }));
};
```

### 2. Message Handling

```typescript
let currentAssistantMessage = "";
let isStreaming = false;

ws.onmessage = (event) => {
  const msg = JSON.parse(event.data);

  switch (msg.type) {
    case "history":
      // msg.messages is an array of {role, content, created_at}
      setChatMessages(msg.messages);
      break;

    case "stream_start":
      isStreaming = true;
      currentAssistantMessage = "";
      // Add an empty assistant message bubble to the UI
      addMessage({ role: "assistant", content: "" });
      break;

    case "stream_delta":
      currentAssistantMessage += msg.content;
      // Update the last assistant message bubble
      updateLastMessage(currentAssistantMessage);
      break;

    case "stream_end":
      isStreaming = false;
      // Finalize with the full content
      updateLastMessage(msg.content);
      break;

    case "error":
      showError(msg.content);
      break;
  }
};
```

### 3. Sending Messages

```typescript
function sendMessage(content: string) {
  if (!content.trim() || isStreaming) return;

  // Add user message to UI immediately
  addMessage({ role: "user", content });

  ws.send(JSON.stringify({ type: "message", content }));
}
```

### 4. Reconnection

Implement exponential backoff for reconnection:

```typescript
let reconnectAttempts = 0;
const MAX_RECONNECT_DELAY = 30000; // 30 seconds

ws.onclose = (event) => {
  if (event.code !== 1000) {
    const delay = Math.min(1000 * Math.pow(2, reconnectAttempts), MAX_RECONNECT_DELAY);
    setTimeout(() => {
      reconnectAttempts++;
      connect(); // re-run your connection setup
    }, delay);
  }
};

// Reset attempts on successful connection
ws.onopen = () => {
  reconnectAttempts = 0;
  // ... send init
};
```

### 5. Token Refresh

If the WebSocket closes due to token expiry, refresh the token before reconnecting:

```typescript
ws.onclose = async (event) => {
  if (event.code === 1008) { // Policy violation = auth failure
    await refreshToken();
  }
  reconnect();
};
```

---

## UI Suggestions

### Chat Panel
- **Slide-out panel** from the right side, or a dedicated `/chat` page
- Fixed input bar at the bottom with a send button
- Messages scroll area above

### Message Bubbles
- User messages: right-aligned, colored background
- Assistant messages: left-aligned, with markdown rendering
- Render markdown in assistant messages (headings, bold, lists, tables, code blocks)

### Streaming Indicator
- Show a typing indicator (animated dots) during `stream_start` -> `stream_end`
- Optionally show a blinking cursor at the end of the streaming text

### Empty State
- Show a welcome message: "Hi! I'm your CEO Assistant. Ask me anything about your company."
- Optionally show suggested questions:
  - "What's the status of my landing pages?"
  - "How many people are on my waiting list?"
  - "What actions have my agents taken recently?"
  - "How many credits do I have left?"

---

## Database Migration

Create the `chat_messages` table before using the chatbot:

```sql
CREATE TABLE chat_messages (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL,
    company_id BIGINT NOT NULL,
    role VARCHAR(16) NOT NULL,
    content TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_chat_messages_user_company ON chat_messages (user_id, company_id, created_at DESC);
```
