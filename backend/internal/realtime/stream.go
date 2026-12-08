package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Okemwag/rominopage/backend/internal/identity"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Okemwag/rominopage/backend/db/generated/inboxdb"
	"github.com/Okemwag/rominopage/backend/internal/authorization"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/http/kit"
	"github.com/Okemwag/rominopage/backend/internal/platform/http/respond"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// heartbeat is how often an idle stream sends a comment and re-checks the
// member's access, in nanoseconds. Atomic so tests can shorten it while
// streams run.
var heartbeat atomic.Int64

func init() { heartbeat.Store(int64(25 * time.Second)) }

// Heartbeat returns the current heartbeat interval.
func Heartbeat() time.Duration { return time.Duration(heartbeat.Load()) }

// SetHeartbeat changes the interval (tests); streams opened afterwards use it.
func SetHeartbeat(d time.Duration) { heartbeat.Store(int64(d)) }

// streamPage matches the LIMIT in StreamEventsAfter.
const streamPage = 500

// Handler serves GET /v1/organizations/{organization_id}/events.
type Handler struct {
	Pool     *pgxpool.Pool
	Hub      *Hub
	Authz    *authorization.Service
	Sessions SessionChecker
	Log      *slog.Logger

	mu   sync.Mutex
	open map[uuid.UUID]int // streams per membership in this process
}

// SessionChecker re-validates the session a stream was opened with.
type SessionChecker interface {
	SessionActive(ctx context.Context, userID, sessionID uuid.UUID) (bool, error)
}

// MaxStreamsPerMember bounds one member's open streams per API process
// (tabs and devices); each stream queries on every wake-up.
const MaxStreamsPerMember = 10

func (h *Handler) acquire(member uuid.UUID) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.open == nil {
		h.open = map[uuid.UUID]int{}
	}
	if h.open[member] >= MaxStreamsPerMember {
		return false
	}
	h.open[member]++
	return true
}

func (h *Handler) release(member uuid.UUID) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.open[member]--; h.open[member] <= 0 {
		delete(h.open, member)
	}
}

// StreamRoutes are mounted outside the request-timeout group, with
// authentication and membership already applied.
func (h *Handler) StreamRoutes(r chi.Router) {
	r.Get("/organizations/{organization_id}/events", h.stream)
}

// Message is what a client receives as the SSE data of each event.
type Message struct {
	Type         string         `json:"type"`
	ResourceType string         `json:"resource_type"`
	ResourceID   uuid.UUID      `json:"resource_id"`
	Data         map[string]any `json:"data"`
	At           time.Time      `json:"at"`
}

// filter decides which events a member may see.
type filter struct {
	me         uuid.UUID
	vis        authorization.Visibility
	canRead    bool
	unassigned bool
}

func newFilter(ctx context.Context, tx pgx.Tx, p authorization.Principal) (filter, error) {
	f := filter{me: p.MembershipID, unassigned: p.Can(authorization.ConversationAssign)}
	vis, err := authorization.VisibilityFor(ctx, tx, p, authorization.ConversationRead)
	if errors.Is(err, authorization.ErrForbidden) {
		return f, nil
	}
	if err != nil {
		return f, err
	}
	f.vis, f.canRead = vis, true
	return f, nil
}

func (f filter) allows(e inboxdb.StreamEventsAfterRow) bool {
	if e.AudienceMembershipID.Valid {
		return e.AudienceMembershipID.UUID == f.me
	}
	if !f.canRead {
		return false
	}
	if f.vis.All {
		return true
	}
	if !e.AssignedMembershipID.Valid && !e.AssignedTeamID.Valid {
		return f.unassigned
	}
	return (e.AssignedMembershipID.Valid && slices.Contains(f.vis.MembershipIDs, e.AssignedMembershipID.UUID)) ||
		(e.AssignedTeamID.Valid && slices.Contains(f.vis.TeamIDs, e.AssignedTeamID.UUID))
}

