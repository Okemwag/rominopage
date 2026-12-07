package integration

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/events"
	"github.com/Okemwag/rominopage/backend/internal/platform/ids"
	"github.com/Okemwag/rominopage/backend/internal/platform/jobs"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
)

func TestPlatform(t *testing.T) {
	e := setup(t)
	t.Run("readiness as runtime role", func(t *testing.T) {
		if err := database.NewReadiness(e.app).Check(testContext(t)); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("role privileges", func(t *testing.T) { testRolePrivileges(t, e) })
	t.Run("outbox tenant isolation", func(t *testing.T) { testOutboxIsolation(t, e) })
	t.Run("outbox dispatch and delivery", func(t *testing.T) { testOutboxDelivery(t, e) })
	t.Run("river probe job", func(t *testing.T) { testProbeJob(t, e) })
	t.Run("identity tables are row-level secured", func(t *testing.T) { testIdentityRLS(t, e) })
	t.Run("permission catalogue matches code", func(t *testing.T) { testPermissionCatalogue(t, e) })
}

func sqlState(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}

const insufficientPrivilege = "42501"

func testRolePrivileges(t *testing.T, e *env) {
	ctx := testContext(t)
	var super, bypass bool
	if err := e.app.QueryRow(ctx, "SELECT rolsuper, rolbypassrls FROM pg_roles WHERE rolname = current_user").Scan(&super, &bypass); err != nil {
		t.Fatal(err)
	}
	if super || bypass {
		t.Fatalf("runtime role must not be superuser (%v) or BYPASSRLS (%v)", super, bypass)
	}
	for name, stmt := range map[string]string{
		"app reads migration history": "SELECT count(*) FROM goose_db_version",
		"app creates tables":          "CREATE TABLE intruder (id int)",
		"app rewrites outbox":         "UPDATE outbox_events SET data = '{}'",
		"app deletes outbox":          "DELETE FROM outbox_events",
		"app rewrites deliveries":     "DELETE FROM processed_events",
		"app rewrites audit":          "UPDATE audit_logs SET action = 'x.y'",
		"app deletes audit":           "DELETE FROM audit_logs",
		"app edits permissions":       "INSERT INTO permissions VALUES ('x.y', 'x')",
		"app deletes users":           "DELETE FROM users",
	} {
		if _, err := e.app.Exec(ctx, stmt); sqlState(err) != insufficientPrivilege {
			t.Errorf("%s: want permission denied, got %v", name, err)
		}
	}
	for name, stmt := range map[string]string{
		"dispatcher reads deliveries": "SELECT count(*) FROM processed_events",
		"dispatcher rewrites payload": "UPDATE outbox_events SET data = '{}'",
		"dispatcher reads contracts":  "SELECT count(*) FROM schema_contracts",
	} {
		if _, err := e.dispatcher.Exec(ctx, stmt); sqlState(err) != insufficientPrivilege {
			t.Errorf("%s: want permission denied, got %v", name, err)
		}
	}
}

func appendEvent(ctx context.Context, pool *pgxpool.Pool, tenant, eventOrg uuid.UUID) (events.Event, error) {
	var out events.Event
	err := database.InTenantTx(ctx, pool, tenant, func(tx pgx.Tx) error {
		var err error
		out, err = events.Append(ctx, tx, events.Event{
			OrganizationID: eventOrg,
			Type:           "test.created",
			AggregateType:  "test",
			AggregateID:    ids.New(),
			CorrelationID:  "req_integration",
			Data:           json.RawMessage(`{"source":"integration"}`),
		})
		return err
	})
	return out, err
}

func countOutbox(ctx context.Context, t *testing.T, pool *pgxpool.Pool, tenant uuid.UUID) int {
	t.Helper()
	var n int
	err := database.InTenantTx(ctx, pool, tenant, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT count(*) FROM outbox_events").Scan(&n)
	})
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func testOutboxIsolation(t *testing.T, e *env) {
	ctx := testContext(t)
	s := newServices(t, e)
	orgA, _ := newTenant(t, ctx, s, "Outbox A")
	orgB, _ := newTenant(t, ctx, s, "Outbox B")
	if _, err := appendEvent(ctx, e.app, orgA, orgA); err != nil {
		t.Fatal(err)
	}
	// Organization creation already emitted organization.created.
	if got := countOutbox(ctx, t, e.app, orgA); got != 2 {
		t.Fatalf("tenant A sees %d events, want 2", got)
	}
	if got := countOutbox(ctx, t, e.app, orgB); got != 1 {
		t.Fatalf("tenant B sees %d events, want only its own 1", got)
	}
	var unscoped int
	if err := e.app.QueryRow(ctx, "SELECT count(*) FROM outbox_events").Scan(&unscoped); err != nil || unscoped != 0 {
		t.Fatalf("query without tenant context saw %d rows (err %v)", unscoped, err)
	}
	if _, err := appendEvent(ctx, e.app, orgA, orgB); sqlState(err) != insufficientPrivilege {
		t.Fatalf("writing tenant B's event under tenant A: want RLS violation, got %v", err)
	}
	if err := database.InTenantTx(ctx, e.app, uuid.Nil, func(pgx.Tx) error { return nil }); !errors.Is(err, database.ErrMissingTenant) {
		t.Fatalf("nil tenant: got %v", err)
	}
	// Tenant context is transaction-local and must not leak to the pool.
	var setting string
	if err := e.app.QueryRow(ctx, "SELECT coalesce(current_setting('app.organization_id', true), '')").Scan(&setting); err != nil || setting != "" {
		t.Fatalf("tenant context leaked: %q (err %v)", setting, err)
	}
	// Leave a clean outbox for the delivery test.
	if _, err := e.migrator.Exec(ctx, "TRUNCATE outbox_events, processed_events"); err != nil {
		t.Fatal(err)
	}
}

type recordingConsumer struct {
	mu    sync.Mutex
	calls map[uuid.UUID]int
	seen  map[uuid.UUID]events.Event
}

func (*recordingConsumer) Name() string          { return "integration.recorder" }
func (*recordingConsumer) Handles(t string) bool { return t == "test.created" }
func (c *recordingConsumer) count(id uuid.UUID) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.calls[id]
}
func (c *recordingConsumer) Handle(_ context.Context, _ pgx.Tx, e events.Event) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls[e.ID]++
	c.seen[e.ID] = e
	return nil
}

