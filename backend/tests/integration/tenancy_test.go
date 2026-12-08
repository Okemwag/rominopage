package integration

import (
	"errors"
	"testing"

	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// notForced lists tenant tables read by migrator-owned SECURITY DEFINER
// lookups, so FORCE ROW LEVEL SECURITY is off by design (ADR 0004).
var notForced = map[string]bool{"users": true, "sessions": true, "organizations": true, "invitations": true, "memberships": true, "roles": true, "integration_routes": true}

// mustHaveRows are tables the fixture fills for both tenants, so their
// isolation checks are not vacuous.
var mustHaveRows = []string{
	"contacts", "contact_identities", "companies", "tags", "contact_tags", "custom_field_definitions",
	"lead_sources", "pipelines", "pipeline_stages", "leads", "lead_status_history", "lead_assignments", "deals",
	"deal_stage_history", "notes", "activities", "tasks", "memberships", "roles", "role_permissions", "audit_logs", "outbox_events",
	"assignment_rules", "assignment_rule_members", "integrations", "integration_credentials", "integration_routes", "oauth_states",
	"meta_pages", "meta_forms", "lead_external_refs", "web_forms", "form_submissions",
	"whatsapp_numbers", "conversations", "messages", "message_templates", "stream_events",
}

// TestTenantIsolation is the two-tenant proof for every tenant table: RLS is
// on, tenant A sees and changes none of tenant B's rows, and cannot write
// rows into tenant B.
func TestTenantIsolation(t *testing.T) {
	e := setup(t)
	st := newStack(t, e)
	a, b := newHarness(t, st, "solar"), newHarness(t, st, "")
	for _, h := range []*harness{a, b} {
		fillTenant(t, e, h)
	}
	ctx := testContext(t)
	orgA, orgB := uuid.MustParse(a.orgID), uuid.MustParse(b.orgID)

	rows, err := e.migrator.Query(ctx, `
		SELECT c.relname, c.relrowsecurity, c.relforcerowsecurity
		FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		JOIN pg_attribute a ON a.attrelid = c.oid AND a.attname = 'organization_id' AND NOT a.attisdropped
		WHERE n.nspname = 'public' AND c.relkind = 'r' ORDER BY c.relname`)
	if err != nil {
		t.Fatal(err)
	}
	type table struct {
		name          string
		rls, forceRLS bool
	}
	var tables []table
	for rows.Next() {
		var tb table
		if err := rows.Scan(&tb.name, &tb.rls, &tb.forceRLS); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, tb)
	}
	if rows.Err() != nil {
		t.Fatal(rows.Err())
	}
	if len(tables) < 30 {
		t.Fatalf("catalogue found only %d tenant tables", len(tables))
	}

	for _, name := range mustHaveRows {
		var n int
		// Forced RLS binds the table owner too, so count under B's context.
		if err := database.InTenantTx(ctx, e.migrator, orgB, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, "SELECT count(*) FROM "+pgx.Identifier{name}.Sanitize()+" WHERE organization_id = $1", orgB).Scan(&n)
		}); err != nil {
			t.Fatal(err)
		}
		if n == 0 {
			t.Errorf("%s: fixture created no rows for tenant B, so its isolation check would be vacuous", name)
		}
	}

	for _, tb := range tables {
		t.Run(tb.name, func(t *testing.T) {
			if !tb.rls {
				t.Fatal("row level security is not enabled")
			}
			if !tb.forceRLS && !notForced[tb.name] {
				t.Fatal("row level security is not forced")
			}
			ident := pgx.Identifier{tb.name}.Sanitize()
			err := database.InTenantTx(ctx, e.app, orgA, func(tx pgx.Tx) error {
				if n := count(t, tx, "SELECT count(*) FROM "+ident+" WHERE organization_id <> $1", orgA); n != 0 {
					t.Errorf("tenant A sees %d foreign rows", n)
				}
				return nil
			})
			if err != nil && !isPermissionDenied(err) {
				t.Fatal(err)
			}
			// Updating B's rows from A must touch nothing (or be refused outright).
			err = database.InTenantTx(ctx, e.app, orgA, func(tx pgx.Tx) error {
				tag, err := tx.Exec(ctx, "UPDATE "+ident+" SET organization_id = organization_id WHERE organization_id = $1", orgB)
				if err == nil && tag.RowsAffected() != 0 {
					t.Errorf("tenant A updated %d of tenant B's rows", tag.RowsAffected())
				}
				return err
			})
			if err != nil && !isPermissionDenied(err) {
				t.Fatal(err)
			}
			err = database.InTenantTx(ctx, e.app, orgA, func(tx pgx.Tx) error {
				tag, err := tx.Exec(ctx, "DELETE FROM "+ident+" WHERE organization_id = $1", orgB)
				if err == nil && tag.RowsAffected() != 0 {
					t.Errorf("tenant A deleted %d of tenant B's rows", tag.RowsAffected())
				}
				return err
			})
			if err != nil && !isPermissionDenied(err) {
				t.Fatal(err)
			}
		})
	}

	// WITH CHECK: tenant A can't insert into tenant B, nor reference B's rows.
	err = database.InTenantTx(ctx, e.app, orgA, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO tags (id, organization_id, name) VALUES (gen_random_uuid(), $1, 'smuggled')", orgB)
		return err
	})
	if !isRLSViolation(err) {
		t.Fatalf("cross-tenant insert: %v", err)
	}
	var contactB uuid.UUID
	if err := database.InTenantTx(ctx, e.migrator, orgB, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT id FROM contacts LIMIT 1").Scan(&contactB)
	}); err != nil {
		t.Fatal(err)
	}
	r := a.owner.do("POST", a.path("/leads"), map[string]any{"title": "Borrowed contact", "contact_id": contactB.String()})
	if r.Status != 404 && r.Status != 422 {
		t.Fatalf("lead on another tenant's contact: %s", r.Raw)
	}
	expectStatus(t, a.owner.do("GET", a.path("/contacts/"+contactB.String()), nil), 404)
	expectStatus(t, a.owner.do("GET", b.path("/contacts/"+contactB.String()), nil), 404) // not a member of B
}

