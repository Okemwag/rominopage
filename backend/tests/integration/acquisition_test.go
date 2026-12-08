package integration

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Okemwag/rominopage/backend/internal/assignment"
	"github.com/Okemwag/rominopage/backend/internal/lead"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// waitFor polls until cond is true or the deadline passes.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func (h *harness) leads(c *client, query string) []map[string]any {
	h.t.Helper()
	r := c.do("GET", h.path("/leads?limit=100&"+query), nil)
	expectStatus(h.t, r, 200)
	var out []map[string]any
	for _, l := range r.list() {
		out = append(out, l.(map[string]any))
	}
	return out
}

// T006: concurrent leads under a round-robin rule are spread evenly, capacity
// is respected, and with nobody free the lead stays unassigned.
func TestAssignmentRoundRobin(t *testing.T) {
	e := setup(t)
	st := newStack(t, e)
	h := newHarness(t, st, "")
	agentA, memberA := h.member("agent")
	_, memberB := h.member("agent")

	// Only owners/admins (lead.assign at all scope) manage rules.
	expectStatus(t, agentA.do("POST", h.path("/assignment-rules"), map[string]any{"name": "x", "strategy": "round_robin",
		"members": []map[string]any{{"membership_id": memberA}}}), 403)
	r := h.owner.do("POST", h.path("/assignment-rules"), map[string]any{"name": "Sales floor", "strategy": "round_robin",
		"members": []map[string]any{{"membership_id": memberA}, {"membership_id": memberB}}, "sla_minutes": 15})
	expectStatus(t, r, 201)
	rule := r.data()

	var wg sync.WaitGroup
	for i := range 10 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			r := h.owner.do("POST", h.path("/leads"), map[string]any{"title": fmt.Sprintf("Inquiry %d", i), "auto_assign": true,
				"contact": map[string]any{"first_name": fmt.Sprintf("Buyer %d", i), "phones": []string{fmt.Sprintf("+2547110%05d", i)}}})
			if r.Status != 201 {
				t.Errorf("lead %d: %s", i, r.Raw)
			}
		}(i)
	}
	wg.Wait()
	counts := map[string]int{}
	for _, l := range h.leads(h.owner, "") {
		if o, ok := l["owner_membership_id"].(string); ok {
			counts[o]++
		}
		if l["sla_due_at"] == nil || l["status"] != "assigned" {
			t.Fatalf("auto-assigned lead without SLA: %v", l)
		}
	}
	if counts[memberA] != 5 || counts[memberB] != 5 {
		t.Fatalf("T006: uneven round robin %v", counts)
	}

	// Capacity: A is full, so the next leads all go to B.
	r = h.owner.do("PATCH", h.path("/assignment-rules/"+rule["id"].(string)), map[string]any{"expected_version": rule["version"],
		"name": "Sales floor", "strategy": "round_robin",
		"members": []map[string]any{{"membership_id": memberA, "max_open_leads": 5}, {"membership_id": memberB, "max_open_leads": 6}}})
	expectStatus(t, r, 200)
	r = h.owner.do("POST", h.path("/leads"), map[string]any{"title": "Overflow", "auto_assign": true, "contact": map[string]any{"first_name": "Overflow"}})
	expectStatus(t, r, 201)
	if r.data()["lead"].(map[string]any)["owner_membership_id"] != memberB {
		t.Fatalf("capacity not respected: %s", r.Raw)
	}
	// Everyone full: unassigned, and the owner (who can assign) is told.
	r = h.owner.do("POST", h.path("/leads"), map[string]any{"title": "Nobody free", "auto_assign": true, "contact": map[string]any{"first_name": "Late"}})
	expectStatus(t, r, 201)
	if l := r.data()["lead"].(map[string]any); l["owner_membership_id"] != nil || l["status"] != "new" {
		t.Fatalf("expected an unassigned lead: %s", r.Raw)
	}
	r = h.owner.do("GET", h.path("/notifications"), nil)
	if !strings.Contains(string(r.Raw), "Unassigned lead: Nobody free") {
		t.Fatalf("no unassigned alert: %s", r.Raw)
	}
	// Agents see their own new-lead notifications.
	if r = agentA.do("GET", h.path("/notifications"), nil); !strings.Contains(string(r.Raw), "New lead:") {
		t.Fatalf("assignee not notified: %s", r.Raw)
	}
}