func startWorker(t *testing.T, ctx context.Context, pool *pgxpool.Pool, register func(*river.Workers)) *river.Client[pgx.Tx] {
	t.Helper()
	workers := river.NewWorkers()
	register(workers)
	client, err := river.NewClient(riverpgxv5.New(pool), &river.Config{
		Logger:            slog.New(slog.NewTextHandler(io.Discard, nil)),
		Workers:           workers,
		Queues:            map[string]river.QueueConfig{river.QueueDefault: {MaxWorkers: 1}, jobs.QueueEvents: {MaxWorkers: 2}},
		FetchCooldown:     20 * time.Millisecond,
		FetchPollInterval: 50 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		stop, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := client.Stop(stop); err != nil {
			t.Errorf("stop worker: %v", err)
		}
	})
	return client
}

func waitForJob(ctx context.Context, t *testing.T, pool *pgxpool.Pool, id int64, want string) {
	t.Helper()
	for {
		var state string
		if err := pool.QueryRow(ctx, "SELECT state FROM river_job WHERE id = $1", id).Scan(&state); err != nil {
			t.Fatal(err)
		}
		if state == want {
			return
		}
		if state == "discarded" || (state == "cancelled" && want != "cancelled") || (state == "completed" && want != "completed") {
			t.Fatalf("job %d ended %s, want %s", id, state, want)
		}
		select {
		case <-ctx.Done():
			t.Fatalf("job %d still %s: %v", id, state, ctx.Err())
		case <-time.After(50 * time.Millisecond):
		}
	}
}

