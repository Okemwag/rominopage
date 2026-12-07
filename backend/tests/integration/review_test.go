package integration

import (
	"strings"
	"testing"
)

// TestAgentConvertsAssignedLead: an agent with own-scope contact access can
// work and convert a lead assigned to them even though a colleague owns the
// contact (B§7.1), and replaying the conversion returns the same deal.
func TestAgentConvertsAssignedLead(t *testing.T) {
	e := setup(t)
	st := newStack(t, e)
	h := newHarness(t, st, "property_management")
	agent, agentMembership := h.member("agent")

	r := h.owner.do("POST", h.path("/contacts"), map[string]any{"first_name": "Wanjiru", "phones": []string{"0722000111"}})
	expectStatus(t, r, 201)
	contactID := r.data()["id"].(string)
	r = h.owner.do("POST", h.path("/leads"), map[string]any{"title": "Estate inquiry", "contact_id": contactID})
	expectStatus(t, r, 201)
	leadID := r.data()["lead"].(map[string]any)["id"].(string)

	// Before assignment the agent sees neither the lead nor the contact.
	expectStatus(t, agent.do("GET", h.path("/contacts/"+contactID), nil), 404)
	expectStatus(t, h.owner.do("POST", h.path("/leads/"+leadID+"/assign"), map[string]any{"owner_membership_id": agentMembership}), 200)
	// Seeing the lead grants read access to its contact.
	expectStatus(t, agent.do("GET", h.path("/contacts/"+contactID), nil), 200)

	expectStatus(t, agent.do("POST", h.path("/leads/"+leadID+"/qualify"), map[string]any{"mark_qualified": true, "qualification_data": map[string]any{
		"property_location": "Kiambu", "rental_units": 12, "average_rent": 20000, "decision_maker": true, "challenges": "manual rent", "implementation_date": "2027-02-01"}}), 200)
	r = agent.do("POST", h.path("/leads/"+leadID+"/convert"), map[string]any{})
	expectStatus(t, r, 201)
	dealID := r.data()["deal"].(map[string]any)["id"].(string)
	r = agent.do("POST", h.path("/leads/"+leadID+"/convert"), map[string]any{})
	expectStatus(t, r, 200)
	if r.data()["deal"].(map[string]any)["id"] != dealID {
		t.Fatalf("replay returned another deal: %s", r.Raw)
	}
}

// TestDuplicateConflictHidesOutOfScopeContacts: a 409 never names a contact
// the caller can't read (SPEC §6).
func TestDuplicateConflictHidesOutOfScopeContacts(t *testing.T) {
	e := setup(t)
	st := newStack(t, e)
	h := newHarness(t, st, "")
	agent, _ := h.member("agent")

	r := h.owner.do("POST", h.path("/contacts"), map[string]any{"first_name": "Private", "last_name": "Person", "phones": []string{"0733000444"}})
	expectStatus(t, r, 201)
	hiddenID := r.data()["id"].(string)

	r = agent.do("POST", h.path("/contacts"), map[string]any{"first_name": "Mine", "phones": []string{"+254733000444"}})
	expectStatus(t, r, 409)
	if strings.Contains(string(r.Raw), hiddenID) || strings.Contains(string(r.Raw), "Private") {
		t.Fatalf("conflict disclosed an out-of-scope contact: %s", r.Raw)
	}
	r = agent.do("POST", h.path("/contacts/match"), map[string]any{"phones": []string{"0733000444"}})
	if strings.Contains(string(r.Raw), hiddenID) {
		t.Fatalf("matches disclosed an out-of-scope contact: %s", r.Raw)
	}
}

// TestNoRoleEscalation: member.manage and role.manage can't hand out more
// than the actor holds, by permission or by scope.
func TestNoRoleEscalation(t *testing.T) {
	e := setup(t)
	st := newStack(t, e)
	h := newHarness(t, st, "")

	r := h.owner.do("POST", h.path("/roles"), map[string]any{"key": "people_admin", "name": "People admin",
		"grants": map[string]any{"member.read": "all", "member.manage": "all", "role.manage": "all", "lead.read": "own"}})
	expectStatus(t, r, 201)
	admin, _ := h.member("people_admin")

	// Inviting into a stronger role (agent holds contact.* etc.) is refused.
	expectStatus(t, admin.do("POST", h.path("/invitations"), map[string]any{"email": uniqueEmail("x"), "role_key": "agent"}), 403)
	// Their own role is fine.
	expectStatus(t, admin.do("POST", h.path("/invitations"), map[string]any{"email": uniqueEmail("y"), "role_key": "people_admin"}), 201)
	// A wider scope than their own is refused, the same scope is allowed.
	expectStatus(t, admin.do("POST", h.path("/roles"), map[string]any{"key": "wide_reader", "name": "Wide reader", "grants": map[string]any{"lead.read": "all"}}), 403)
	expectStatus(t, admin.do("POST", h.path("/roles"), map[string]any{"key": "own_reader", "name": "Own reader", "grants": map[string]any{"lead.read": "own"}}), 201)
}