// SLA: a missed first response is recorded and escalated; answered or
// rescheduled leads are left alone; "reassign" rules hand the lead on.
func TestAssignmentSLA(t *testing.T) {
	e := setup(t)
	st := newStack(t, e)
	h := newHarness(t, st, "")
	_, memberA := h.member("agent")
	_, memberB := h.member("agent")
	expectStatus(t, h.owner.do("POST", h.path("/assignment-rules"), map[string]any{"name": "Escalating", "strategy": "round_robin",
		"members": []map[string]any{{"membership_id": memberA}, {"membership_id": memberB}}, "sla_minutes": 10, "sla_action": "reassign"}), 201)

	newLead := func(title string) map[string]any {
		r := h.owner.do("POST", h.path("/leads"), map[string]any{"title": title, "auto_assign": true, "contact": map[string]any{"first_name": title}})
		expectStatus(t, r, 201)
		return r.data()["lead"].(map[string]any)
	}
	orgID := uuid.MustParse(h.orgID)
	check := func(l map[string]any, at int64) {
		t.Helper()
		ctx := testContext(t)
		if err := database.InTenantTx(ctx, e.app, orgID, func(tx pgx.Tx) error {
			return assignment.CheckSLA(ctx, tx, nil, assignment.SLAArgs{OrganizationID: orgID, LeadID: uuid.MustParse(l["id"].(string)), At: at})
		}); err != nil {
			t.Fatal(err)
		}
	}
	due := func(l map[string]any) int64 {
		d, _ := time.Parse(time.RFC3339, l["sla_due_at"].(string))
		return d.Unix()
	}

	l := newLead("Waiting")
	first := l["owner_membership_id"]
	check(l, due(l)-60) // a stale timer does nothing
	if got := h.owner.do("GET", h.path("/leads/"+l["id"].(string)), nil).data(); got["owner_membership_id"] != first {
		t.Fatalf("stale SLA job acted: %v", got)
	}
	check(l, due(l))
	got := h.owner.do("GET", h.path("/leads/"+l["id"].(string)), nil).data()
	if got["owner_membership_id"] == first || got["owner_membership_id"] == nil || got["sla_breached_at"] != nil {
		t.Fatalf("SLA reassignment: before %v after %v", first, got)
	}
	r := h.owner.do("GET", h.path("/notifications"), nil)
	if !strings.Contains(string(r.Raw), "Response overdue: Waiting") {
		t.Fatalf("no escalation notice: %s", r.Raw)
	}
	var events, audits int
	if err := database.InTenantTx(testContext(t), e.migrator, orgID, func(tx pgx.Tx) error {
		ctx := testContext(t)
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM outbox_events WHERE aggregate_id = $1 AND event_type = 'lead.assigned'
			AND data->>'reason' = 'sla_escalation'`, l["id"]).Scan(&events); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE resource_id = $1 AND action = 'lead.reassigned' AND actor_type = 'system'`,
			l["id"]).Scan(&audits)
	}); err != nil {
		t.Fatal(err)
	}
	if events != 1 || audits != 1 {
		t.Fatalf("SLA reassignment: %d lead.assigned events, %d system audit entries", events, audits)
	}

	// A lead that was answered is left alone.
	l = newLead("Answered")
	expectStatus(t, h.owner.do("POST", h.path("/leads/"+l["id"].(string)+"/status"), map[string]any{"status": "contacted"}), 200)
	check(l, due(l))
	if got := h.owner.do("GET", h.path("/leads/"+l["id"].(string)), nil).data(); got["sla_breached_at"] != nil || got["owner_membership_id"] != l["owner_membership_id"] {
		t.Fatalf("answered lead escalated: %v", got)
	}
}

