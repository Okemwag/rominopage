package authorization

import "testing"

func TestSystemRoles(t *testing.T) {
	known := map[string]bool{}
	for _, c := range AllPermissions() {
		known[c] = true
	}
	roles := map[string]SystemRole{}
	for _, r := range SystemRoles() {
		roles[r.Key] = r
		for code, scope := range r.Grants {
			if !known[code] {
				t.Errorf("role %s grants unknown permission %s", r.Key, code)
			}
			if scope != ScopeOwn && scope != ScopeTeam && scope != ScopeAll {
				t.Errorf("role %s: bad scope %q", r.Key, scope)
			}
		}
	}
	if len(roles[RoleOwner].Grants) != len(known) {
		t.Error("owner must hold every permission")
	}
	// B§5.9 spot checks.
	for _, c := range []struct {
		role, perm string
		want       bool
		scope      Scope
	}{
		{RoleAdmin, BillingManage, false, ""},
		{RoleAdmin, IntegrationManage, true, ScopeAll},
		{RoleManager, LeadAssign, true, ScopeTeam},
		{RoleAgent, LeadAssign, false, ""},
		{RoleAgent, LeadRead, true, ScopeOwn},
		{RoleFinance, ReportFinancial, true, ScopeAll},
		{RoleFinance, LeadCreate, false, ""},
		{RoleViewer, ContactUpdate, false, ""},
	} {
		got, ok := roles[c.role].Grants[c.perm]
		if ok != c.want || got != c.scope {
			t.Errorf("%s %s: got (%q, %v), want (%q, %v)", c.role, c.perm, got, ok, c.scope, c.want)
		}
	}
}

func TestPrincipal(t *testing.T) {
	p := NewPrincipal([16]byte{1}, [16]byte{2}, [16]byte{3}, RoleAgent, map[string]Scope{LeadRead: ScopeOwn})
	if !p.Can(LeadRead) || p.Can(LeadAssign) || p.Require(LeadAssign) != ErrForbidden {
		t.Fatal("unexpected permission checks")
	}
	if s, _ := p.ScopeOf(LeadRead); s != ScopeOwn {
		t.Fatalf("scope = %s", s)
	}
}