// fillTenant creates at least one row in each tenant-scoped CRM table.
func fillTenant(t *testing.T, e *env, h *harness) {
	t.Helper()
	expectStatus(t, h.owner.do("POST", h.path("/custom-fields"), map[string]any{"entity_type": "contact", "key": "estate", "label": "Estate", "data_type": "text"}), 201)
	r := h.owner.do("POST", h.path("/companies"), map[string]any{"name": "Acme " + h.orgID[30:]})
	expectStatus(t, r, 201)
	companyID := r.data()["id"]
	r = h.owner.do("POST", h.path("/contacts"), map[string]any{"first_name": "Tenant", "phones": []string{"0799000111"}, "company_id": companyID})
	expectStatus(t, r, 201)
	contactID := r.data()["id"].(string)
	expectStatus(t, h.owner.do("POST", h.path("/contacts/"+contactID+"/tags"), map[string]any{"name": "vip"}), 201)
	expectStatus(t, h.owner.do("POST", h.path("/notes"), map[string]any{"entity_type": "contact", "entity_id": contactID, "body": "Met at expo"}), 201)
	r = h.owner.do("POST", h.path("/leads"), map[string]any{"title": "Inquiry", "contact_id": contactID})
	expectStatus(t, r, 201)
	leadID := r.data()["lead"].(map[string]any)["id"].(string)
	expectStatus(t, h.owner.do("POST", h.path("/tasks"), map[string]any{"title": "Follow up", "task_type": "call", "lead_id": leadID}), 201)
	r = h.owner.do("POST", h.path("/deals"), map[string]any{"title": "Deal", "contact_id": contactID, "value_minor": "500000"})
	expectStatus(t, r, 201)
	d := r.data()
	board := h.owner.do("GET", h.path("/pipelines/"+d["pipeline_id"].(string)+"/board"), nil).data()
	next := board["columns"].([]any)[1].(map[string]any)["stage"].(map[string]any)["id"]
	expectStatus(t, h.owner.do("POST", h.path("/deals/"+d["id"].(string)+"/move"), map[string]any{"target_stage_id": next, "expected_version": d["version"]}), 200)

	// Phase 2: an assignment rule, a web form with a submission, and a Meta
	// integration (written directly: connecting needs Facebook).
	_, rep := h.member("agent")
	expectStatus(t, h.owner.do("POST", h.path("/assignment-rules"), map[string]any{"name": "Everyone", "strategy": "round_robin",
		"members": []map[string]any{{"membership_id": rep}}}), 201)
	r = h.owner.do("POST", h.path("/web-forms"), map[string]any{"name": "Contact", "fields": []map[string]any{
		{"key": "name", "label": "Name", "type": "text"}, {"key": "phone", "label": "Phone", "type": "phone"}}})
	expectStatus(t, r, 201)
	key := r.data()["public_key"].(string)
	expectStatus(t, h.owner.do("POST", "/v1/public/forms/"+key+"/submissions", map[string]any{"fields": map[string]any{"name": "Visitor", "phone": "0711000222"}}), 201)
	ctx := testContext(t)
	if err := database.InTenantTx(ctx, e.migrator, uuid.MustParse(h.orgID), func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
		WITH m AS (SELECT id, user_id FROM memberships WHERE organization_id = $1 ORDER BY created_at LIMIT 1),
		i AS (INSERT INTO integrations (id, organization_id, provider, status, connected_by) SELECT gen_random_uuid(), $1, 'meta_lead_ads', 'connected', m.id FROM m RETURNING id),
		c AS (INSERT INTO integration_credentials (organization_id, integration_id, name, key_id, wrapped_key, ciphertext)
		      SELECT $1, i.id, 'user_token', 'k', '\x00', '\x00' FROM i),
		ro AS (INSERT INTO integration_routes (organization_id, provider, external_id, target_id) SELECT $1, 'meta_lead_ads', 'page-' || $1::text, i.id FROM i),
		o AS (INSERT INTO oauth_states (id, organization_id, user_id, provider, state_hash, expires_at)
		      SELECT gen_random_uuid(), $1, m.user_id, 'meta_lead_ads', decode(md5($1::text), 'hex'), now() FROM m),
		p AS (INSERT INTO meta_pages (id, organization_id, integration_id, page_id, name) SELECT gen_random_uuid(), $1, i.id, 'page-' || $1::text, 'Page' FROM i RETURNING id),
		f AS (INSERT INTO meta_forms (id, organization_id, page_row_id, form_id, name) SELECT gen_random_uuid(), $1, p.id, 'form-' || $1::text, 'Form' FROM p)
		INSERT INTO lead_external_refs (organization_id, provider, external_id, lead_id) VALUES ($1, 'meta_lead_ads', 'lead-' || $1::text, $2)`,
			h.orgID, leadID)
		if err != nil {
			return err
		}
		// Phase 3: a WhatsApp number with a conversation, a message, a
		// template and a stream event (written directly: connecting needs Meta).
		_, err = tx.Exec(ctx, `
		WITH i AS (INSERT INTO integrations (id, organization_id, provider, status) VALUES (gen_random_uuid(), $1, 'whatsapp', 'connected') RETURNING id),
		n AS (INSERT INTO whatsapp_numbers (id, organization_id, integration_id, waba_id, phone_number_id, display_phone_number, verified_name)
		      SELECT gen_random_uuid(), $1, i.id, '100', 'pn-' || $1::text, '+254 700 000000', 'Tenant' FROM i RETURNING id),
		t AS (INSERT INTO message_templates (id, organization_id, integration_id, provider_template_id, name, language, status, components)
		      SELECT gen_random_uuid(), $1, i.id, 't1', 'hello', 'en', 'approved', '[]' FROM i),
		c AS (INSERT INTO conversations (id, organization_id, channel, number_id, contact_id, external_address)
		      SELECT gen_random_uuid(), $1, 'whatsapp', n.id, $2, '254799000111' FROM n RETURNING id),
		m AS (INSERT INTO messages (id, organization_id, conversation_id, direction, message_type, body, status)
		      SELECT gen_random_uuid(), $1, c.id, 'inbound', 'text', 'Hello', 'delivered' FROM c RETURNING id)
		INSERT INTO stream_events (organization_id, event_type, resource_type, resource_id) SELECT $1, 'message.created', 'message', m.id FROM m`,
			h.orgID, contactID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func isPermissionDenied(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "42501"
}

func isRLSViolation(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && (pg.Code == "42501" || pg.Code == "23503")
}