func latestDeliveryJob(ctx context.Context, t *testing.T, pool *pgxpool.Pool, eventID uuid.UUID) int64 {
	t.Helper()
	var id int64
	err := pool.QueryRow(ctx, "SELECT id FROM river_job WHERE kind = 'outbox.deliver' AND args->>'event_id' = $1 ORDER BY id DESC LIMIT 1", eventID.String()).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func testOutboxDelivery(t *testing.T, e *env) {
	ctx := testContext(t)
	s := newServices(t, e)
	orgA, _ := newTenant(t, ctx, s, "Delivery A")
	orgB, _ := newTenant(t, ctx, s, "Delivery B")
	event, err := appendEvent(ctx, e.app, orgA, orgA)
	if err != nil {
		t.Fatal(err)
	}

	insertOnly, err := river.NewClient[pgx.Tx](riverpgxv5.New(e.dispatcher), &river.Config{})
	if err != nil {
		t.Fatal(err)
	}
	dispatcher := &events.Dispatcher{Pool: e.dispatcher, River: insertOnly, Batch: 10, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	// One test.created plus each tenant's organization.created.
	if n, err := dispatcher.DispatchOnce(ctx); err != nil || n != 3 {
		t.Fatalf("first dispatch: n=%d err=%v", n, err)
	}
	if n, err := dispatcher.DispatchOnce(ctx); err != nil || n != 0 {
		t.Fatalf("second dispatch must find nothing: n=%d err=%v", n, err)
	}

	consumer := &recordingConsumer{calls: map[uuid.UUID]int{}, seen: map[uuid.UUID]events.Event{}}
	deliver, err := events.NewDeliverWorker(e.app, consumer)
	if err != nil {
		t.Fatal(err)
	}
	worker := startWorker(t, ctx, e.app, func(w *river.Workers) { river.AddWorker(w, deliver) })

	waitForJob(ctx, t, e.app, latestDeliveryJob(ctx, t, e.app, event.ID), "completed")
	if got := consumer.count(event.ID); got != 1 {
		t.Fatalf("consumer called %d times, want 1", got)
	}
	if got := consumer.seen[event.ID]; got.OrganizationID != orgA || string(got.Data) != `{"source": "integration"}` || got.CorrelationID != "req_integration" {
		t.Fatalf("consumer received %+v", got)
	}

	// At-least-once: a duplicate delivery must not reach the consumer again.
	dup, err := worker.Insert(ctx, events.DeliverArgs{EventID: event.ID, OrganizationID: orgA, EventType: event.Type}, nil)
	if err != nil {
		t.Fatal(err)
	}
	waitForJob(ctx, t, e.app, dup.Job.ID, "completed")
	if got := consumer.count(event.ID); got != 1 {
		t.Fatalf("duplicate delivery reached consumer: %d calls", got)
	}

	// A job claiming the wrong organization cannot read the event.
	forged, err := worker.Insert(ctx, events.DeliverArgs{EventID: event.ID, OrganizationID: orgB, EventType: event.Type}, nil)
	if err != nil {
		t.Fatal(err)
	}
	waitForJob(ctx, t, e.app, forged.Job.ID, "cancelled")
	if got := consumer.count(event.ID); got != 1 {
		t.Fatalf("cross-tenant delivery reached consumer: %d calls", got)
	}
}

func testProbeJob(t *testing.T, e *env) {
	ctx := testContext(t)
	client := startWorker(t, ctx, e.app, func(w *river.Workers) {
		river.AddWorker(w, &jobs.ProbeWorker{Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	})
	inserted, err := client.Insert(ctx, jobs.ProbeArgs{Reference: "integration"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	waitForJob(ctx, t, e.app, inserted.Job.ID, "completed")
}
