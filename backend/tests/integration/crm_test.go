package integration

import (
	"bytes"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Okemwag/rominopage/backend/internal/platform/ids"
)

// harness bundles a stack with an owner and an organization.
type harness struct {
	t      *testing.T
	st     *stack
	owner  *client
	email  string
	orgID  string
	prefix string
}

func newHarness(t *testing.T, st *stack, industry string) *harness {
	t.Helper()
	h := &harness{t: t, st: st, owner: newClient(t, st.srv), email: uniqueEmail("owner")}
	expectStatus(t, h.owner.do("POST", "/v1/auth/register", map[string]any{"email": h.email, "password": "correct horse battery", "full_name": "Owner"}), 201)
	body := map[string]any{"name": "Org " + ids.New().String()[30:]}
	if industry != "" {
		body["industry"] = industry
	}
	r := h.owner.do("POST", "/v1/organizations", body)
	expectStatus(t, r, 201)
	h.orgID = r.data()["id"].(string)
	h.prefix = "/v1/organizations/" + h.orgID
	return h
}

func (h *harness) path(p string) string { return h.prefix + p }

// member invites a user with roleKey, registers them and accepts.
func (h *harness) member(roleKey string) (*client, string) {
	h.t.Helper()
	email := uniqueEmail(roleKey)
	after := len(h.st.mailer.sent)
	expectStatus(h.t, h.owner.do("POST", h.path("/invitations"), map[string]any{"email": email, "role_key": roleKey}), 201)
	token, _ := h.st.mailer.waitFor(h.t, email, reToken, after)
	token, _ = url.QueryUnescape(token)
	c := newClient(h.t, h.st.srv)
	expectStatus(h.t, c.do("POST", "/v1/auth/register", map[string]any{"email": email, "password": "correct horse battery", "full_name": roleKey + " person"}), 201)
	r := c.do("POST", "/v1/invitations/"+token+"/accept", nil)
	expectStatus(h.t, r, 200)
	return c, r.data()["membership_id"].(string)
}

