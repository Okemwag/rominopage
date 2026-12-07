package integration

import (
	"sort"
	"testing"

	"github.com/Okemwag/rominopage/backend/internal/authorization"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func count(t *testing.T, tx pgx.Tx, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := tx.QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func testIdentityRLS(t *testing.T, e *env) {
	ctx := testContext(t)
	s := newServices(t, e)
	orgA, userA := newTenant(t, ctx, s, "RLS A")
	orgB, userB := newTenant(t, ctx, s, "RLS B")

	// No context: nothing visible.
	err := database.InTx(ctx, e.app, func(tx pgx.Tx) error {
		for _, table := range []string{"users", "sessions", "organizations", "memberships", "roles", "role_permissions", "audit_logs"} {
			if n := count(t, tx, "SELECT count(*) FROM "+table); n != 0 {
				t.Errorf("%s: %d rows visible without context", table, n)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// User A sees only themselves, their sessions and their organization.
	err = database.InUserTx(ctx, e.app, userA, func(tx pgx.Tx) error {
		if n := count(t, tx, "SELECT count(*) FROM users WHERE id = $1", userB); n != 0 {
			t.Error("user A can read user B")
		}
		if n := count(t, tx, "SELECT count(*) FROM sessions WHERE user_id = $1", userB); n != 0 {
			t.Error("user A can read user B's sessions")
		}
		if n := count(t, tx, "SELECT count(*) FROM organizations WHERE id = $1", orgB); n != 0 {
			t.Error("user A can read organization B")
		}
		if n := count(t, tx, "SELECT count(*) FROM organizations WHERE id = $1", orgA); n != 1 {
			t.Error("user A cannot read their own organization")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// Inside tenant A, tenant B's rows stay invisible and unwritable.
	ctxA := database.WithUser(ctx, userA)
	err = database.InTenantTx(ctxA, e.app, orgA, func(tx pgx.Tx) error {
		if n := count(t, tx, "SELECT count(*) FROM roles WHERE organization_id = $1", orgB); n != 0 {
			t.Error("tenant A sees tenant B's roles")
		}
		if n := count(t, tx, "SELECT count(*) FROM memberships WHERE organization_id = $1", orgB); n != 0 {
			t.Error("tenant A sees tenant B's memberships")
		}
		if n := count(t, tx, "SELECT count(*) FROM audit_logs WHERE organization_id = $1", orgB); n != 0 {
			t.Error("tenant A sees tenant B's audit log")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// Writing a membership into tenant B from tenant A's context is rejected.
	err = database.InTenantTx(ctxA, e.app, orgA, func(tx pgx.Tx) error {
		var roleB uuid.UUID
		_ = tx.QueryRow(ctx, "SELECT id FROM roles LIMIT 1").Scan(&roleB)
		_, err := tx.Exec(ctx, "INSERT INTO memberships (id, organization_id, user_id, role_id) VALUES ($1, $2, $3, $4)",
			uuid.New(), orgB, userA, roleB)
		return err
	})
	if sqlState(err) != insufficientPrivilege && sqlState(err) != "23503" {
		t.Fatalf("cross-tenant membership insert: want RLS or FK rejection, got %v", err)
	}
	// Composite foreign keys stop a tenant-A membership pointing at a tenant-B role.
	var roleOfB uuid.UUID
	if err := database.InTenantTx(database.WithUser(ctx, userB), e.app, orgB, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT id FROM roles WHERE key = 'viewer'").Scan(&roleOfB)
	}); err != nil {
		t.Fatal(err)
	}
	err = database.InTenantTx(ctxA, e.app, orgA, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO memberships (id, organization_id, user_id, role_id) VALUES ($1, $2, $3, $4)",
			uuid.New(), orgA, userB, roleOfB)
		return err
	})
	if sqlState(err) != "23503" {
		t.Fatalf("cross-tenant role reference: want FK violation, got %v", err)
	}
}

func testPermissionCatalogue(t *testing.T, e *env) {
	ctx := testContext(t)
	var codes []string
	err := database.InTx(ctx, e.app, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT code FROM permissions ORDER BY code")
		if err != nil {
			return err
		}
		codes, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	want := authorization.AllPermissions()
	sort.Strings(codes)
	if len(codes) != len(want) {
		t.Fatalf("database has %d permissions, code has %d", len(codes), len(want))
	}
	for i := range want {
		if codes[i] != want[i] {
			t.Fatalf("mismatch at %d: db %s, code %s", i, codes[i], want[i])
		}
	}
}
