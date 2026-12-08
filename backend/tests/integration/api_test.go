package integration

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/Okemwag/rominopage/backend/internal/authorization"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/ids"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func uniqueEmail(prefix string) string {
	return fmt.Sprintf("%s-%s@example.com", prefix, ids.New().String()[24:])
}

func TestAPI(t *testing.T) {
	e := setup(t)
	srv := apiServer(t, e)

	t.Run("T001 register, create organization, owner membership", func(t *testing.T) {
		c := newClient(t, srv)
		email := uniqueEmail("amina")
		r := c.do("POST", "/v1/auth/register", map[string]any{"email": "  " + email + " ", "password": "correct horse battery", "full_name": "Amina Hassan"})
		expectStatus(t, r, http.StatusCreated)
		user := r.data()["user"].(map[string]any)
		if user["email"] != email || r.data()["token"] != nil {
			t.Fatalf("unexpected registration body %s", r.Raw)
		}
		if cookie := r.Header.Get("Set-Cookie"); cookie == "" {
			t.Fatal("no session cookie")
		}
		expectStatus(t, c.do("GET", "/v1/me", nil), http.StatusOK)

		r = c.do("POST", "/v1/organizations", map[string]any{"name": "Kilimani Homes", "industry": "real_estate"})
		expectStatus(t, r, http.StatusCreated)
		org := r.data()
		if org["currency"] != "KES" || org["timezone"] != "Africa/Nairobi" || org["slug"] == "" {
			t.Fatalf("defaults not applied: %s", r.Raw)
		}
		orgID := org["id"].(string)

		r = c.do("GET", "/v1/me/organizations", nil)
		expectStatus(t, r, http.StatusOK)
		if len(r.list()) != 1 || r.list()[0].(map[string]any)["role_key"] != "owner" {
			t.Fatalf("membership list %s", r.Raw)
		}
		r = c.do("GET", "/v1/organizations/"+orgID, nil)
		expectStatus(t, r, http.StatusOK)
		if r.data()["role"] != "owner" || len(r.data()["permissions"].(map[string]any)) != len(authorization.AllPermissions()) {
			t.Fatalf("owner principal %s", r.Raw)
		}
		r = c.do("GET", "/v1/organizations/"+orgID+"/roles", nil)
		expectStatus(t, r, http.StatusOK)
		if len(r.list()) != len(authorization.SystemRoles()) {
			t.Fatalf("roles %s", r.Raw)
		}
		r = c.do("GET", "/v1/organizations/"+orgID+"/members?limit=1", nil)
		expectStatus(t, r, http.StatusOK)
		if meta := r.Body["meta"].(map[string]any); meta["has_more"] != false || meta["limit"].(float64) != 1 {
			t.Fatalf("members meta %s", r.Raw)
		}

		// Duplicate email.
		r = newClient(t, srv).do("POST", "/v1/auth/register", map[string]any{"email": email, "password": "correct horse battery", "full_name": "Other"})
		if r.Status != http.StatusConflict || r.code() != "CONFLICT" {
			t.Fatalf("duplicate email: %s", r.Raw)
		}
	})

	t.Run("T002 another tenant is invisible", func(t *testing.T) {
		alice, bob := newClient(t, srv), newClient(t, srv)
		expectStatus(t, alice.do("POST", "/v1/auth/register", map[string]any{"email": uniqueEmail("alice"), "password": "correct horse battery", "full_name": "Alice"}), 201)
		expectStatus(t, bob.do("POST", "/v1/auth/register", map[string]any{"email": uniqueEmail("bob"), "password": "correct horse battery", "full_name": "Bob"}), 201)
		r := alice.do("POST", "/v1/organizations", map[string]any{"name": "Alice Motors"})
		expectStatus(t, r, 201)
		aliceOrg := r.data()["id"].(string)

		for _, path := range []string{"", "/members", "/roles"} {
			r = bob.do("GET", "/v1/organizations/"+aliceOrg+path, nil)
			if r.Status != http.StatusNotFound || r.code() != "RESOURCE_NOT_FOUND" {
				t.Fatalf("bob read %q: %s", path, r.Raw)
			}
		}
		r = bob.do("PATCH", "/v1/organizations/"+aliceOrg, map[string]any{"expected_version": 1, "name": "Hijacked"})
		expectStatus(t, r, http.StatusNotFound)
		// Unknown and malformed organization IDs look the same as foreign ones.
		expectStatus(t, bob.do("GET", "/v1/organizations/"+ids.New().String(), nil), http.StatusNotFound)
		expectStatus(t, bob.do("GET", "/v1/organizations/not-a-uuid", nil), http.StatusNotFound)
		expectStatus(t, bob.do("GET", "/v1/organizations/00000000-0000-0000-0000-000000000000/contacts", nil), http.StatusNotFound)
		r = bob.do("GET", "/v1/me/organizations", nil)
		if len(r.list()) != 0 {
			t.Fatalf("bob sees organizations: %s", r.Raw)
		}
	})

	t.Run("authentication flows", func(t *testing.T) {
		c := newClient(t, srv)
		email := uniqueEmail("otieno")
		expectStatus(t, c.do("POST", "/v1/auth/register", map[string]any{"email": email, "password": "correct horse battery", "full_name": "Otieno"}), 201)
		expectStatus(t, c.do("POST", "/v1/auth/logout", nil), http.StatusNoContent)
		r := c.do("GET", "/v1/me", nil)
		if r.Status != http.StatusUnauthorized || r.code() != "UNAUTHENTICATED" {
			t.Fatalf("after logout: %s", r.Raw)
		}
		r = c.do("POST", "/v1/auth/login", map[string]any{"email": email, "password": "wrong password!!"})
		if r.Status != http.StatusUnauthorized || r.Body["detail"] != "Invalid email or password." {
			t.Fatalf("bad password: %s", r.Raw)
		}
		r = c.do("POST", "/v1/auth/login", map[string]any{"email": uniqueEmail("nobody"), "password": "correct horse battery"})
		if r.Status != http.StatusUnauthorized || r.Body["detail"] != "Invalid email or password." {
			t.Fatalf("unknown email must look identical: %s", r.Raw)
		}
		expectStatus(t, c.do("POST", "/v1/auth/login", map[string]any{"email": email, "password": "correct horse battery"}), http.StatusOK)

		// Bearer token mode for API clients.
		api := newClient(t, srv)
		r = api.do("POST", "/v1/auth/login", map[string]any{"email": email, "password": "correct horse battery"}, "X-Auth-Mode", "token")
		expectStatus(t, r, http.StatusOK)
		token, _ := r.data()["token"].(string)
		if token == "" {
			t.Fatalf("no token: %s", r.Raw)
		}
		bearer := newClient(t, srv)
		expectStatus(t, bearer.do("GET", "/v1/me", nil, "Authorization", "Bearer "+token), http.StatusOK)

		// Sessions: list, revoke others (AUTH-007/008).
		r = c.do("GET", "/v1/auth/sessions", nil)
		expectStatus(t, r, http.StatusOK)
		if len(r.list()) < 2 {
			t.Fatalf("expected several sessions: %s", r.Raw)
		}
		r = c.do("POST", "/v1/auth/sessions/revoke-others", nil)
		expectStatus(t, r, http.StatusOK)
		expectStatus(t, bearer.do("GET", "/v1/me", nil, "Authorization", "Bearer "+token), http.StatusUnauthorized)
		expectStatus(t, c.do("GET", "/v1/me", nil), http.StatusOK)

		// Validation errors use problem details with field errors.
		r = newClient(t, srv).do("POST", "/v1/auth/register", map[string]any{"email": "not-an-email", "password": "short", "full_name": "X"})
		if r.Status != http.StatusUnprocessableEntity || r.code() != "VALIDATION_ERROR" || r.Header.Get("Content-Type") != "application/problem+json" {
			t.Fatalf("validation: %s", r.Raw)
		}
	})

	t.Run("CSRF origin check", func(t *testing.T) {
		c := newClient(t, srv)
		expectStatus(t, c.do("POST", "/v1/auth/register", map[string]any{"email": uniqueEmail("csrf"), "password": "correct horse battery", "full_name": "C"}), 201)
		r := c.do("POST", "/v1/organizations", map[string]any{"name": "Evil"}, "Origin", "https://evil.example")
		expectStatus(t, r, http.StatusForbidden)
		r = c.do("POST", "/v1/organizations", map[string]any{"name": "No origin"}, "Origin", "")
		expectStatus(t, r, http.StatusForbidden)
		r = c.do("POST", "/v1/organizations", map[string]any{"name": "Same origin"}, "Origin", "", "Sec-Fetch-Site", "same-origin")
		expectStatus(t, r, http.StatusCreated)
	})

	t.Run("T008 version conflict and permission checks", func(t *testing.T) {
		c := newClient(t, srv)
		expectStatus(t, c.do("POST", "/v1/auth/register", map[string]any{"email": uniqueEmail("wanjiru"), "password": "correct horse battery", "full_name": "Wanjiru"}), 201)
		r := c.do("POST", "/v1/organizations", map[string]any{"name": "Solar Co", "slug": "solar-co-" + ids.New().String()[30:]})
		expectStatus(t, r, 201)
		orgID := r.data()["id"].(string)
		r = c.do("PATCH", "/v1/organizations/"+orgID, map[string]any{"expected_version": 1, "name": "Solar Company", "timezone": "Africa/Kampala"})
		expectStatus(t, r, http.StatusOK)
		if r.data()["version"].(float64) != 2 {
			t.Fatalf("version not bumped: %s", r.Raw)
		}
		r = c.do("PATCH", "/v1/organizations/"+orgID, map[string]any{"expected_version": 1, "name": "Stale"})
		if r.Status != http.StatusConflict || r.code() != "VERSION_CONFLICT" {
			t.Fatalf("stale update: %s", r.Raw)
		}
		r = c.do("PATCH", "/v1/organizations/"+orgID, map[string]any{"expected_version": 2, "timezone": "Mars/Olympus"})
		expectStatus(t, r, http.StatusUnprocessableEntity)

		// A viewer can read but not edit (B§5.9). Invitations arrive later, so
		// the membership is inserted directly under the owner's tenant context.
		viewer := newClient(t, srv)
		r = viewer.do("POST", "/v1/auth/register", map[string]any{"email": uniqueEmail("viewer"), "password": "correct horse battery", "full_name": "Viewer"})
		expectStatus(t, r, 201)
		viewerID := uuid.MustParse(r.data()["user"].(map[string]any)["id"].(string))
		org := uuid.MustParse(orgID)
		ctx := testContext(t)
		if err := database.InTenantTx(ctx, e.app, org, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `INSERT INTO memberships (id, organization_id, user_id, role_id, status)
				SELECT $1, $2, $3, id, 'active' FROM roles WHERE key = 'viewer'`, ids.New(), org, viewerID)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		r = viewer.do("GET", "/v1/organizations/"+orgID, nil)
		expectStatus(t, r, http.StatusOK)
		if r.data()["role"] != "viewer" {
			t.Fatalf("viewer principal: %s", r.Raw)
		}
		r = viewer.do("PATCH", "/v1/organizations/"+orgID, map[string]any{"expected_version": 2, "name": "Viewer was here"})
		if r.Status != http.StatusForbidden || r.code() != "FORBIDDEN" {
			t.Fatalf("viewer edit: %s", r.Raw)
		}
		expectStatus(t, viewer.do("GET", "/v1/organizations/"+orgID+"/members", nil), http.StatusOK)
	})
}