func TestIdentityEmailFlows(t *testing.T) {
	e := setup(t)
	st := newStack(t, e)

	t.Run("AUTH-003 email verification link", func(t *testing.T) {
		c, email := newClient(t, st.srv), uniqueEmail("verify")
		after := len(st.mailer.sent)
		expectStatus(t, c.do("POST", "/v1/auth/register", map[string]any{"email": email, "password": "correct horse battery", "full_name": "V"}), 201)
		token, _ := st.mailer.waitFor(t, email, reToken, after)
		token, _ = url.QueryUnescape(token)
		expectStatus(t, newClient(t, st.srv).do("POST", "/v1/auth/verify-email", map[string]any{"token": token}), 204)
		if c.do("GET", "/v1/me", nil).data()["email_verified_at"] == nil {
			t.Fatal("email not verified")
		}
		r := newClient(t, st.srv).do("POST", "/v1/auth/verify-email", map[string]any{"token": token})
		expectStatus(t, r, 422) // single use
	})

	t.Run("AUTH-004 password reset revokes sessions", func(t *testing.T) {
		c, email := newClient(t, st.srv), uniqueEmail("reset")
		expectStatus(t, c.do("POST", "/v1/auth/register", map[string]any{"email": email, "password": "correct horse battery", "full_name": "R"}), 201)
		after := len(st.mailer.sent)
		anon := newClient(t, st.srv)
		expectStatus(t, anon.do("POST", "/v1/auth/forgot-password", map[string]any{"email": email}), 202)
		expectStatus(t, anon.do("POST", "/v1/auth/forgot-password", map[string]any{"email": uniqueEmail("nobody")}), 202)
		token, _ := st.mailer.waitFor(t, email, regexp.MustCompile(`reset-password\?token=([A-Za-z0-9_\-%]+)`), after)
		token, _ = url.QueryUnescape(token)
		expectStatus(t, anon.do("POST", "/v1/auth/reset-password", map[string]any{"token": token, "password": "brand new password"}), 204)
		expectStatus(t, c.do("GET", "/v1/me", nil), 401)
		expectStatus(t, anon.do("POST", "/v1/auth/login", map[string]any{"email": email, "password": "correct horse battery"}), 401)
		expectStatus(t, anon.do("POST", "/v1/auth/login", map[string]any{"email": email, "password": "brand new password"}), 200)
	})

	t.Run("AUTH-005/012 email OTP two-step and recovery codes", func(t *testing.T) {
		c, email := newClient(t, st.srv), uniqueEmail("mfa")
		after := len(st.mailer.sent)
		expectStatus(t, c.do("POST", "/v1/auth/register", map[string]any{"email": email, "password": "correct horse battery", "full_name": "M"}), 201)
		expectStatus(t, c.do("POST", "/v1/auth/mfa/setup", nil), 403) // email not verified yet
		token, after := st.mailer.waitFor(t, email, reToken, after)
		token, _ = url.QueryUnescape(token)
		expectStatus(t, c.do("POST", "/v1/auth/verify-email", map[string]any{"token": token}), 204)

		expectStatus(t, c.do("POST", "/v1/auth/mfa/setup", nil), 202)
		code, after := st.mailer.waitFor(t, email, reCode, after)
		expectStatus(t, c.do("POST", "/v1/auth/mfa/setup/confirm", map[string]any{"code": "000000x"}), 422)
		r := c.do("POST", "/v1/auth/mfa/setup/confirm", map[string]any{"code": code})
		expectStatus(t, r, 200)
		recovery := r.data()["recovery_codes"].([]any)
		if len(recovery) != 10 {
			t.Fatalf("recovery codes: %s", r.Raw)
		}

		login := newClient(t, st.srv)
		r = login.do("POST", "/v1/auth/login", map[string]any{"email": email, "password": "correct horse battery"})
		expectStatus(t, r, 200)
		challenge, _ := r.data()["challenge_token"].(string)
		if r.data()["mfa_required"] != true || challenge == "" || r.Header.Get("Set-Cookie") != "" {
			t.Fatalf("expected MFA challenge without cookie: %s", r.Raw)
		}
		code, _ = st.mailer.waitFor(t, email, reCode, after)
		expectStatus(t, login.do("POST", "/v1/auth/mfa/verify", map[string]any{"challenge_token": challenge, "code": "123"}), 422)
		expectStatus(t, login.do("POST", "/v1/auth/mfa/verify", map[string]any{"challenge_token": challenge, "code": code}), 200)
		expectStatus(t, login.do("GET", "/v1/me", nil), 200)

		// A recovery code works once.
		second := newClient(t, st.srv)
		r = second.do("POST", "/v1/auth/login", map[string]any{"email": email, "password": "correct horse battery"})
		ch := r.data()["challenge_token"].(string)
		expectStatus(t, second.do("POST", "/v1/auth/mfa/verify", map[string]any{"challenge_token": ch, "recovery_code": recovery[0]}), 200)
		third := newClient(t, st.srv)
		r = third.do("POST", "/v1/auth/login", map[string]any{"email": email, "password": "correct horse battery"})
		ch = r.data()["challenge_token"].(string)
		expectStatus(t, third.do("POST", "/v1/auth/mfa/verify", map[string]any{"challenge_token": ch, "recovery_code": recovery[0]}), 422)
	})
}

