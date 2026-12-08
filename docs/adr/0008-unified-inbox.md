# ADR 0008: Unified inbox and WhatsApp (Phase 3)

Status: accepted (2026-12-08). Implements SPEC §2 (M06, M07), §8, §9, §10 and §15 Phase 3 (E15–E18).

## Decisions

1. **WhatsApp is an integration like Meta Lead Ads.** A connected WhatsApp Business Account is an `integrations` row with provider `whatsapp`. Each phone number is a `whatsapp_numbers` row. Its `phone_number_id` is routed through `integration_routes`, so a number belongs to one workspace. The access token is an integration credential. There are two ways to connect:
   - **Embedded Signup.** This is the official multi-tenant flow. The browser runs Meta's popup and the server exchanges the code, subscribes our app to the WABA and stores the token. It needs `META_WHATSAPP_CONFIG_ID` and Meta tech-provider approval (F-WA).
   - **Manual connect.** An admin enters a system-user token, the WABA ID and the phone number ID. Businesses with their own Meta setup use it, and so does local testing.

   Webhooks arrive at `/v1/webhooks/whatsapp` signed with the platform app secret (`META_APP_SECRET`).

2. **One conversation per contact per number.** A conversation is keyed by (organization, WhatsApp number, customer `wa_id`). Resolving it doesn't close the thread: the next inbound message reopens the same row. Statuses are those of SPEC §11. Snoozed conversations reopen at `snoozed_until` or on the next inbound message.

3. **Who sees a conversation.** A conversation has an assignee (`assigned_membership_id`). The `conversation.read` scope works like leads:
   - `own` means the conversation is assigned to you.
   - `team` means it's assigned to someone in your teams.
   - `all` means every conversation.

   Holders of `conversation.assign` also see unassigned ones.

4. **Inbound messages tie into leads.**
   - **Unknown number:** creates a contact and a lead. The lead has source type `whatsapp` and runs the Phase 2 assignment rules and reply timer (ADR 0007 §2–3). The conversation goes to the lead's owner.
   - **Known contact:** the conversation goes to the owner of their open lead. If they have no open lead (a past customer writing again, or a lead that was closed), a new `whatsapp` lead is opened and auto-assigned like a new number, because a returning customer's message is a new sales opportunity that needs the same reply-time tracking. The contact's owner keeps the contact.
   - **A member's first reply** records `first_response_at` on the open lead and moves it to `contacted`. This stops the reply timer. It is recorded when the reply is queued, not when WhatsApp accepts it: the rep has responded, and a later delivery failure is shown on the message, not by restarting the timer.

5. **Message status only moves forward (T012).** The ranks are `queued < sending < accepted < sent < delivered < read`. A status update applies only if it ranks higher than the current one, so late or out-of-order webhooks can't move a message back. `failed` applies unless the message was already `delivered` or `read`.

6. **Sending.** Sends are `messages_outbound` jobs.
   - The message row is created `queued` in the request transaction, together with its outbox event and job.
   - A connection error before the request is written is retried: nothing reached Meta.
   - A 4xx response sets `failed` with Meta's error code.
   - A 429 response is retried with backoff.
   - A timeout or 5xx response sets `unknown`. Cloud API sends aren't idempotent, so they are never re-sent automatically. The inbox offers "Send again", which creates a new message. The Cloud API has no way to look a message up, so the SPEC §8 reconciliation of an unknown outcome is done by a person: "Send again" on an unknown message asks for confirmation and warns that the customer may see it twice. A message left in `sending` by a crashed attempt is moved to `unknown`, never retried.

7. **The 24-hour customer service window is enforced on the server.** Free-form messages are allowed only within 24 hours of the customer's last inbound message. Outside it, only approved templates can be sent. A violation is `409 MESSAGE_POLICY_VIOLATION`, with a detail the composer shows. Templates are synced from the WABA (`/message_templates`) and stored with Meta's status lowercased to SPEC §11.

8. **Media goes to object storage.** `platform/storage` is an S3 adapter: AWS SDK v2, path-style, with keys prefixed by organization ID.
   - Inbound media is downloaded by a `media` job from the Graph media URL.
   - Outbound attachments (images and documents up to 5 MB) are stored, then uploaded to Graph when the job sends them.
   - The API streams media to the browser after checking conversation access. The browser never sees bucket URLs.
   - Development defaults to the compose S3Mock (`S3_ENDPOINT`, `S3_BUCKET`). In production, credentials come from the standard AWS variables.

9. **Real time is Server-Sent Events.** The stream is `GET /v1/organizations/{organization_id}/events` (SPEC §9).
   - Changes write `stream_events` rows (tenant data, forced RLS) in the business transaction and call `pg_notify('stream_events', organization_id)`.
   - Each API process runs one `LISTEN` connection, a hub that wakes the streams of that organization.
   - A woken stream reads its new rows in a short tenant transaction, filtered to what the member may see. No transaction is held open.
   - Rows carry a sequence ID. `Last-Event-ID` replays missed rows from the last hour.
   - A heartbeat goes out every 25 seconds, and membership is re-checked on each one.
   - Events are cache-invalidation hints (`conversation.updated`, `message.created`, `message.updated`, `notification.created`). Rows older than a day are purged by a scheduled job; replay covers the last hour. Each insert takes a per-organization transaction lock, so sequence numbers commit in order and a stream never skips one.
   - The stream route sits outside the request-timeout group. The web proxy streams it without a timeout.

10. **Retention and erasure** (added with migration 00014). Message content lives only in tenant tables. Jobs refer to stored webhooks and messages by ID; stored webhooks are deleted after 7 days, the longest Meta redelivers. Erasing a contact blanks their messages' text and template values, deletes their attachments, and replaces the conversation's number with `erased:<id>`. The row stays for reporting, and a later message from that number starts a new conversation.

## Consequences

- New optional environment variables: `META_WHATSAPP_CONFIG_ID` (Embedded Signup), `S3_ENDPOINT`, `S3_BUCKET`. Development needs none of them.
- WhatsApp is tested against a fake Graph server until a real number completes a sandbox flow (F-WA). The backlog says so.
- Message content is customer data. It is never logged, events carry only IDs, and webhooks keep the raw payload in `webhook_inbox`. Its retention job is a Phase 2 follow-up.
