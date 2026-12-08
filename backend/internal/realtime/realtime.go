// Package realtime is the SSE stream of SPEC §9 (ADR 0008 §9). Modules call
// Emit inside their business transaction; a trigger notifies the API
// processes, whose Hub wakes the organization's open streams. Events are
// invalidation hints carrying IDs only, never message content.
package realtime

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/Okemwag/rominopage/backend/db/generated/inboxdb"
	"github.com/Okemwag/rominopage/backend/internal/platform/jobs"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
)

// Event is one stream entry. Assigned* say who may see it (the record's
// assignee and team at the time); Audience limits it to one member.
type Event struct {
	OrganizationID uuid.UUID
	Type           string
	ResourceType   string
	ResourceID     uuid.UUID
	AssignedMember uuid.NullUUID
	AssignedTeam   uuid.NullUUID
	AudienceMember uuid.NullUUID
	Data           map[string]any
}

// Emit writes the event in tx; it is delivered only if tx commits.
func Emit(ctx context.Context, tx pgx.Tx, e Event) error {
	data := []byte("{}")
	if e.Data != nil {
		var err error
		if data, err = json.Marshal(e.Data); err != nil {
			return err
		}
	}
	// Sequence numbers are taken at insert but become visible at commit. A
	// per-organization lock held to commit makes them commit in order, so a
	// stream that has read seq N never misses a later-committing N-1.
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('stream_events:' || $1::text, 0))", e.OrganizationID); err != nil {
		return err
	}
	return inboxdb.New(tx).InsertStreamEvent(ctx, inboxdb.InsertStreamEventParams{OrganizationID: e.OrganizationID, EventType: e.Type,
		ResourceType: e.ResourceType, ResourceID: e.ResourceID, AssignedMembershipID: e.AssignedMember, AssignedTeamID: e.AssignedTeam,
		AudienceMembershipID: e.AudienceMember, Data: data})
}

// Hub holds one LISTEN connection per process and fans wake-ups out to the
// streams of each organization.
type Hub struct {
	Pool *pgxpool.Pool
	Log  *slog.Logger

	mu   sync.Mutex
	subs map[uuid.UUID]map[chan struct{}]struct{}

	doneOnce sync.Once
	done     chan struct{}
}

// Done is closed when Run returns (shutdown): open streams end so the
// server can stop.
func (h *Hub) Done() <-chan struct{} {
	h.doneOnce.Do(func() { h.done = make(chan struct{}) })
	return h.done
}

// Subscribe returns a channel that receives a value whenever the
// organization has new events, and a function to stop.
func (h *Hub) Subscribe(orgID uuid.UUID) (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	h.mu.Lock()
	if h.subs == nil {
		h.subs = map[uuid.UUID]map[chan struct{}]struct{}{}
	}
	if h.subs[orgID] == nil {
		h.subs[orgID] = map[chan struct{}]struct{}{}
	}
	h.subs[orgID][ch] = struct{}{}
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		delete(h.subs[orgID], ch)
		if len(h.subs[orgID]) == 0 {
			delete(h.subs, orgID)
		}
		h.mu.Unlock()
	}
}

func (h *Hub) wake(orgID uuid.UUID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs[orgID] {
		select {
		case ch <- struct{}{}:
		default: // already pending; the stream reads everything new anyway
		}
	}
}

// wakeAll nudges every stream, after a reconnect may have lost notifications.
func (h *Hub) wakeAll() {
	h.mu.Lock()
	orgs := make([]uuid.UUID, 0, len(h.subs))
	for id := range h.subs {
		orgs = append(orgs, id)
	}
	h.mu.Unlock()
	for _, id := range orgs {
		h.wake(id)
	}
}

// Run listens until ctx ends, reconnecting with backoff.
func (h *Hub) Run(ctx context.Context) {
	h.Done()
	defer close(h.done)
	backoff := time.Second
	for ctx.Err() == nil {
		err := h.listen(ctx)
		if ctx.Err() != nil {
			return
		}
		h.Log.WarnContext(ctx, "realtime listener stopped; reconnecting", "error", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, 30*time.Second)
	}
}

func (h *Hub) listen(ctx context.Context) error {
	conn, err := h.Pool.Acquire(ctx)
	if err != nil {
		return err
	}
	// LISTEN state must not return to the pool.
	pc := conn.Hijack()
	defer pc.Close(context.Background())
	if _, err := pc.Exec(ctx, "LISTEN stream_events"); err != nil {
		return err
	}
	h.wakeAll()
	for {
		n, err := pc.WaitForNotification(ctx)
		if err != nil {
			return err
		}
		if id, err := uuid.Parse(n.Payload); err == nil {
			h.wake(id)
		}
	}
}

// PurgeArgs is the hourly retention job: stream events older than a day,
// and provider data past its use (stored webhooks after 7 days, expired
// sign-in states; migration 00014).
type PurgeArgs struct{}

func (PurgeArgs) Kind() string { return "realtime.purge" }
func (PurgeArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueScheduled, UniqueOpts: river.UniqueOpts{ByPeriod: time.Hour}}
}

type PurgeWorker struct {
	river.WorkerDefaults[PurgeArgs]
	Pool *pgxpool.Pool
}

func (w *PurgeWorker) Work(ctx context.Context, _ *river.Job[PurgeArgs]) error {
	q := inboxdb.New(w.Pool)
	if _, err := q.PurgeStreamEvents(ctx, pgtype.Timestamptz{Time: time.Now().Add(-24 * time.Hour), Valid: true}); err != nil {
		return err
	}
	_, err := q.PurgeProviderData(ctx)
	return err
}
