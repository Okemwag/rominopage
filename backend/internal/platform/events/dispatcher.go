package events

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/Okemwag/rominopage/backend/db/generated/eventsdb"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
)

// Dispatcher moves committed outbox events onto the River queue. It must use
// the salesflow_dispatcher database role: the only role that can read every
// tenant's outbox, and only the outbox.
type Dispatcher struct {
	Pool  *pgxpool.Pool
	River *river.Client[pgx.Tx]
	Batch int32
	Log   *slog.Logger
}

// DispatchOnce claims up to Batch unpublished events, enqueues their delivery
// jobs and marks them published in one transaction, so a crash can neither
// lose an event nor publish it without a job. SKIP LOCKED lets several
// schedulers run concurrently.
func (d *Dispatcher) DispatchOnce(ctx context.Context) (int, error) {
	var dispatched int
	err := pgx.BeginFunc(ctx, d.Pool, func(tx pgx.Tx) error {
		q := eventsdb.New(tx)
		rows, err := q.ClaimUnpublishedOutboxEvents(ctx, d.Batch)
		if err != nil {
			return fmt.Errorf("claim outbox events: %w", err)
		}
		if len(rows) == 0 {
			return nil
		}
		params := make([]river.InsertManyParams, len(rows))
		published := make([]uuid.UUID, len(rows))
		for i, row := range rows {
			params[i] = river.InsertManyParams{Args: DeliverArgs{
				EventID:        row.ID,
				OrganizationID: row.OrganizationID,
				EventType:      row.EventType,
			}}
			published[i] = row.ID
		}
		if _, err := d.River.InsertManyTx(ctx, tx, params); err != nil {
			return fmt.Errorf("enqueue outbox deliveries: %w", err)
		}
		if err := q.MarkOutboxEventsPublished(ctx, published); err != nil {
			return fmt.Errorf("mark outbox events published: %w", err)
		}
		dispatched = len(rows)
		return nil
	})
	return dispatched, err
}

// Run dispatches until ctx is cancelled. It drains full batches immediately
// and otherwise polls every interval.
func (d *Dispatcher) Run(ctx context.Context, interval time.Duration) {
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		n, err := d.DispatchOnce(ctx)
		next := interval
		switch {
		case err != nil && ctx.Err() == nil:
			d.Log.ErrorContext(ctx, "outbox dispatch failed", "error", err)
		case n > 0:
			d.Log.DebugContext(ctx, "outbox events dispatched", "count", n)
			if int32(n) == d.Batch {
				next = 0
			}
		}
		timer.Reset(next)
	}
}
