# Phase 3 plan: unified inbox

Exit condition (SPEC §15): a team handles WhatsApp entirely in SalesFlow. Decisions are in ADR 0008.

## E15 Conversations and messages (T012)
- Tables: `whatsapp_numbers`, `conversations`, `messages`, `message_templates`, `stream_events`. Forced RLS, composite keys, two-tenant test.
- API:
  - List conversations, filtered by status, assignee (`mine`, `unassigned`) and search.
  - Get a conversation.
  - List messages with a keyset cursor.
  - Send text, a template, or an image or document attachment.
  - Assign, change status, snooze, mark read.
  - Start a conversation with a contact (template).
  - Stream media.
- Inbound: an unknown number creates a contact and a lead with auto-assignment. The first reply sets the lead's first response.
- Status updates only move forward, even out of order (T012).
- Tests:
  - Inbound to lead and conversation.
  - Duplicate inbound message.
  - Out-of-order statuses.
  - 24-hour window enforced.
  - Outcome classes for sends.
  - Scope visibility.
  - Two-tenant isolation.

## E16 Real time
- `GET /v1/organizations/{id}/events` (SSE) with a `LISTEN/NOTIFY` hub, replay through `Last-Event-ID`, heartbeat and a membership re-check.
- The web proxy streams it. The client invalidates TanStack Query caches.
- Tests: an event reaches a subscribed member, a member without access doesn't get it, and replay works.

## E17 WhatsApp Cloud API (T009, T010)
- Connect: manual (token, WABA, number) and Embedded Signup (needs F-WA). Subscribe the app to the WABA.
- Webhook provider `whatsapp`: `messages` and `statuses`, routed by `phone_number_id`.
- Template sync. Send text, template and media through Graph. Inbound media goes to storage.
- Tests run against a fake Graph server.

## E18 Inbox frontend
- `/inbox` is a three-pane layout: a conversation list, the thread with its composer, and a contact and lead panel.
- On mobile it is a list, then the thread, usable one-handed at 360px.
- The composer shows window state, a template picker, attachments, and a "Send again" action on `unknown` sends.
- Assign, resolve, snooze, and unread badges in the sidebar.
- Settings → WhatsApp: connect, numbers and templates.
- Dashboard: an "Unread conversations" tile.