func TestTeamAndMembers(t *testing.T) {
	e := setup(t)
	st := newStack(t, e)
	h := newHarness(t, st, "")

	agent, agentMembership := h.member("agent")
	r := agent.do("GET", h.path("/"), nil)
	if r.data()["role"] != "agent" {
		t.Fatalf("agent principal: %s", r.Raw)
	}
	// Agents cannot invite (member.manage).
	expectStatus(t, agent.do("POST", h.path("/invitations"), map[string]any{"email": uniqueEmail("x"), "role_key": "agent"}), 403)

	// Wrong account cannot accept someone else's invitation.
	invitee := uniqueEmail("invitee")
	after := len(st.mailer.sent)
	expectStatus(t, h.owner.do("POST", h.path("/invitations"), map[string]any{"email": invitee, "role_key": "viewer"}), 201)
	token, _ := st.mailer.waitFor(t, invitee, reToken, after)
	token, _ = url.QueryUnescape(token)
	r = newClient(t, st.srv).do("GET", "/v1/invitations/"+token, nil)
	if r.data()["email"] != invitee {
		t.Fatalf("preview: %s", r.Raw)
	}
	expectStatus(t, agent.do("POST", "/v1/invitations/"+token+"/accept", nil), 403)

	// Teams: create, add the agent.
	r = h.owner.do("POST", h.path("/teams"), map[string]any{"name": "Nairobi"})
	expectStatus(t, r, 201)
	teamID := r.data()["id"].(string)
	expectStatus(t, h.owner.do("POST", h.path("/teams/"+teamID+"/members"), map[string]any{"membership_id": agentMembership}), 204)
	if r = h.owner.do("GET", h.path("/teams/"+teamID), nil); len(r.data()["members"].([]any)) != 1 {
		t.Fatalf("team: %s", r.Raw)
	}

	// Last owner cannot be demoted; T021 suspension takes effect immediately.
	r = h.owner.do("GET", h.path("/members?limit=10"), nil)
	var ownerMembership string
	var agentVersion float64
	for _, m := range r.list() {
		mm := m.(map[string]any)
		if mm["role_key"] == "owner" {
			ownerMembership = mm["id"].(string)
		}
		if mm["id"] == agentMembership {
			agentVersion = mm["version"].(float64)
		}
	}
	expectStatus(t, h.owner.do("PATCH", h.path("/members/"+ownerMembership), map[string]any{"expected_version": 1, "role_key": "admin"}), 409)
	expectStatus(t, h.owner.do("PATCH", h.path("/members/"+agentMembership), map[string]any{"expected_version": agentVersion, "status": "suspended"}), 200)
	expectStatus(t, agent.do("GET", h.path("/"), nil), 404)

	// Audit log is readable by the owner and records the suspension.
	r = h.owner.do("GET", h.path("/audit-logs?action=member.updated"), nil)
	expectStatus(t, r, 200)
	if len(r.list()) == 0 {
		t.Fatalf("audit: %s", r.Raw)
	}
}

