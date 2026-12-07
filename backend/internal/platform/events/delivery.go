package events

import (
	"context"
	"errors"
	"fmt"
	"regexp"

	"github.com/Okemwag/rominopage/backend/db/generated/eventsdb"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/jobs"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
)

// DeliverArgs identifies one outbox event. It carries the organization so the
// worker can establish tenant context before reading (spec §34.5).
type DeliverArgs struct {
	EventID        uuid.UUID `json:"event_id"`
	OrganizationID uuid.UUID `json:"organization_id"`
	EventType      string    `json:"event_type"`
}

func (DeliverArgs) Kind() string { return "outbox.deliver" }

func (DeliverArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueEvents, MaxAttempts: 25}
}

// Consumer reacts to events. Handle runs inside the tenant transaction that
// also records the delivery, so writes made through tx commit atomically with
// the deduplication record. Side effects outside the database must be queued
// as their own idempotent jobs rather than performed in Handle.
type Consumer interface {
	Name() string
	Handles(eventType string) bool
	Handle(ctx context.Context, tx pgx.Tx, e Event) error
}

var consumerName = regexp.MustCompile(`^[a-z][a-z0-9_.]*$`)

// DeliverWorker fans one event out to its consumers. It must use the
// RLS-bound application role.
type DeliverWorker struct {
	river.WorkerDefaults[DeliverArgs]
	pool      *pgxpool.Pool
	consumers []Consumer
}

func NewDeliverWorker(pool *pgxpool.Pool, consumers ...Consumer) (*DeliverWorker, error) {
	seen := map[string]bool{}
	for _, c := range consumers {
		if !consumerName.MatchString(c.Name()) || seen[c.Name()] {
			return nil, fmt.Errorf("events: consumer name %q is invalid or duplicated", c.Name())
		}
		seen[c.Name()] = true
	}
	return &DeliverWorker{pool: pool, consumers: consumers}, nil
}

// Work delivers to each consumer in its own transaction. A failing consumer
// makes the job retry; consumers that already succeeded are skipped on retry
// through processed_events.
func (w *DeliverWorker) Work(ctx context.Context, job *river.Job[DeliverArgs]) error {
	var errs []error
	for _, c := range w.consumers {
		if !c.Handles(job.Args.EventType) {
			continue
		}
		err := database.InTenantTx(ctx, w.pool, job.Args.OrganizationID, func(tx pgx.Tx) error {
			q := eventsdb.New(tx)
			// Load under RLS first: a job whose organization does not own the
			// event sees nothing, and retrying cannot fix that.
			row, err := q.GetOutboxEvent(ctx, job.Args.EventID)
			if errors.Is(err, pgx.ErrNoRows) {
				return river.JobCancel(fmt.Errorf("event %s not found for organization %s", job.Args.EventID, job.Args.OrganizationID))
			}
			if err != nil {
				return fmt.Errorf("load event: %w", err)
			}
			inserted, err := q.RecordProcessedEvent(ctx, eventsdb.RecordProcessedEventParams{
				ConsumerName: c.Name(),
				EventID:      job.Args.EventID,
			})
			if err != nil {
				return fmt.Errorf("record delivery: %w", err)
			}
			if inserted == 0 {
				return nil // already processed by this consumer
			}
			return c.Handle(ctx, tx, fromRow(row))
		})
		if err != nil {
			var cancel *river.JobCancelError
			if errors.As(err, &cancel) {
				return err
			}
			errs = append(errs, fmt.Errorf("consumer %s: %w", c.Name(), err))
		}
	}
	return errors.Join(errs...)
}