// E14b: hosted and embedded website forms.
func TestWebForms(t *testing.T) {
	e := setup(t)
	st := newStack(t, e)
	h := newHarness(t, st, "")
	agent, _ := h.member("agent")

	body := map[string]any{"name": "Contact us", "title": "Talk to sales", "fields": []map[string]any{
		{"key": "name", "label": "Your name", "type": "text", "required": true},
		{"key": "phone", "label": "Phone", "type": "phone", "required": true},
		{"key": "plan", "label": "Plan", "type": "select", "options": []string{"Starter", "Growth"}},
		{"key": "message", "label": "How can we help?", "type": "textarea"},
	}, "allowed_origins": []string{"https://shop.example.co.ke"}, "tags": []string{"website"}}
	expectStatus(t, agent.do("POST", h.path("/web-forms"), body), 403)
	// A form nobody can be reached through is refused.
	expectStatus(t, h.owner.do("POST", h.path("/web-forms"), map[string]any{"name": "x", "fields": []map[string]any{{"key": "name", "label": "Name", "type": "text"}}}), 422)
	// No phishing: secrets can't be asked for, and the thank-you page stays on the business's site.
	expectStatus(t, h.owner.do("POST", h.path("/web-forms"), map[string]any{"name": "x", "fields": []map[string]any{
		{"key": "phone", "label": "Phone", "type": "phone"}, {"key": "pin", "label": "M-Pesa PIN", "type": "text"}}}), 422)
	expectStatus(t, h.owner.do("POST", h.path("/web-forms"), map[string]any{"name": "x", "fields": body["fields"],
		"allowed_origins": []string{"https://shop.example.co.ke"}, "redirect_url": "https://evil.example/thanks"}), 422)
	body["consent_text"] = "I agree to be contacted about my enquiry."
	r := h.owner.do("POST", h.path("/web-forms"), body)
	expectStatus(t, r, 201)
	form := r.data()
	key := form["public_key"].(string)
	if form["hosted_url"] != webOrigin+"/f/"+key {
		t.Fatalf("hosted url: %s", r.Raw)
	}

	visitor := newClient(t, st.srv)
	r = visitor.do("GET", "/v1/public/forms/"+key, nil)
	expectStatus(t, r, 200)
	if strings.Contains(string(r.Raw), "maps_to") || strings.Contains(string(r.Raw), "allowed_origins") {
		t.Fatalf("public form leaks settings: %s", r.Raw)
	}
	if r.data()["business_name"] == "" || r.Header.Get("Access-Control-Allow-Credentials") != "" {
		t.Fatalf("public form: business name missing or credentials allowed: %s %v", r.Raw, r.Header)
	}
	submit := func(origin string, fields map[string]any, extra map[string]any) response {
		in := map[string]any{"fields": fields, "fill_ms": 10_000, "page_url": "https://shop.example.co.ke/pricing?x=1#top",
			"utm": map[string]string{"utm_source": "google", "utm_campaign": "december"}}
		for k, v := range extra {
			in[k] = v
		}
		return visitor.do("POST", "/v1/public/forms/"+key+"/submissions", in, "Origin", origin)
	}
	good := map[string]any{"name": "Achieng Otieno", "phone": "0722 111 333", "plan": "Growth", "message": "Need 5 seats"}
	expectStatus(t, submit(webOrigin, good, map[string]any{"consent": false}), 422)
	consented := func(extra map[string]any) map[string]any {
		extra["consent"] = true
		return extra
	}

	// Validation, origins.
	expectStatus(t, submit(webOrigin, map[string]any{"name": "No phone"}, nil), 422)
	expectStatus(t, submit(webOrigin, map[string]any{"name": "x", "phone": "0722111333", "plan": "Enterprise"}, nil), 422)
	if r = submit("https://evil.example", good, nil); r.Status != 403 {
		t.Fatalf("foreign origin: %d %s", r.Status, r.Raw)
	}
	// Honeypot and instant submits look successful but store nothing.
	expectStatus(t, submit(webOrigin, good, consented(map[string]any{"website": "spam"})), 201)
	expectStatus(t, submit(webOrigin, good, consented(map[string]any{"fill_ms": 300})), 201)
	if n := len(h.leads(h.owner, "source_type=website")); n != 0 {
		t.Fatalf("spam created %d leads", n)
	}

	// A real submission from the allowed website, retried with the same ID.
	r = submit("https://shop.example.co.ke", good, consented(map[string]any{"submission_id": "sub-0001-abc"}))
	expectStatus(t, r, 201)
	if r.Header.Get("Access-Control-Allow-Origin") != "https://shop.example.co.ke" {
		t.Fatalf("CORS header: %v", r.Header)
	}
	expectStatus(t, submit("https://shop.example.co.ke", good, consented(map[string]any{"submission_id": "sub-0001-abc"})), 201)
	leads := h.leads(h.owner, "source_type=website")
	if len(leads) != 1 {
		t.Fatalf("expected one website lead, got %d", len(leads))
	}
	l := h.owner.do("GET", h.path("/leads/"+leads[0]["id"].(string)), nil).data()
	attr := l["attribution"].(map[string]any)
	if attr["utm_source"] != "google" || attr["form_name"] != "Contact us" || attr["page_url"] != "https://shop.example.co.ke/pricing?x=1" {
		t.Fatalf("attribution: %v", attr)
	}
	if !strings.Contains(fmt.Sprint(l["requirements"]), "Need 5 seats") || !strings.Contains(fmt.Sprint(l["requirements"]), "Plan: Growth") {
		t.Fatalf("answers not kept: %v", l["requirements"])
	}
	c := h.owner.do("GET", h.path("/contacts/"+l["contact_id"].(string)), nil).data()
	if c["primary_phone"] != "+254722111333" || c["first_name"] != "Achieng" {
		t.Fatalf("contact: %v", c)
	}
	// Consent ticked on the form is a consent record, with the wording as evidence.
	r = h.owner.do("GET", h.path("/contacts/"+l["contact_id"].(string)+"/consents"), nil)
	if cs := r.list(); len(cs) != 1 || cs[0].(map[string]any)["channel"] != "phone" || cs[0].(map[string]any)["source"] != "web_form" ||
		!strings.Contains(string(r.Raw), "I agree to be contacted") {
		t.Fatalf("consent: %s", r.Raw)
	}
	r = h.owner.do("GET", h.path("/web-forms/"+form["id"].(string)+"/submissions"), nil)
	if len(r.list()) != 1 {
		t.Fatalf("submissions: %s", r.Raw)
	}

	// Deactivated forms stop accepting responses.
	expectStatus(t, h.owner.do("PATCH", h.path("/web-forms/"+form["id"].(string)), map[string]any{"expected_version": form["version"],
		"name": "Contact us", "fields": body["fields"], "active": false}), 200)
	expectStatus(t, visitor.do("GET", "/v1/public/forms/"+key, nil), 404)
	expectStatus(t, submit(webOrigin, good, consented(map[string]any{})), 404)

	// Another organization can't see this form.
	other := newHarness(t, st, "")
	expectStatus(t, other.owner.do("GET", other.path("/web-forms/"+form["id"].(string)), nil), 404)
}