func TestContacts(t *testing.T) {
	e := setup(t)
	st := newStack(t, e)
	h := newHarness(t, st, "")
	agent, _ := h.member("agent")

	r := h.owner.do("POST", h.path("/contacts"), map[string]any{"first_name": "Amina", "last_name": "Hassan", "phones": []string{"0712 345 678"}, "emails": []string{"Amina@Example.com"}})
	expectStatus(t, r, 201)
	amina := r.data()
	if amina["primary_phone"] != "+254712345678" || amina["primary_email"] != "amina@example.com" {
		t.Fatalf("normalization: %s", r.Raw)
	}
	aminaID := amina["id"].(string)

	// Exact identity match is a conflict unless allowed (CON-006).
	r = h.owner.do("POST", h.path("/contacts"), map[string]any{"first_name": "Someone", "phones": []string{"+254712345678"}})
	if r.Status != 409 || !strings.Contains(string(r.Raw), aminaID) {
		t.Fatalf("duplicate: %s", r.Raw)
	}
	r = h.owner.do("POST", h.path("/contacts"), map[string]any{"first_name": "Amina H", "phones": []string{"0712345678"}, "allow_duplicate": true})
	expectStatus(t, r, 201)
	dupID := r.data()["id"].(string)

	// Record scope: an agent sees only their own contacts.
	expectStatus(t, agent.do("GET", h.path("/contacts/"+aminaID), nil), 404)
	r = agent.do("POST", h.path("/contacts"), map[string]any{"first_name": "Otieno", "phones": []string{"0722000111"}})
	expectStatus(t, r, 201)
	if r = agent.do("GET", h.path("/contacts"), nil); len(r.list()) != 1 {
		t.Fatalf("agent list: %s", r.Raw)
	}
	if r = h.owner.do("GET", h.path("/contacts?q=0712"), nil); len(r.list()) != 2 {
		t.Fatalf("phone search: %s", r.Raw)
	}

	// Duplicates endpoint finds the shared phone.
	if r = h.owner.do("GET", h.path("/contacts/"+aminaID+"/duplicates"), nil); len(r.list()) == 0 {
		t.Fatalf("duplicates: %s", r.Raw)
	}

	// CON-007 merge, raced in both directions: exactly one wins.
	results := make([]int, 2)
	var wg sync.WaitGroup
	for i, pair := range [][2]string{{aminaID, dupID}, {dupID, aminaID}} {
		wg.Add(1)
		go func(i int, s, m string) {
			defer wg.Done()
			results[i] = h.owner.do("POST", h.path("/contacts/merge"), map[string]any{"surviving_contact_id": s, "merged_contact_id": m}).Status
		}(i, pair[0], pair[1])
	}
	wg.Wait()
	if !((results[0] == 200 && results[1] == 409) || (results[0] == 409 && results[1] == 200)) {
		t.Fatalf("concurrent merges: %v", results)
	}

	// Email verification by code (Resend OTP).
	r = h.owner.do("POST", h.path("/contacts"), map[string]any{"first_name": "Wanjiku", "emails": []string{uniqueEmail("wanjiku")}})
	expectStatus(t, r, 201)
	wid := r.data()["id"].(string)
	ident := r.data()["identities"].([]any)[0].(map[string]any)
	after := len(st.mailer.sent)
	expectStatus(t, h.owner.do("POST", h.path(fmt.Sprintf("/contacts/%s/identities/%s/verification", wid, ident["id"])), nil), 202)
	code, _ := st.mailer.waitFor(t, ident["value"].(string), reCode, after)
	r = h.owner.do("POST", h.path(fmt.Sprintf("/contacts/%s/identities/%s/verification/confirm", wid, ident["id"])), map[string]any{"code": code})
	expectStatus(t, r, 200)
	if r.data()["identities"].([]any)[0].(map[string]any)["verified_at"] == nil {
		t.Fatalf("not verified: %s", r.Raw)
	}

	// Idempotency-Key replays the first response.
	body := map[string]any{"first_name": "Idem", "phones": []string{"0733111222"}}
	r1 := h.owner.do("POST", h.path("/contacts"), body, "Idempotency-Key", "key-contact-0001")
	r2 := h.owner.do("POST", h.path("/contacts"), body, "Idempotency-Key", "key-contact-0001")
	if r1.Status != 201 || r2.Status != 201 || r2.Header.Get("Idempotent-Replayed") != "true" || r1.data()["id"] != r2.data()["id"] {
		t.Fatalf("idempotency: %s / %s", r1.Raw, r2.Raw)
	}
	expectStatus(t, h.owner.do("POST", h.path("/contacts"), map[string]any{"first_name": "Other"}, "Idempotency-Key", "key-contact-0001"), 422)

	// Another tenant cannot reach this contact through its own organization.
	other := newHarness(t, st, "")
	expectStatus(t, other.owner.do("GET", other.path("/contacts/"+wid), nil), 404)
}

