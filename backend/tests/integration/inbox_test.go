package integration

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	waToken  = "wa-system-user-token_ci_only"
	waWABA   = "100200300"
	waNumber = "555000111"
)

// jpegBytes sniffs as image/jpeg.
var jpegBytes = append([]byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00}, bytes.Repeat([]byte{0x01}, 64)...)

// fakeCloud imitates the WhatsApp Cloud API endpoints SalesFlow calls.
type fakeCloud struct {
	mu      sync.Mutex
	base    string
	sent    []map[string]any
	uploads int
	// next send outcome: "" ok, "invalid", "server", "throttle_once"
	mode    string
	revoked bool
	// promoApproved flips the second template's status (a Meta review).
	promoApproved bool
}

func (f *fakeCloud) approvePromo() {
	f.mu.Lock()
	f.promoApproved = true
	f.mu.Unlock()
}

func (f *fakeCloud) sends() []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]map[string]any(nil), f.sent...)
}

func (f *fakeCloud) setMode(m string) {
	f.mu.Lock()
	f.mode = m
	f.mu.Unlock()
}

func (f *fakeCloud) handler(t *testing.T) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		path := strings.TrimPrefix(r.URL.Path, "/v26.0")
		if strings.Contains(r.URL.RawQuery, "access_token") {
			t.Errorf("token sent in a URL: %s", r.URL)
		}
		write := func(status int, v any) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(v)
		}
		if path == "/cdn/media-1" {
			if r.Header.Get("Authorization") != "Bearer "+waToken {
				w.WriteHeader(401)
				return
			}
			_, _ = w.Write(jpegBytes)
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+waToken || f.revoked {
			write(401, map[string]any{"error": map[string]any{"message": "Invalid OAuth access token", "type": "OAuthException", "code": 190}})
			return
		}
		switch {
		case path == "/"+waNumber:
			write(200, map[string]any{"id": waNumber, "display_phone_number": "+254 700 123456", "verified_name": "Savanna Homes", "quality_rating": "GREEN"})
		case path == "/"+waWABA+"/phone_numbers":
			write(200, map[string]any{"data": []map[string]any{{"id": waNumber, "display_phone_number": "+254 700 123456", "verified_name": "Savanna Homes"}}})
		case path == "/"+waWABA+"/subscribed_apps":
			write(200, map[string]any{"success": true})
		case path == "/"+waWABA+"/message_templates":
			write(200, map[string]any{"data": []map[string]any{
				{"id": "t-1", "name": "viewing_reminder", "language": "en", "category": "UTILITY", "status": "APPROVED",
					"components": []map[string]any{{"type": "BODY", "text": "Hi {{1}}, your viewing is on {{2}}."}}},
				{"id": "t-2", "name": "december_promo", "language": "en", "category": "MARKETING", "status": map[bool]string{false: "PENDING", true: "APPROVED"}[f.promoApproved],
					"components": []map[string]any{{"type": "BODY", "text": "Offers!"}}},
			}})
		case path == "/"+waNumber+"/media":
			f.uploads++
			write(200, map[string]any{"id": fmt.Sprintf("up-%d", f.uploads)})
		case path == "/"+waNumber+"/messages":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			switch f.mode {
			case "invalid":
				write(400, map[string]any{"error": map[string]any{"message": "Recipient not on WhatsApp", "code": 131026}})
				return
			case "server":
				write(500, map[string]any{"error": map[string]any{"message": "Something went wrong", "code": 131000}})
				return
			case "throttle_always":
				write(429, map[string]any{"error": map[string]any{"message": "Rate limit hit", "code": 130429}})
				return
			case "throttle_once":
				f.mode = ""
				write(429, map[string]any{"error": map[string]any{"message": "Rate limit hit", "code": 130429}})
				return
			}
			f.sent = append(f.sent, body)
			write(200, map[string]any{"messaging_product": "whatsapp", "messages": []map[string]any{{"id": fmt.Sprintf("wamid.out-%d", len(f.sent))}}})
		case path == "/media-1":
			write(200, map[string]any{"url": f.base + "/cdn/media-1", "mime_type": "image/jpeg"})
		default:
			write(404, map[string]any{"error": map[string]any{"message": "Unknown path " + path, "code": 100}})
		}
	})
}