// fakeGraph imitates the parts of the Graph API SalesFlow uses.
type fakeGraph struct {
	mu        sync.Mutex
	leads     map[string]map[string]any // leadgen ID -> lead
	revoked   bool
	formLeads []string // IDs returned by the form's /leads (reconciliation)
}

func (f *fakeGraph) handler(t *testing.T) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		path := strings.TrimPrefix(r.URL.Path, "/v26.0")
		token := r.URL.Query().Get("access_token")
		if r.Method == http.MethodPost {
			_ = r.ParseForm()
			token = r.PostForm.Get("access_token")
		}
		if token != "" && r.URL.Query().Get("appsecret_proof") == "" && r.PostForm.Get("appsecret_proof") == "" {
			t.Errorf("graph call without appsecret_proof: %s", path)
		}
		if f.revoked && token != "" {
			w.WriteHeader(400)
			_, _ = w.Write([]byte(`{"error":{"message":"Error validating access token","type":"OAuthException","code":190}}`))
			return
		}
		write := func(v any) { _ = json.NewEncoder(w).Encode(v) }
		switch {
		case path == "/oauth/access_token":
			write(map[string]any{"access_token": "user-token", "expires_in": 5184000})
		case path == "/me":
			write(map[string]any{"id": "fb-user-1", "name": "Wanjiku M"})
		case path == "/me/accounts":
			write(map[string]any{"data": []map[string]any{{"id": "page-1", "name": "Savanna Homes", "access_token": "page-token-1"}}})
		case path == "/page-1/subscribed_apps":
			write(map[string]any{"success": true})
		case path == "/page-1/leadgen_forms":
			write(map[string]any{"data": []map[string]any{{"id": "form-1", "name": "Viewing request", "status": "ACTIVE",
				"questions": []map[string]any{{"key": "full_name", "label": "Full name", "type": "FULL_NAME"},
					{"key": "phone_number", "label": "Phone", "type": "PHONE"},
					{"key": "budget", "label": "Monthly budget", "type": "CUSTOM"}}}}})
		case path == "/form-1/leads":
			var data []map[string]any
			for _, id := range f.formLeads {
				data = append(data, f.leads[id])
			}
			write(map[string]any{"data": data})
		default:
			if l, ok := f.leads[strings.TrimPrefix(path, "/")]; ok {
				write(l)
				return
			}
			w.WriteHeader(404)
			_, _ = w.Write([]byte(`{"error":{"message":"Unknown path","code":100}}`))
		}
	})
}

