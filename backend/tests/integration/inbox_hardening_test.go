package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Okemwag/rominopage/backend/internal/integration/whatsapp"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/storage"
	"github.com/Okemwag/rominopage/backend/internal/realtime"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Retention and erasure (Kenya DPA, SPEC §7): job arguments carry
// references only, erasing a contact scrubs their WhatsApp messages,
// attachments and number, and stored webhooks are deleted after 7 days.
func TestInboxRetentionAndErasure(t *testing.T) {
	e := setup(t)
	st := newStack(t, e)
	dumpJobErrors(t, e)
	ctx := testContext(t)
	h := newHarness(t, st, "")
	org := uuid.MustParse(h.orgID)
	fake := connectWhatsApp(t, st, h)

	const secret, phone = "Nyumba yangu iko Kilimani", "254711222333"
	waWebhook(t, st, inboundText("wamid.r-1", phone, "Wanjiku Siri", secret))
	var convID, contactID string
	waitFor(t, "conversation", func() bool {
		if cs := h.conversations(h.owner, ""); len(cs) == 1 {
			convID, contactID = cs[0]["id"].(string), cs[0]["contact_id"].(string)
		}
		return convID != ""
	})

	// A template (values stored on the message) and an attachment.
	r := h.owner.do("POST", h.path("/conversations/"+convID+"/messages"), map[string]any{"client_message_id": "ret-tmpl-01",
		"template": map[string]any{"name": "viewing_reminder", "language": "en", "params": []string{"Wanjiku", "Jumamosi saa nne"}}})
	expectStatus(t, r, 202)
	h.waitStatus(h.owner, convID, r.data()["id"].(string), "accepted")
	if s := fake.sends(); len(s) != 1 || !strings.Contains(mustJSON(t, s[0]), "Jumamosi saa nne") {
		t.Fatalf("template values not sent: %v", s)
	}
	up := h.owner.upload(h.path("/conversations/"+convID+"/messages"), "file", "plan.jpg", "image/jpeg", jpegBytes, map[string]string{"client_message_id": "ret-file-01"})
	expectStatus(t, up, 202)
	fileID := up.data()["id"].(string)
	h.waitStatus(h.owner, convID, fileID, "accepted")

	// No message text, number, name or template value in any job's arguments.
	rows, err := e.migrator.Query(ctx, "SELECT kind, args::text FROM river_job WHERE kind LIKE 'conversation.%'")
	if err != nil {
		t.Fatal(err)
	}
	kinds := 0
	for rows.Next() {
		var kind, args string
		if err := rows.Scan(&kind, &args); err != nil {
			t.Fatal(err)
		}
		kinds++
		for _, leak := range []string{"Kilimani", phone, "Wanjiku", "Jumamosi"} {
			if strings.Contains(args, leak) {
				t.Errorf("job %s carries %q: %s", kind, leak, args)
			}
		}
	}
	rows.Close()
	if kinds < 3 {
		t.Fatalf("expected inbound and send jobs, saw %d", kinds)
	}

	var key string
	if err := database.InTenantTx(ctx, e.migrator, org, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT media->>'key' FROM messages WHERE id = $1", fileID).Scan(&key)
	}); err != nil {
		t.Fatal(err)
	}
	store := st.app.Conversations.Store.(*storage.Memory)
	if !store.Has(key) {
		t.Fatalf("attachment %s not stored", key)
	}

	// The WhatsApp contact is merged into another record first: erasing the
	// surviving contact must reach the thread too.
	survivor := h.owner.do("POST", h.path("/contacts"), map[string]any{"first_name": "W. Kamau"}).data()["id"].(string)
	expectStatus(t, h.owner.do("POST", h.path("/contacts/merge"), map[string]any{"surviving_contact_id": survivor, "merged_contact_id": contactID}), 200)
	contactID = survivor

	// Erasure.
	expectStatus(t, h.owner.do("POST", h.path("/contacts/"+contactID+"/erase"), nil), 204)
	for _, m := range h.thread(h.owner, convID) {
		if (m["body"] != "[erased]" && m["body"] != "") || m["media"] != nil {
			t.Fatalf("message survived erasure: %v", m)
		}
	}
	c := h.owner.do("GET", h.path("/conversations/"+convID), nil).data()
	if c["customer_address"] != "" || c["last_message_preview"] != "[erased]" {
		t.Fatalf("conversation survived erasure: %v", c)
	}
	expectStatus(t, h.owner.do("POST", h.path("/conversations/"+convID+"/messages"), map[string]any{"text": "Hello?"}), 409)
	waitFor(t, "attachment deleted", func() bool { return !store.Has(key) })
	var left int
	if err := database.InTenantTx(ctx, e.migrator, org, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT count(*) FROM messages WHERE body LIKE '%Kilimani%' OR template_params IS NOT NULL").Scan(&left)
	}); err != nil || left != 0 {
		t.Fatalf("erased text left in %d messages (%v)", left, err)
	}
	if err := database.InTenantTx(ctx, e.migrator, org, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM notifications WHERE title || body LIKE ANY($1))
			+ (SELECT count(*) FROM leads WHERE title LIKE ANY($1))`, []string{"%Wanjiku%", "%Kilimani%", "%" + phone + "%"}).Scan(&left)
	}); err != nil || left != 0 {
		t.Fatalf("erased name or text left in %d notifications or leads (%v)", left, err)
	}

	// The same number writing again starts a new conversation.
	waWebhook(t, st, inboundText("wamid.r-2", phone, "Wanjiku", "Habari tena"))
	waitFor(t, "new conversation", func() bool { return len(h.conversations(h.owner, "view=all")) == 2 })

	// Stored webhooks go after 7 days.
	if _, err := e.migrator.Exec(ctx, "UPDATE webhook_inbox SET received_at = now() - interval '8 days' WHERE payload::text LIKE '%wamid.r-1%'"); err != nil {
		t.Fatal(err)
	}
	var purged int64
	if err := e.app.QueryRow(ctx, "SELECT purge_provider_data()").Scan(&purged); err != nil || purged < 1 {
		t.Fatalf("purged %d (%v)", purged, err)
	}
	var stored int
	if err := e.migrator.QueryRow(ctx, "SELECT count(*) FROM webhook_inbox WHERE payload::text LIKE '%wamid.r-1%'").Scan(&stored); err != nil || stored != 0 {
		t.Fatalf("old webhook kept: %d (%v)", stored, err)
	}
}

// Visibility and assignment by scope (ADR 0008 §3), and a send that stays
// rate limited ends failed rather than retrying forever.
func TestInboxScopes(t *testing.T) {
	e := setup(t)
	st := newStack(t, e)
	dumpJobErrors(t, e)
	ctx := testContext(t)
	h := newHarness(t, st, "")
	agentA, memberA := h.member("agent")
	agentB, _ := h.member("agent")
	manager, managerMember := h.member("manager")
	outsider, _ := h.member("manager")
	expectStatus(t, h.owner.do("POST", h.path("/assignment-rules"), map[string]any{"name": "WhatsApp", "strategy": "round_robin",
		"conditions": map[string]any{"source_types": []string{"whatsapp"}}, "members": []map[string]any{{"membership_id": memberA}}}), 201)
	fake := connectWhatsApp(t, st, h)
	waWebhook(t, st, inboundText("wamid.sc-1", "254700111222", "Baraka", "Bei gani?"))
	var conv map[string]any
	waitFor(t, "conversation", func() bool {
		if cs := h.conversations(agentA, ""); len(cs) == 1 {
			conv = cs[0]
		}
		return conv != nil
	})
	convID := conv["id"].(string)

	// Team scope: the manager of agent A's team sees it, another doesn't.
	r := h.owner.do("POST", h.path("/teams"), map[string]any{"name": "Westlands"})
	expectStatus(t, r, 201)
	team := r.data()["id"].(string)
	for _, m := range []string{memberA, managerMember} {
		expectStatus(t, h.owner.do("POST", h.path("/teams/"+team+"/members"), map[string]any{"membership_id": m}), 204)
	}
	if len(h.conversations(manager, "")) != 1 {
		t.Fatal("team manager can't see the team's conversation")
	}
	if len(h.conversations(outsider, "")) != 0 || len(h.conversations(agentB, "")) != 0 {
		t.Fatal("conversation visible outside its team")
	}
	expectStatus(t, outsider.do("GET", h.path("/conversations/"+convID), nil), 404)

	// Read everywhere but assign only their own: can't take a colleague's.
	expectStatus(t, h.owner.do("POST", h.path("/roles"), map[string]any{"key": "inbox_watcher", "name": "Inbox watcher",
		"grants": map[string]any{"conversation.read": "all", "conversation.assign": "own"}}), 201)
	watcher, watcherMember := h.member("inbox_watcher")
	if len(h.conversations(watcher, "")) != 1 {
		t.Fatal("watcher can't read all conversations")
	}
	version := conv["version"]
	expectStatus(t, watcher.do("POST", h.path("/conversations/"+convID+"/assign"), map[string]any{"membership_id": watcherMember, "expected_version": version}), 404)
	expectStatus(t, watcher.do("POST", h.path("/conversations/"+convID+"/assign"), map[string]any{"membership_id": nil, "expected_version": version}), 404)

	// Unassigned conversations are visible to assigners only.
	cur := h.owner.do("GET", h.path("/conversations/"+convID), nil).data()
	expectStatus(t, h.owner.do("POST", h.path("/conversations/"+convID+"/assign"), map[string]any{"membership_id": nil, "expected_version": cur["version"]}), 200)
	if len(h.conversations(agentA, "")) != 0 || len(h.conversations(agentB, "")) != 0 {
		t.Fatal("agents see an unassigned conversation")
	}
	if len(h.conversations(outsider, "unassigned=true")) != 1 {
		t.Fatal("an assigner can't see the unassigned conversation")
	}

	// A send that WhatsApp keeps rate limiting fails after the last attempt.
	fake.setMode("throttle_always")
	r = h.owner.do("POST", h.path("/conversations/"+convID+"/messages"), map[string]any{"text": "Bei ni KSh 45,000", "client_message_id": "scope-429-01"})
	expectStatus(t, r, 202)
	msgID := r.data()["id"].(string)
	waitFor(t, "retry scheduled", func() bool {
		var n int
		_ = e.migrator.QueryRow(ctx, "SELECT count(*) FROM river_job WHERE kind = 'conversation.send' AND state = 'retryable'").Scan(&n)
		return n == 1
	})
	if m := h.message(h.owner, convID, msgID); m["status"] != "queued" {
		t.Fatalf("throttled send should wait queued: %v", m)
	}
	// Skip River's backoff: the next attempt is the last.
	if _, err := e.migrator.Exec(ctx, "UPDATE river_job SET attempt = max_attempts - 1, scheduled_at = now() WHERE kind = 'conversation.send' AND state = 'retryable'"); err != nil {
		t.Fatal(err)
	}
	m := h.waitStatus(h.owner, convID, msgID, "failed")
	if !strings.HasPrefix(m["error_code"].(string), "rate_limited") {
		t.Fatalf("error code: %v", m)
	}
}

// Streams end when the member is removed or signs out, and one member
// can't hold unlimited streams.
func TestInboxStreamLifecycle(t *testing.T) {
	e := setup(t)
	st := newStack(t, e)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go st.app.Hub.Run(ctx)
	old := realtime.Heartbeat()
	realtime.SetHeartbeat(300 * time.Millisecond)
	t.Cleanup(func() { realtime.SetHeartbeat(old) })
	h := newHarness(t, st, "")

	removed, removedMember := h.member("agent")
	stream := openStream(t, removed, h.path("/events"), "")
	var version float64
	for _, m := range h.owner.do("GET", h.path("/members?limit=50"), nil).list() {
		if mm := m.(map[string]any); mm["id"] == removedMember {
			version = mm["version"].(float64)
		}
	}
	expectStatus(t, h.owner.do("DELETE", h.path("/members/"+removedMember), map[string]any{"expected_version": version}), 204)
	expectStreamEnd(t, stream, 5*time.Second, "after the member was removed")

	signedOut, _ := h.member("agent")
	stream = openStream(t, signedOut, h.path("/events"), "")
	expectStatus(t, signedOut.do("POST", "/v1/auth/logout", nil), http.StatusNoContent)
	expectStreamEnd(t, stream, 5*time.Second, "after signing out")

	busy, _ := h.member("agent")
	for i := 0; i < realtime.MaxStreamsPerMember; i++ {
		openStream(t, busy, h.path("/events"), "")
	}
	req, _ := http.NewRequest("GET", busy.base+h.path("/events"), nil)
	res, err := busy.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("stream %d: %d, want 429", realtime.MaxStreamsPerMember+1, res.StatusCode)
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// A template status webhook (routed by the account ID) refreshes the
// workspace's templates without anyone pressing Refresh.
func TestTemplateStatusWebhook(t *testing.T) {
	defer func(w time.Duration) { whatsapp.SyncWindow = w }(whatsapp.SyncWindow)
	whatsapp.SyncWindow = time.Second
	e := setup(t)
	st := newStack(t, e)
	dumpJobErrors(t, e)
	h := newHarness(t, st, "")
	fake := connectWhatsApp(t, st, h)
	status := func() string {
		for _, x := range h.owner.do("GET", h.path("/integrations/whatsapp"), nil).data()["templates"].([]any) {
			if tm := x.(map[string]any); tm["name"] == "december_promo" {
				return tm["status"].(string)
			}
		}
		return ""
	}
	if got := status(); got != "pending" {
		t.Fatalf("before review: %q", got)
	}
	fake.approvePromo()
	raw, _ := json.Marshal(map[string]any{"object": "whatsapp_business_account", "entry": []map[string]any{{"id": waWABA, "changes": []map[string]any{{
		"field": "message_template_status_update",
		"value": map[string]any{"event": "APPROVED", "message_template_id": "t-2", "message_template_name": "december_promo", "message_template_language": "en"},
	}}}}})
	req, _ := http.NewRequest("POST", st.srv.URL+"/v1/webhooks/whatsapp", strings.NewReader(string(raw)))
	sig := signedWebhook(string(raw))
	req.Header.Set(sig[0], sig[1])
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil || res.StatusCode != 200 {
		t.Fatalf("webhook: %v %v", res, err)
	}
	res.Body.Close()
	waitFor(t, "template approved", func() bool { return status() == "approved" })
}