// dumpJobErrors prints failed jobs when the test fails (runs before the
// database is migrated down).
func dumpJobErrors(t *testing.T, e *env) {
	t.Cleanup(func() {
		if !t.Failed() {
			return
		}
		rows, err := e.migrator.Query(context.Background(), "SELECT kind, state, errors::text FROM river_job WHERE errors IS NOT NULL AND array_length(errors, 1) > 0 ORDER BY id")
		if err != nil {
			t.Log(err)
			return
		}
		defer rows.Close()
		for rows.Next() {
			var kind, state, errs string
			_ = rows.Scan(&kind, &state, &errs)
			t.Logf("job %s (%s): %.600s", kind, state, errs)
		}
	})
}

// waWebhook posts a signed Cloud API webhook and returns the status code.
func waWebhook(t *testing.T, st *stack, value map[string]any) int {
	t.Helper()
	value["messaging_product"] = "whatsapp"
	value["metadata"] = map[string]any{"display_phone_number": "254700123456", "phone_number_id": waNumber}
	raw, _ := json.Marshal(map[string]any{"object": "whatsapp_business_account",
		"entry": []map[string]any{{"id": waWABA, "changes": []map[string]any{{"field": "messages", "value": value}}}}})
	req, _ := http.NewRequest("POST", st.srv.URL+"/v1/webhooks/whatsapp", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	sig := signedWebhook(string(raw))
	req.Header.Set(sig[0], sig[1])
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	return res.StatusCode
}

func inboundText(id, from, name, text string) map[string]any {
	return map[string]any{
		"contacts": []map[string]any{{"wa_id": from, "profile": map[string]any{"name": name}}},
		"messages": []map[string]any{{"from": from, "id": id, "timestamp": fmt.Sprint(time.Now().Unix()), "type": "text", "text": map[string]any{"body": text}}},
	}
}

func waStatus(id, status string, ts int64) map[string]any {
	return map[string]any{"statuses": []map[string]any{{"id": id, "status": status, "timestamp": fmt.Sprint(ts), "recipient_id": "254711000111"}}}
}

func (h *harness) conversations(c *client, query string) []map[string]any {
	h.t.Helper()
	r := c.do("GET", h.path("/conversations?"+query), nil)
	expectStatus(h.t, r, 200)
	var out []map[string]any
	for _, x := range r.list() {
		out = append(out, x.(map[string]any))
	}
	return out
}

func (h *harness) thread(c *client, id string) []map[string]any {
	h.t.Helper()
	r := c.do("GET", h.path("/conversations/"+id+"/messages?limit=100"), nil)
	expectStatus(h.t, r, 200)
	var out []map[string]any
	for _, x := range r.list() {
		out = append(out, x.(map[string]any))
	}
	return out
}

func (h *harness) message(c *client, convID, msgID string) map[string]any {
	for _, m := range h.thread(c, convID) {
		if m["id"] == msgID {
			return m
		}
	}
	return nil
}

func (h *harness) waitStatus(c *client, convID, msgID, want string) map[string]any {
	h.t.Helper()
	var m map[string]any
	waitFor(h.t, "message "+want, func() bool {
		m = h.message(c, convID, msgID)
		return m != nil && m["status"] == want
	})
	return m
}

// setInbound moves the customer's last message back in time (the 24-hour window).
func setInbound(t *testing.T, e *env, orgID, convID string, ago time.Duration) {
	t.Helper()
	ctx := testContext(t)
	if err := database.InTenantTx(ctx, e.migrator, uuid.MustParse(orgID), func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "UPDATE conversations SET last_inbound_at = now() - $2::interval WHERE id = $1", convID, fmt.Sprintf("%d seconds", int(ago.Seconds())))
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func (c *client) upload(path, field, filename, contentType string, data []byte, fields map[string]string) response {
	c.t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range fields {
		_ = w.WriteField(k, v)
	}
	hdr := make(map[string][]string)
	hdr["Content-Disposition"] = []string{fmt.Sprintf(`form-data; name=%q; filename=%q`, field, filename)}
	hdr["Content-Type"] = []string{contentType}
	part, _ := w.CreatePart(hdr)
	_, _ = part.Write(data)
	_ = w.Close()
	req, _ := http.NewRequest("POST", c.base+path, &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Origin", webOrigin)
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	out := response{Status: res.StatusCode, Raw: raw, Header: res.Header}
	_ = json.Unmarshal(raw, &out.Body)
	return out
}

func connectWhatsApp(t *testing.T, st *stack, h *harness) *fakeCloud {
	t.Helper()
	fake := &fakeCloud{}
	srv := httptest.NewServer(fake.handler(t))
	t.Cleanup(srv.Close)
	fake.base = srv.URL + "/v26.0"
	st.app.WhatsApp.Client.BaseURL = srv.URL + "/v26.0"
	r := h.owner.do("POST", h.path("/integrations/whatsapp/connect"), map[string]any{"access_token": waToken, "waba_id": waWABA, "phone_number_id": waNumber})
	expectStatus(t, r, 200)
	return fake
}

// E15–E17: connect a number, receive a customer's message as a lead and an
// assigned conversation, reply within the window, templates outside it,
// delivery receipts in any order, media, assignment and resolution: the
// Phase 3 exit condition.
func TestWhatsAppInbox(t *testing.T) {
	e := setup(t)
	st := newStack(t, e)
	dumpJobErrors(t, e)
	h := newHarness(t, st, "")
	agentA, memberA := h.member("agent")
	agentB, memberB := h.member("agent")
	expectStatus(t, h.owner.do("POST", h.path("/assignment-rules"), map[string]any{"name": "WhatsApp", "strategy": "round_robin",
		"conditions": map[string]any{"source_types": []string{"whatsapp"}}, "members": []map[string]any{{"membership_id": memberA}}}), 201)

	// Connecting checks the number belongs to the account; agents can't.
	fake := &fakeCloud{}
	cloud := httptest.NewServer(fake.handler(t))
	t.Cleanup(cloud.Close)
	fake.base = cloud.URL + "/v26.0"
	st.app.WhatsApp.Client.BaseURL = cloud.URL + "/v26.0"
	expectStatus(t, agentA.do("POST", h.path("/integrations/whatsapp/connect"), map[string]any{"access_token": waToken, "waba_id": waWABA, "phone_number_id": waNumber}), 403)
	r := h.owner.do("POST", h.path("/integrations/whatsapp/connect"), map[string]any{"access_token": waToken, "waba_id": waWABA, "phone_number_id": "999"})
	expectStatus(t, r, 422)
	r = h.owner.do("POST", h.path("/integrations/whatsapp/connect"), map[string]any{"access_token": "wrong-token-xxxxxxxxxxxx", "waba_id": waWABA, "phone_number_id": waNumber})
	expectStatus(t, r, 422)
	r = h.owner.do("POST", h.path("/integrations/whatsapp/connect"), map[string]any{"access_token": waToken, "waba_id": waWABA, "phone_number_id": waNumber})
	expectStatus(t, r, 200)
	ov := r.data()
	if nums := ov["numbers"].([]any); len(nums) != 1 || nums[0].(map[string]any)["display_phone_number"] != "+254 700 123456" {
		t.Fatalf("numbers: %s", r.Raw)
	}
	if tm := ov["templates"].([]any); len(tm) != 2 || strings.Contains(string(r.Raw), waToken) {
		t.Fatalf("templates: %s", r.Raw)
	}
	// Another organization can't take the same number.
	other := newHarness(t, st, "")
	expectStatus(t, other.owner.do("POST", other.path("/integrations/whatsapp/connect"), map[string]any{"access_token": waToken, "waba_id": waWABA, "phone_number_id": waNumber}), 409)

	// Handshake and signature.
	expectStatus(t, newClient(t, st.srv).do("GET", "/v1/webhooks/whatsapp?hub.mode=subscribe&hub.verify_token="+testMetaVerify+"&hub.challenge=77", nil), 200)
	bad, _ := http.NewRequest("POST", st.srv.URL+"/v1/webhooks/whatsapp", strings.NewReader(`{"object":"whatsapp_business_account"}`))
	bad.Header.Set("X-Hub-Signature-256", "sha256=00")
	if res, err := http.DefaultClient.Do(bad); err != nil || res.StatusCode != 401 {
		t.Fatalf("unsigned webhook accepted: %v %v", res, err)
	}

	// A new customer writes: contact, lead (assigned by the rule) and a
	// conversation owned by the lead owner. Redeliveries add nothing (T003).
	first := inboundText("wamid.in-1", "254711000111", "Achieng Otieno", "Hi, is the 2 bedroom in Kilimani available?")
	if code := waWebhook(t, st, first); code != 200 {
		t.Fatalf("webhook: %d", code)
	}
	waWebhook(t, st, first)
	waWebhook(t, st, map[string]any{"messages": first["messages"], "contacts": first["contacts"], "extra": 1})
	var conv map[string]any
	waitFor(t, "conversation", func() bool {
		cs := h.conversations(agentA, "")
		if len(cs) == 1 {
			conv = cs[0]
		}
		return conv != nil && conv["unread_count"].(float64) >= 1
	})
	convID := conv["id"].(string)
	time.Sleep(300 * time.Millisecond) // let the duplicate jobs finish
	if th := h.thread(agentA, convID); len(th) != 1 || th[0]["direction"] != "inbound" || conv["contact_name"] != "Achieng Otieno" ||
		conv["assigned_membership_id"] != memberA || conv["customer_address"] != "+254711000111" || conv["window_expires_at"] == nil {
		t.Fatalf("conversation %v thread %v", conv, th)
	}
	leadID := conv["lead_id"].(string)
	l := h.owner.do("GET", h.path("/leads/"+leadID), nil).data()
	if l["source_type"] != "whatsapp" || l["owner_membership_id"] != memberA || l["status"] != "assigned" {
		t.Fatalf("lead: %v", l)
	}

	// Scope: another agent can't see it; the owner can.
	if cs := h.conversations(agentB, ""); len(cs) != 0 {
		t.Fatalf("agent B sees %v", cs)
	}
	expectStatus(t, agentB.do("GET", h.path("/conversations/"+convID), nil), 404)
	expectStatus(t, agentB.do("POST", h.path("/conversations/"+convID+"/messages"), map[string]any{"text": "hi"}), 404)
	if cs := h.conversations(h.owner, ""); len(cs) != 1 {
		t.Fatalf("owner sees %v", cs)
	}
	expectStatus(t, other.owner.do("GET", other.path("/conversations/"+convID), nil), 404)

	// Counts and read.
	c := agentA.do("GET", h.path("/conversations/counts"), nil).data()
	if c["unread_mine"].(float64) != 1 {
		t.Fatalf("counts: %v", c)
	}
	expectStatus(t, agentA.do("POST", h.path("/conversations/"+convID+"/read"), nil), 204)

	// Reply: queued, then accepted with Meta's ID. A retry with the same
	// client ID returns the same message and sends nothing more.
	send := map[string]any{"text": "Hello Achieng, yes it is. When would you like to view?", "client_message_id": "client-0001"}
	r = agentA.do("POST", h.path("/conversations/"+convID+"/messages"), send)
	expectStatus(t, r, 202)
	msgID := r.data()["id"].(string)
	r = agentA.do("POST", h.path("/conversations/"+convID+"/messages"), send)
	if r.data()["id"] != msgID {
		t.Fatalf("idempotent send: %s", r.Raw)
	}
	h.waitStatus(agentA, convID, msgID, "accepted")
	if s := fake.sends(); len(s) != 1 || s[0]["to"] != "254711000111" || s[0]["type"] != "text" {
		t.Fatalf("sends: %v", s)
	}
	// The first reply is the lead's first response.
	l = h.owner.do("GET", h.path("/leads/"+leadID), nil).data()
	if l["status"] != "contacted" || l["first_response_at"] == nil {
		t.Fatalf("lead after reply: %v", l)
	}

	// T012: receipts out of order never move a message backwards.
	now := time.Now().Unix()
	waWebhook(t, st, waStatus("wamid.out-1", "read", now))
	h.waitStatus(agentA, convID, msgID, "read")
	waWebhook(t, st, waStatus("wamid.out-1", "delivered", now-5))
	waWebhook(t, st, waStatus("wamid.out-1", "sent", now-9))
	failed := waStatus("wamid.out-1", "failed", now)
	waWebhook(t, st, failed)
	time.Sleep(500 * time.Millisecond)
	if m := h.message(agentA, convID, msgID); m["status"] != "read" || m["read_at"] == nil {
		t.Fatalf("status went backwards: %v", m)
	}

	// Outside the 24-hour window only templates are allowed.
	setInbound(t, e, h.orgID, convID, 25*time.Hour)
	r = agentA.do("POST", h.path("/conversations/"+convID+"/messages"), map[string]any{"text": "Following up"})
	if r.Status != 409 || r.code() != "MESSAGE_POLICY_VIOLATION" {
		t.Fatalf("window: %s", r.Raw)
	}
	r = agentA.do("GET", h.path("/conversations/"+convID+"/templates"), nil)
	if tl := r.Body["data"].([]any); len(tl) != 1 || tl[0].(map[string]any)["params"].(float64) != 2 {
		t.Fatalf("templates: %s", r.Raw)
	}
	tmpl := map[string]any{"name": "viewing_reminder", "language": "en", "params": []string{"Achieng"}}
	expectStatus(t, agentA.do("POST", h.path("/conversations/"+convID+"/messages"), map[string]any{"template": tmpl}), 422)
	tmpl["params"] = []string{"Achieng", "Saturday 10am"}
	expectStatus(t, agentA.do("POST", h.path("/conversations/"+convID+"/messages"), map[string]any{"template": map[string]any{"name": "december_promo", "language": "en"}}), 422)
	r = agentA.do("POST", h.path("/conversations/"+convID+"/messages"), map[string]any{"template": tmpl})
	expectStatus(t, r, 202)
	if r.data()["body"] != "Hi Achieng, your viewing is on Saturday 10am." {
		t.Fatalf("rendered template: %s", r.Raw)
	}
	h.waitStatus(agentA, convID, r.data()["id"].(string), "accepted")
	if s := fake.sends(); s[len(s)-1]["type"] != "template" {
		t.Fatalf("template payload: %v", s[len(s)-1])
	}

	// Send outcomes: refused is failed; a 5xx is unknown (never resent); a
	// rate limit is retried.
	setInbound(t, e, h.orgID, convID, time.Minute)
	fake.setMode("invalid")
	r = agentA.do("POST", h.path("/conversations/"+convID+"/messages"), map[string]any{"text": "One"})
	m := h.waitStatus(agentA, convID, r.data()["id"].(string), "failed")
	if m["error_detail"] != "This number can't receive WhatsApp messages." {
		t.Fatalf("failed detail: %v", m)
	}
	fake.setMode("server")
	r = agentA.do("POST", h.path("/conversations/"+convID+"/messages"), map[string]any{"text": "Two"})
	h.waitStatus(agentA, convID, r.data()["id"].(string), "unknown")
	before := len(fake.sends())
	fake.setMode("throttle_once")
	r = agentA.do("POST", h.path("/conversations/"+convID+"/messages"), map[string]any{"text": "Three"})
	h.waitStatusSlow(agentA, convID, r.data()["id"].(string), "accepted")
	if len(fake.sends()) != before+1 {
		t.Fatalf("rate-limited send: %d sends", len(fake.sends())-before)
	}

	// Attachments: outbound upload, inbound download, access-checked stream.
	r = agentA.upload(h.path("/conversations/"+convID+"/messages"), "file", "plan.jpg", "image/jpeg", jpegBytes, map[string]string{"text": "Floor plan"})
	expectStatus(t, r, 202)
	h.waitStatus(agentA, convID, r.data()["id"].(string), "accepted")
	if s := fake.sends(); s[len(s)-1]["type"] != "image" {
		t.Fatalf("image payload: %v", s[len(s)-1])
	}
	r = agentA.upload(h.path("/conversations/"+convID+"/messages"), "file", "run.exe", "application/pdf", []byte("MZ\x90\x00not a pdf"), nil)
	expectStatus(t, r, 422)
	waWebhook(t, st, map[string]any{"messages": []map[string]any{{"from": "254711000111", "id": "wamid.in-img", "timestamp": fmt.Sprint(time.Now().Unix()),
		"type": "image", "image": map[string]any{"id": "media-1", "mime_type": "image/jpeg", "caption": "My ID"}}}})
	var img map[string]any
	waitFor(t, "inbound media", func() bool {
		for _, m := range h.thread(agentA, convID) {
			if md, ok := m["media"].(map[string]any); ok && m["direction"] == "inbound" && md["status"] == "available" {
				img = m
			}
		}
		return img != nil
	})
	mediaPath := h.path("/conversations/" + convID + "/messages/" + img["id"].(string) + "/media")
	r = agentA.do("GET", mediaPath, nil)
	if r.Status != 200 || r.Header.Get("Content-Type") != "image/jpeg" || !bytes.Equal(r.Raw, jpegBytes) || r.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("media: %d %v", r.Status, r.Header)
	}
	expectStatus(t, agentB.do("GET", mediaPath, nil), 404)

	// Assign to agent B with optimistic concurrency; B is notified.
	cur := agentA.do("GET", h.path("/conversations/"+convID), nil).data()
	expectStatus(t, agentA.do("POST", h.path("/conversations/"+convID+"/assign"), map[string]any{"membership_id": memberB, "expected_version": cur["version"]}), 403)
	expectStatus(t, h.owner.do("POST", h.path("/conversations/"+convID+"/assign"), map[string]any{"membership_id": memberB, "expected_version": 1}), 409)
	r = h.owner.do("POST", h.path("/conversations/"+convID+"/assign"), map[string]any{"membership_id": memberB, "expected_version": cur["version"]})
	expectStatus(t, r, 200)
	if len(h.conversations(agentA, "")) != 0 || len(h.conversations(agentB, "")) != 1 {
		t.Fatal("reassignment didn't move visibility")
	}
	if !strings.Contains(string(agentB.do("GET", h.path("/notifications"), nil).Raw), "Conversation assigned to you") {
		t.Fatal("assignee not notified")
	}

	// Resolve, then the customer's next message reopens it.
	r = agentB.do("POST", h.path("/conversations/"+convID+"/status"), map[string]any{"status": "resolved", "expected_version": r.data()["version"]})
	expectStatus(t, r, 200)
	if len(h.conversations(agentB, "")) != 0 || len(h.conversations(agentB, "view=resolved")) != 1 {
		t.Fatal("resolved conversation still active")
	}
	waWebhook(t, st, inboundText("wamid.in-2", "254711000111", "Achieng Otieno", "Can I come on Sunday instead?"))
	waitFor(t, "reopen", func() bool {
		cs := h.conversations(agentB, "")
		return len(cs) == 1 && cs[0]["status"] == "open"
	})
	// Snooze needs a future time.
	cur = agentB.do("GET", h.path("/conversations/"+convID), nil).data()
	expectStatus(t, agentB.do("POST", h.path("/conversations/"+convID+"/status"), map[string]any{"status": "snoozed", "expected_version": cur["version"]}), 422)
	expectStatus(t, agentB.do("POST", h.path("/conversations/"+convID+"/status"), map[string]any{"status": "snoozed",
		"snoozed_until": time.Now().Add(2 * time.Hour).Format(time.RFC3339), "expected_version": cur["version"]}), 200)

	// Revoked access: sending marks the integration for reconnection.
	fake.mu.Lock()
	fake.revoked = true
	fake.mu.Unlock()
	setInbound(t, e, h.orgID, convID, time.Minute)
	r = agentB.do("POST", h.path("/conversations/"+convID+"/messages"), map[string]any{"text": "Sure"})
	h.waitStatus(agentB, convID, r.data()["id"].(string), "failed")
	if !strings.Contains(string(h.owner.do("GET", h.path("/integrations"), nil).Raw), "reauthorization_required") {
		t.Fatal("integration not marked for reconnection")
	}
}

// waitStatusSlow allows for River's retry backoff on a rate-limited send.
func (h *harness) waitStatusSlow(c *client, convID, msgID, want string) {
	h.t.Helper()
	deadline := time.Now().Add(40 * time.Second)
	for time.Now().Before(deadline) {
		if m := h.message(c, convID, msgID); m != nil && m["status"] == want {
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
	h.t.Fatalf("message never reached %s: %v", want, h.message(c, convID, msgID))
}

// Starting a conversation from a contact needs a template, and the starter owns it.
func TestWhatsAppStart(t *testing.T) {
	e := setup(t)
	st := newStack(t, e)
	h := newHarness(t, st, "")
	fake := connectWhatsApp(t, st, h)
	r := h.owner.do("POST", h.path("/contacts"), map[string]any{"first_name": "Otieno", "phones": []string{"0722 333 444"}})
	expectStatus(t, r, 201)
	contactID := r.data()["id"].(string)
	r = h.owner.do("GET", h.path("/conversations/templates"), nil)
	if opts := r.Body["data"].([]any); len(opts) != 1 || len(opts[0].(map[string]any)["templates"].([]any)) != 1 {
		t.Fatalf("start options: %s", r.Raw)
	}
	expectStatus(t, h.owner.do("POST", h.path("/conversations"), map[string]any{"contact_id": contactID}), 422)
	r = h.owner.do("POST", h.path("/conversations"), map[string]any{"contact_id": contactID,
		"template": map[string]any{"name": "viewing_reminder", "language": "en", "params": []string{"Otieno", "Monday"}}, "client_message_id": "start-0001"})
	expectStatus(t, r, 201)
	conv := r.data()["conversation"].(map[string]any)
	if conv["customer_address"] != "+254722333444" || conv["window_expires_at"] != nil || conv["assigned_membership_id"] == nil {
		t.Fatalf("started: %s", r.Raw)
	}
	h.waitStatus(h.owner, conv["id"].(string), r.data()["message"].(map[string]any)["id"].(string), "accepted")
	if s := fake.sends(); len(s) != 1 || s[0]["to"] != "254722333444" {
		t.Fatalf("sends: %v", s)
	}
	// Free text before the customer replies is refused.
	r = h.owner.do("POST", h.path("/conversations/"+conv["id"].(string)+"/messages"), map[string]any{"text": "Hello?"})
	if r.Status != 409 {
		t.Fatalf("free text before reply: %s", r.Raw)
	}
}

type sseEvent struct {
	ID, Type string
	Data     map[string]any
}

// openStream reads SSE events into a channel until the test ends.
func openStream(t *testing.T, c *client, path, lastID string) <-chan sseEvent {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	req, _ := http.NewRequestWithContext(ctx, "GET", c.base+path, nil)
	if lastID != "" {
		req.Header.Set("Last-Event-ID", lastID)
	}
	res, err := c.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("stream: %d %v", res.StatusCode, res.Header)
	}
	out := make(chan sseEvent, 100)
	go func() {
		defer close(out) // the server ended the stream
		defer res.Body.Close()
		sc := bufio.NewScanner(res.Body)
		var ev sseEvent
		for sc.Scan() {
			line := sc.Text()
			switch {
			case strings.HasPrefix(line, "id: "):
				ev.ID = line[4:]
			case strings.HasPrefix(line, "event: "):
				ev.Type = line[7:]
			case strings.HasPrefix(line, "data: "):
				_ = json.Unmarshal([]byte(line[6:]), &ev.Data)
			case line == "" && ev.Type != "":
				out <- ev
				ev = sseEvent{}
			}
		}
	}()
	return out
}

func expectEvent(t *testing.T, ch <-chan sseEvent, typ string) sseEvent {
	t.Helper()
	timeout := time.After(10 * time.Second)
	for {
		select {
		case ev, ok := <-ch:
			if !ok {
				t.Fatalf("stream ended before a %s event", typ)
			}
			if ev.Type == typ {
				return ev
			}
		case <-timeout:
			t.Fatalf("no %s event", typ)
		}
	}
}

func expectNoEvent(t *testing.T, ch <-chan sseEvent, wait time.Duration) {
	t.Helper()
	select {
	case ev, ok := <-ch:
		if !ok {
			t.Fatal("stream ended")
		}
		t.Fatalf("unexpected event %v", ev)
	case <-time.After(wait):
	}
}

// expectStreamEnd waits for the server to close a stream.
func expectStreamEnd(t *testing.T, ch <-chan sseEvent, within time.Duration, why string) {
	t.Helper()
	timeout := time.After(within)
	for {
		select {
		case _, ok := <-ch:
			if !ok {
				return
			}
		case <-timeout:
			t.Fatalf("stream still open: %s", why)
		}
	}
}

// SSE (ADR 0008 §9): members get events for conversations they can see,
// other members and organizations don't, and reconnecting replays.
func TestInboxStream(t *testing.T) {
	e := setup(t)
	st := newStack(t, e)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go st.app.Hub.Run(ctx)
	h := newHarness(t, st, "")
	agentA, memberA := h.member("agent")
	agentB, _ := h.member("agent")
	expectStatus(t, h.owner.do("POST", h.path("/assignment-rules"), map[string]any{"name": "WhatsApp", "strategy": "round_robin",
		"conditions": map[string]any{"source_types": []string{"whatsapp"}}, "members": []map[string]any{{"membership_id": memberA}}}), 201)
	connectWhatsApp(t, st, h)
	other := newHarness(t, st, "")
	expectStatus(t, other.owner.do("GET", h.path("/events"), nil), 404)

	streamA := openStream(t, agentA, h.path("/events"), "")
	streamB := openStream(t, agentB, h.path("/events"), "")
	streamOther := openStream(t, other.owner, other.path("/events"), "")
	time.Sleep(200 * time.Millisecond)

	waWebhook(t, st, inboundText("wamid.s-1", "254733000999", "Kip", "Habari"))
	ev := expectEvent(t, streamA, "message.created")
	if ev.Data["resource_type"] != "message" || ev.ID == "" || strings.Contains(fmt.Sprint(ev.Data), "Habari") {
		t.Fatalf("event: %v", ev)
	}
	expectEvent(t, streamA, "notification.created")
	expectNoEvent(t, streamB, 700*time.Millisecond)
	expectNoEvent(t, streamOther, 10*time.Millisecond)

	// Reconnecting with Last-Event-ID replays what came after it.
	replay := openStream(t, agentA, h.path("/events"), "0")
	if got := expectEvent(t, replay, "message.created"); got.ID != ev.ID {
		t.Fatalf("replayed %v, want id %s", got, ev.ID)
	}
}

// The purge spans tenants although stream_events has forced RLS (ADR 0008 §9).
func TestStreamEventPurge(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	var orgs [2]uuid.UUID
	for i := range orgs {
		h := newHarness(t, newStack(t, e), "")
		orgs[i] = uuid.MustParse(h.orgID)
		for _, age := range []string{"2 days", "1 minute"} {
			if err := database.InTenantTx(ctx, e.migrator, orgs[i], func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, `INSERT INTO stream_events (organization_id, event_type, resource_type, resource_id, created_at)
					VALUES ($1, 'conversation.updated', 'conversation', gen_random_uuid(), now() - $2::interval)`, orgs[i], age)
				return err
			}); err != nil {
				t.Fatal(err)
			}
		}
	}
	var purged int64
	if err := e.app.QueryRow(ctx, "SELECT purge_stream_events(now() - interval '1 day')").Scan(&purged); err != nil {
		t.Fatal(err)
	}
	if purged < 2 {
		t.Fatalf("purged %d rows, want at least the 2 old ones", purged)
	}
	for _, org := range orgs {
		var left int
		if err := database.InTenantTx(ctx, e.migrator, org, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, "SELECT count(*) FROM stream_events WHERE organization_id = $1", org).Scan(&left)
		}); err != nil {
			t.Fatal(err)
		}
		if left != 1 {
			t.Fatalf("organization %s keeps %d events, want the recent one", org, left)
		}
	}
}