func metaLead(id, name, phone string) map[string]any {
	return map[string]any{"id": id, "created_time": time.Now().UTC().Format("2006-01-02T15:04:05-0700"), "form_id": "form-1",
		"ad_id": "ad-9", "ad_name": "December promo", "campaign_id": "cmp-7", "campaign_name": "Kiambu rentals", "platform": "fb",
		"field_data": []map[string]any{{"name": "full_name", "values": []string{name}}, {"name": "phone_number", "values": []string{phone}},
			{"name": "budget", "values": []string{"KES 40,000"}}}}
}

func signedWebhook(body string) []string {
	m := hmac.New(sha256.New, []byte(testMetaSecret))
	m.Write([]byte(body))
	return []string{"X-Hub-Signature-256", "sha256=" + hex.EncodeToString(m.Sum(nil)), "Origin", ""}
}

// E13: connect Meta, receive a verified webhook, get an attributed and
// assigned lead (the Phase 2 exit condition); duplicates (T003) and
// reconciliation of a missed webhook (T011).
func TestMetaLeadAds(t *testing.T) {
	e := setup(t)
	st := newStack(t, e)
	h := newHarness(t, st, "")
	_, agentMember := h.member("agent")
	expectStatus(t, h.owner.do("POST", h.path("/assignment-rules"), map[string]any{"name": "Meta leads", "strategy": "round_robin",
		"conditions": map[string]any{"source_types": []string{"meta_lead_ads"}}, "members": []map[string]any{{"membership_id": agentMember}}}), 201)

	fake := &fakeGraph{leads: map[string]map[string]any{
		"lead-1": metaLead("lead-1", "Brian Kamau", "0711 222 333"),
		"lead-2": metaLead("lead-2", "Faith Njeri", "0711 444 555"),
	}}
	graph := httptest.NewServer(fake.handler(t))
	t.Cleanup(graph.Close)
	st.app.Meta.Graph.BaseURL = graph.URL + "/v26.0"
	st.app.Meta.Graph.DialogURL = graph.URL + "/dialog"

	// Connect: state is single use and bound to the user.
	r := h.owner.do("POST", h.path("/integrations/meta/connect"), nil)
	expectStatus(t, r, 200)
	authURL, _ := url.Parse(r.data()["authorize_url"].(string))
	state := authURL.Query().Get("state")
	if authURL.Query().Get("redirect_uri") != webOrigin+"/api/v1/integrations/meta/callback" || state == "" {
		t.Fatalf("authorize url: %s", authURL)
	}
	stranger := newHarness(t, st, "")
	r = stranger.owner.do("GET", "/v1/integrations/meta/callback?code=abc&state="+url.QueryEscape(state), nil)
	if r.Status != 302 || !strings.Contains(r.Header.Get("Location"), "meta=error") {
		t.Fatalf("another user's callback: %d %v", r.Status, r.Header)
	}
	r = h.owner.do("GET", "/v1/integrations/meta/callback?code=abc&state="+url.QueryEscape(state), nil)
	if r.Status != 302 || !strings.HasSuffix(r.Header.Get("Location"), "/settings/integrations?meta=connected") {
		t.Fatalf("callback: %d %v", r.Status, r.Header)
	}
	r = h.owner.do("GET", "/v1/integrations/meta/callback?code=abc&state="+url.QueryEscape(state), nil)
	if !strings.Contains(r.Header.Get("Location"), "reason=expired") {
		t.Fatalf("state reused: %v", r.Header)
	}
	r = h.owner.do("GET", h.path("/integrations"), nil)
	if len(r.list()) != 1 || strings.Contains(string(r.Raw), "token") {
		t.Fatalf("integrations: %s", r.Raw)
	}
	r = h.owner.do("GET", h.path("/integrations/meta"), nil)
	page := r.data()["pages"].([]any)[0].(map[string]any)
	if page["subscribed"] != true || len(page["forms"].([]any)) != 1 {
		t.Fatalf("pages: %s", r.Raw)
	}

	// Webhook handshake and signature.
	r = newClient(t, st.srv).do("GET", "/v1/webhooks/meta?hub.mode=subscribe&hub.verify_token="+testMetaVerify+"&hub.challenge=4242", nil)
	if r.Status != 200 || string(r.Raw) != "4242" {
		t.Fatalf("challenge: %d %s", r.Status, r.Raw)
	}
	expectStatus(t, newClient(t, st.srv).do("GET", "/v1/webhooks/meta?hub.mode=subscribe&hub.verify_token=wrong&hub.challenge=1", nil), 404)
	payload := `{"object":"page","entry":[{"id":"page-1","time":1,"changes":[{"field":"leadgen","value":{"leadgen_id":"lead-1","page_id":"page-1","form_id":"form-1"}}]}]}`
	raw := func(body string, headers ...string) int {
		req, _ := http.NewRequest("POST", st.srv.URL+"/v1/webhooks/meta", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		for i := 0; i+1 < len(headers); i += 2 {
			if headers[i+1] != "" {
				req.Header.Set(headers[i], headers[i+1])
			}
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	if code := raw(payload, "X-Hub-Signature-256", "sha256=00"); code != 401 {
		t.Fatalf("bad signature accepted: %d", code)
	}
	var stored int
	_ = e.migrator.QueryRow(testContext(t), "SELECT count(*) FROM webhook_inbox").Scan(&stored)
	if stored != 0 {
		t.Fatalf("unverified webhook stored")
	}
	if code := raw(payload, signedWebhook(payload)...); code != 200 {
		t.Fatalf("webhook: %d", code)
	}
	// T003: a redelivery and a second payload naming the same lead.
	raw(payload, signedWebhook(payload)...)
	other := strings.Replace(payload, `"time":1`, `"time":2`, 1)
	raw(other, signedWebhook(other)...)

	var leads []map[string]any
	waitFor(t, "the Meta lead", func() bool {
		leads = h.leads(h.owner, "source_type=meta_lead_ads")
		return len(leads) == 1
	})
	// The redelivery was stored once; both distinct payloads get processed.
	waitFor(t, "the webhooks to be processed", func() bool {
		var total, done int
		_ = e.migrator.QueryRow(testContext(t), "SELECT count(*), count(*) FILTER (WHERE status = 'processed') FROM webhook_inbox").Scan(&total, &done)
		if total != 2 {
			t.Fatalf("E12: %d inbox rows for 2 distinct payloads", total)
		}
		return done == 2
	})
	if n := len(h.leads(h.owner, "source_type=meta_lead_ads")); n != 1 {
		t.Fatalf("T003: %d leads from one submission", n)
	}
	l := h.owner.do("GET", h.path("/leads/"+leads[0]["id"].(string)), nil).data()
	attr := l["attribution"].(map[string]any)
	if l["owner_membership_id"] != agentMember || attr["campaign_name"] != "Kiambu rentals" || attr["form_name"] != "Viewing request" ||
		l["title"] != "Facebook lead: Viewing request" || !strings.Contains(fmt.Sprint(l["requirements"]), "Monthly budget: KES 40,000") {
		t.Fatalf("lead: %v", l)
	}

	// T011: lead-2's webhook never came; reconciliation finds it.
	fake.mu.Lock()
	fake.formLeads = []string{"lead-1", "lead-2"}
	fake.mu.Unlock()
	created, err := st.app.Meta.Reconcile(context.Background(), uuid.MustParse(h.orgID))
	if err != nil || created != 1 {
		t.Fatalf("T011: created %d, %v", created, err)
	}
	if n := len(h.leads(h.owner, "source_type=meta_lead_ads")); n != 2 {
		t.Fatalf("T011: %d leads after reconciliation", n)
	}

	// Revoked access: the integration asks to be reconnected and admins hear about it.
	fake.mu.Lock()
	fake.revoked = true
	fake.mu.Unlock()
	if _, err := st.app.Meta.Reconcile(context.Background(), uuid.MustParse(h.orgID)); err == nil {
		t.Fatal("reconcile with a revoked token succeeded")
	}
	r = h.owner.do("GET", h.path("/integrations"), nil)
	if r.list()[0].(map[string]any)["status"] != "reauthorization_required" {
		t.Fatalf("status: %s", r.Raw)
	}
	if r = h.owner.do("GET", h.path("/notifications"), nil); !strings.Contains(string(r.Raw), "needs attention") {
		t.Fatalf("no reconnect notice: %s", r.Raw)
	}

	// Disconnect removes routing: later webhooks for the page create nothing.
	id := h.owner.do("GET", h.path("/integrations"), nil).list()[0].(map[string]any)["id"].(string)
	expectStatus(t, h.owner.do("POST", h.path("/integrations/"+id+"/disconnect"), nil), 204)
	var routes int
	_ = e.migrator.QueryRow(testContext(t), "SELECT count(*) FROM integration_route_orgs('meta_lead_ads', 'page-1')").Scan(&routes)
	if routes != 0 {
		t.Fatalf("routes left after disconnect: %d", routes)
	}
}

// T003 under concurrency: two workers ingest the same provider submission at
// once. Exactly one lead, one reference and one lead.created event remain.
func TestIngestConcurrent(t *testing.T) {
	e := setup(t)
	st := newStack(t, e)
	h := newHarness(t, st, "")
	orgID := uuid.MustParse(h.orgID)
	in := lead.IngestInput{Provider: "meta_lead_ads", ExternalID: "lead-race-1", Title: "Race", SourceType: "meta_lead_ads",
		Fields: []lead.IntakeField{{Key: "full_name", Value: "Wanjiru Kamau", Target: lead.FieldFullName}, {Key: "phone", Value: "0733 000 111", Target: lead.FieldPhone}}}
	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx := context.Background()
			errs[i] = database.InTenantTx(ctx, e.app, orgID, func(tx pgx.Tx) error {
				_, err := st.app.Leads.IngestTx(ctx, tx, orgID, in)
				return err
			})
		}()
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil && !errors.Is(err, lead.ErrIngestRace) {
			t.Fatal(err)
		}
	}
	var leads, refs, events, contacts int
	ctx := testContext(t)
	if err := database.InTenantTx(ctx, e.migrator, orgID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM leads), (SELECT count(*) FROM lead_external_refs),
			(SELECT count(*) FROM outbox_events WHERE event_type = 'lead.created'), (SELECT count(*) FROM contacts)`).Scan(&leads, &refs, &events, &contacts)
	}); err != nil {
		t.Fatal(err)
	}
	if leads != 1 || refs != 1 || events != 1 || contacts != 1 {
		t.Fatalf("T003: %d leads, %d refs, %d lead.created events, %d contacts", leads, refs, events, contacts)
	}
}