func TestLeadsAndDeals(t *testing.T) {
	e := setup(t)
	st := newStack(t, e)
	h := newHarness(t, st, "property_management")

	// Industry seeding: landlord pipeline and property-management qualification.
	r := h.owner.do("GET", h.path("/pipelines"), nil)
	if r.list()[0].(map[string]any)["name"] != "Landlord acquisition" {
		t.Fatalf("pipeline seed: %s", r.Raw)
	}
	r = h.owner.do("GET", h.path("/lead-qualification"), nil)
	if r.data()["framework"] != "property_management" {
		t.Fatalf("qualification seed: %s", r.Raw)
	}

	// T004: inline contact resolves to the existing contact.
	r = h.owner.do("POST", h.path("/contacts"), map[string]any{"first_name": "James", "phones": []string{"0711000222"}})
	expectStatus(t, r, 201)
	jamesID := r.data()["id"].(string)
	r = h.owner.do("POST", h.path("/leads"), map[string]any{"title": "Property management inquiry", "contact": map[string]any{"first_name": "James M", "phones": []string{"+254711000222"}}, "budget_minor": "2500000"})
	expectStatus(t, r, 201)
	if r.data()["contact_created"] != false || r.data()["lead"].(map[string]any)["contact_id"] != jamesID {
		t.Fatalf("T004: %s", r.Raw)
	}
	lead := r.data()["lead"].(map[string]any)
	leadID := lead["id"].(string)
	if lead["status"] != "assigned" || lead["budget_minor"] != "2500000" {
		t.Fatalf("lead defaults: %s", r.Raw)
	}

	// T005: a number shared by two contacts needs resolution.
	expectStatus(t, h.owner.do("POST", h.path("/contacts"), map[string]any{"first_name": "Shared", "phones": []string{"0711000222"}, "allow_duplicate": true}), 201)
	r = h.owner.do("POST", h.path("/leads"), map[string]any{"title": "x", "contact": map[string]any{"first_name": "?", "phones": []string{"0711000222"}}})
	expectStatus(t, r, 409)

	// Conversion requires qualification.
	expectStatus(t, h.owner.do("POST", h.path("/leads/"+leadID+"/convert"), map[string]any{}), 422)
	r = h.owner.do("POST", h.path("/leads/"+leadID+"/qualify"), map[string]any{"mark_qualified": true, "qualification_data": map[string]any{
		"property_location": "Kiambu", "rental_units": 24, "average_rent": 25000, "decision_maker": true, "challenges": "spreadsheets", "implementation_date": "2027-01-15"}})
	expectStatus(t, r, 200)
	if r.data()["status"] != "qualified" || r.data()["temperature"] != "hot" {
		t.Fatalf("qualify: %s", r.Raw)
	}

	// T007: five concurrent conversions yield one deal.
	dealIDs := make([]string, 5)
	statuses := make([]int, 5)
	var wg sync.WaitGroup
	for i := range 5 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			r := h.owner.do("POST", h.path("/leads/"+leadID+"/convert"), map[string]any{})
			statuses[i] = r.Status
			if d, ok := r.data()["deal"].(map[string]any); ok {
				dealIDs[i] = d["id"].(string)
			}
		}(i)
	}
	wg.Wait()
	created := 0
	for i := range 5 {
		if statuses[i] == 201 {
			created++
		}
		if dealIDs[i] == "" || dealIDs[i] != dealIDs[0] {
			t.Fatalf("T007: statuses %v ids %v", statuses, dealIDs)
		}
	}
	if created != 1 {
		t.Fatalf("T007: %d creations", created)
	}
	r = h.owner.do("GET", h.path("/deals/"+dealIDs[0]), nil)
	d := r.data()
	if d["value_minor"] != "2500000" || d["lead_id"] != leadID || d["stage_name"] != "New inquiry" {
		t.Fatalf("deal: %s", r.Raw)
	}

	// T008: stale expected_version on a move.
	board := h.owner.do("GET", h.path("/pipelines/"+d["pipeline_id"].(string)+"/board"), nil).data()
	cols := board["columns"].([]any)
	stage := func(i int) string { return cols[i].(map[string]any)["stage"].(map[string]any)["id"].(string) }
	expectStatus(t, h.owner.do("POST", h.path("/deals/"+dealIDs[0]+"/move"), map[string]any{"target_stage_id": stage(2), "expected_version": 1}), 200)
	r = h.owner.do("POST", h.path("/deals/"+dealIDs[0]+"/move"), map[string]any{"target_stage_id": stage(3), "expected_version": 1})
	if r.Status != 409 || r.code() != "VERSION_CONFLICT" {
		t.Fatalf("T008: %s", r.Raw)
	}
	// Lost needs a reason; won makes the contact a customer.
	expectStatus(t, h.owner.do("POST", h.path("/deals/"+dealIDs[0]+"/lost"), map[string]any{"expected_version": 2}), 422)
	expectStatus(t, h.owner.do("POST", h.path("/deals/"+dealIDs[0]+"/won"), map[string]any{"expected_version": 2, "reason": "Saves time"}), 200)
	if r = h.owner.do("GET", h.path("/contacts/"+jamesID), nil); r.data()["lifecycle_status"] != "customer" {
		t.Fatalf("lifecycle: %s", r.Raw)
	}

	// Forecast excludes closed deals.
	r = h.owner.do("POST", h.path("/deals"), map[string]any{"title": "Second", "contact_id": jamesID, "value_minor": "1000000"})
	expectStatus(t, r, 201)
	r = h.owner.do("GET", h.path("/deals/forecast"), nil)
	f := r.list()[0].(map[string]any)
	if f["value_minor"] != "1000000" || f["weighted_minor"] != "100000" {
		t.Fatalf("forecast: %s", r.Raw)
	}
}