func (h *Handler) stream(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p := kit.Principal(r)
	userID, _ := database.UserFromContext(ctx)
	auth, _ := identity.AuthFrom(r)
	rc := http.NewResponseController(w)
	if !h.acquire(p.MembershipID) {
		respond.Error(w, r, http.StatusTooManyRequests, respond.CodeRateLimited, "Too many live connections are open. Close some tabs and try again.")
		return
	}
	defer h.release(p.MembershipID)

	var f filter
	var last int64
	err := database.InTenantTx(ctx, h.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		var err error
		if f, err = newFilter(ctx, tx, p); err != nil {
			return err
		}
		last, err = inboxdb.New(tx).LatestStreamSeq(ctx, p.OrganizationID)
		return err
	})
	if err != nil {
		h.Log.ErrorContext(ctx, "stream setup", "error", err)
		respond.Error(w, r, http.StatusInternalServerError, respond.CodeInternal, "An internal error occurred.")
		return
	}
	// Resume after a reconnect: replay what was missed (up to an hour).
	resume := r.Header.Get("Last-Event-ID")
	if resume == "" {
		resume = r.URL.Query().Get("last_event_id")
	}
	if n, err := strconv.ParseInt(resume, 10, 64); err == nil && n >= 0 && n < last {
		last = n
	}

	wake, stop := h.Hub.Subscribe(p.OrganizationID)
	defer stop()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	// The client retries after 3 s if the connection drops.
	if _, err := fmt.Fprint(w, "retry: 3000\n\n"); err != nil {
		return
	}
	_ = rc.Flush()

	// One page of events after last; a full page means there may be more.
	sendPage := func() (int, error) {
		var rows []inboxdb.StreamEventsAfterRow
		if err := database.InTenantTx(ctx, h.Pool, p.OrganizationID, func(tx pgx.Tx) error {
			var err error
			rows, err = inboxdb.New(tx).StreamEventsAfter(ctx, inboxdb.StreamEventsAfterParams{OrganizationID: p.OrganizationID, AfterSeq: last})
			return err
		}); err != nil {
			return 0, err
		}
		for _, e := range rows {
			last = e.Seq
			if !f.allows(e) {
				continue
			}
			msg := Message{Type: e.EventType, ResourceType: e.ResourceType, ResourceID: e.ResourceID, Data: map[string]any{}, At: e.CreatedAt.Time}
			_ = json.Unmarshal(e.Data, &msg.Data)
			body, _ := json.Marshal(msg)
			if _, err := fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", e.Seq, e.EventType, body); err != nil {
				return 0, err
			}
		}
		if len(rows) > 0 {
			_ = rc.SetWriteDeadline(time.Now().Add(Heartbeat() * 2))
			return len(rows), rc.Flush()
		}
		return 0, nil
	}
	send := func() error {
		for {
			n, err := sendPage()
			if err != nil || n < streamPage {
				return err
			}
		}
	}
	if err := send(); err != nil {
		return
	}
	tick := time.NewTicker(Heartbeat())
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-h.Hub.Done():
			return
		case <-wake:
			if err := send(); err != nil {
				return
			}
		case <-tick.C:
			// Still signed in (not signed out or revoked elsewhere)?
			if h.Sessions != nil && auth.SessionID != uuid.Nil {
				if ok, err := h.Sessions.SessionActive(ctx, userID, auth.SessionID); err != nil || !ok {
					return
				}
			}
			// Still a member, with the same access? A removed member's
			// stream ends here (SPEC §9).
			np, err := h.Authz.Resolve(ctx, p.OrganizationID, userID)
			if err != nil {
				return
			}
			if err := database.InTenantTx(ctx, h.Pool, p.OrganizationID, func(tx pgx.Tx) error {
				var err error
				f, err = newFilter(ctx, tx, np)
				return err
			}); err != nil {
				return
			}
			_ = rc.SetWriteDeadline(time.Now().Add(Heartbeat() * 2))
			if _, err := fmt.Fprint(w, ": heartbeat\n\n"); err != nil {
				return
			}
			if err := rc.Flush(); err != nil {
				return
			}
			// Catch anything a lost notification left behind.
			if err := send(); err != nil {
				return
			}
		}
	}
}
