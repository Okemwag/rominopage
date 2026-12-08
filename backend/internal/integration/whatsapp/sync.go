package whatsapp

import (
	"context"
	"errors"
	"time"

	"github.com/Okemwag/rominopage/backend/internal/authorization"
	"github.com/Okemwag/rominopage/backend/internal/integration"
	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/Okemwag/rominopage/backend/internal/platform/jobs"
	"github.com/google/uuid"
	"github.com/riverqueue/river"
)

// wabaRoute is the route key for an account's webhooks that carry no phone
// number ID (template status changes): "waba:<id>" under the whatsapp
// provider, so disconnect removes it with the number routes.
func wabaRoute(wabaID string) string { return "waba:" + wabaID }

// SyncAllArgs refreshes every connected workspace's templates (hourly), so
// approvals and rejections show up even if a status webhook was missed.
type SyncAllArgs struct{}

func (SyncAllArgs) Kind() string { return "whatsapp.sync_templates_all" }
func (SyncAllArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueScheduled, UniqueOpts: river.UniqueOpts{ByPeriod: time.Hour}}
}

type SyncAllWorker struct {
	river.WorkerDefaults[SyncAllArgs]
	Svc  *Service
	Jobs jobs.Inserter
}

func (w *SyncAllWorker) Work(ctx context.Context, _ *river.Job[SyncAllArgs]) error {
	tx, err := w.Svc.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	routes, err := integration.RoutesFor(ctx, tx, provider)
	if err != nil {
		return err
	}
	seen := map[uuid.UUID]bool{}
	for _, r := range routes {
		if seen[r.OrganizationID] {
			continue
		}
		seen[r.OrganizationID] = true
		if _, err := w.Jobs.InsertTx(ctx, tx, SyncArgs{OrganizationID: r.OrganizationID}, nil); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// SyncArgs refreshes one workspace's templates. Window groups webhooks:
// every status change in the same 30 s window shares one job, scheduled at
// the window's end, so each change arrives before the sync that covers it
// starts. A later change falls in a new window and gets its own sync.
type SyncArgs struct {
	OrganizationID uuid.UUID `json:"organization_id"`
	Window         time.Time `json:"window,omitzero"`
}

// SyncWindow is a var so tests can shorten it.
var SyncWindow = 30 * time.Second

func syncSoon(orgID uuid.UUID, now time.Time) (SyncArgs, *river.InsertOpts) {
	end := now.Truncate(SyncWindow).Add(SyncWindow)
	opts := SyncArgs{}.InsertOpts()
	opts.ScheduledAt = end
	return SyncArgs{OrganizationID: orgID, Window: end}, &opts
}

func (SyncArgs) Kind() string { return "whatsapp.sync_templates" }
func (SyncArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueReconciliation, MaxAttempts: 5, UniqueOpts: river.UniqueOpts{ByArgs: true}}
}

type SyncWorker struct {
	river.WorkerDefaults[SyncArgs]
	Svc *Service
}

func (w *SyncWorker) Work(ctx context.Context, job *river.Job[SyncArgs]) error {
	_, err := w.Svc.SyncTemplates(ctx, authorization.SystemPrincipal(job.Args.OrganizationID))
	var ae *apperr.Error
	if errors.Is(err, ErrNotConnected) || errors.As(err, &ae) {
		return nil // disconnected or needs reauthorization: nothing to retry
	}
	return err
}