func TestTasksAndImports(t *testing.T) {
	e := setup(t)
	st := newStack(t, e)
	h := newHarness(t, st, "")

	r := h.owner.do("POST", h.path("/leads"), map[string]any{"title": "Solar", "contact": map[string]any{"first_name": "Amani", "phones": []string{"0700111333"}}})
	expectStatus(t, r, 201)
	leadID := r.data()["lead"].(map[string]any)["id"].(string)

	// Completing an outreach task marks the lead contacted; recurrence yields one successor.
	due := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	r = h.owner.do("POST", h.path("/tasks"), map[string]any{"title": "Call Amani", "task_type": "call", "lead_id": leadID, "due_at": due,
		"recurrence": map[string]any{"frequency": "weekly"}})
	expectStatus(t, r, 201)
	taskID := r.data()["id"].(string)
	expectStatus(t, h.owner.do("POST", h.path("/tasks/"+taskID+"/complete"), nil), 200)
	expectStatus(t, h.owner.do("POST", h.path("/tasks/"+taskID+"/complete"), nil), 200)
	if r = h.owner.do("GET", h.path("/tasks?lead_id="+leadID), nil); len(r.list()) != 2 {
		t.Fatalf("recurrence: %s", r.Raw)
	}
	if r = h.owner.do("GET", h.path("/leads/"+leadID), nil); r.data()["status"] != "contacted" || r.data()["first_response_at"] == nil {
		t.Fatalf("outreach: %s", r.Raw)
	}

	// CSV import: one new, one duplicate (skipped), one invalid.
	csv := "Name,Phone,Email,Company\nBrian Kip,0711999000,brian@example.com,Kip Ltd\nAmani again,0700111333,,\nBad,12,,\n"
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fw, _ := w.CreateFormFile("file", "contacts.csv")
	fw.Write([]byte(csv))
	w.WriteField("entity_type", "contact")
	w.WriteField("mapping", `{"Name":"display_name","Phone":"phone","Email":"email","Company":"company"}`)
	w.WriteField("duplicate_strategy", "skip")
	w.Close()
	req, _ := http.NewRequest("POST", st.srv.URL+h.path("/imports"), &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Origin", webOrigin)
	res, err := h.owner.http.Do(req)
	if err != nil || res.StatusCode != 202 {
		t.Fatalf("import start: %v %v", err, res)
	}
	var imp response
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		imp = h.owner.do("GET", h.path("/imports"), nil)
		if s := imp.list()[0].(map[string]any)["status"]; s == "completed" || s == "failed" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	got := imp.list()[0].(map[string]any)
	if got["status"] != "completed" || got["created_rows"].(float64) != 1 || got["skipped_rows"].(float64) != 1 || got["failed_rows"].(float64) != 1 {
		t.Fatalf("import result: %s", imp.Raw)
	}
	if r = h.owner.do("GET", h.path("/companies?q=Kip"), nil); len(r.list()) != 1 {
		t.Fatalf("import company: %s", r.Raw)
	}
}
