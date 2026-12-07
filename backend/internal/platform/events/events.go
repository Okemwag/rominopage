// Package events implements the transactional outbox (spec §43).
//
// A business transaction calls Append inside its tenant transaction. The
// scheduler process runs a Dispatcher that claims committed events and
// enqueues one River delivery job per event in the same transaction that marks
// them published. The worker's DeliverWorker hands each event to every
// interested Consumer exactly once per consumer: the processed_events record
// and the consumer's own writes commit together.
package events

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Okemwag/rominopage/backend/db/generated/eventsdb"
	"github.com/Okemwag/rominopage/backend/internal/platform/ids"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// Event is the envelope of SPEC §7 / B§16.2.
type Event struct {
	ID               uuid.UUID       `json:"event_id"`
	Type             string          `json:"event_type"`
	Version          int32           `json:"event_version"`
	OrganizationID   uuid.UUID       `json:"organization_id"`
	AggregateType    string          `json:"aggregate_type"`
	AggregateID      uuid.UUID       `json:"aggregate_id"`
	AggregateVersion int32           `json:"aggregate_version"`
	OccurredAt       time.Time       `json:"occurred_at"`
	CorrelationID    string          `json:"correlation_id,omitempty"`
	CausationID      uuid.NullUUID   `json:"causation_id"`
	Data             json.RawMessage `json:"data"`
}

var ErrInvalidEvent = errors.New("events: invalid event")

// Append records e in the outbox using tx, which must be a tenant transaction
// for e.OrganizationID (database.InTenantTx); row-level security rejects any
// other organization. ID and Version default to a new UUIDv7 and 1.
func Append(ctx context.Context, tx pgx.Tx, e Event) (Event, error) {
	if e.OrganizationID == uuid.Nil || e.AggregateID == uuid.Nil || e.Type == "" || e.AggregateType == "" {
		return Event{}, fmt.Errorf("%w: organization, aggregate and type are required", ErrInvalidEvent)
	}
	if e.ID == uuid.Nil {
		e.ID = ids.New()
	}
	if e.Version == 0 {
		e.Version = 1
	}
	if len(e.Data) == 0 {
		e.Data = json.RawMessage(`{}`)
	}
	err := eventsdb.New(tx).InsertOutboxEvent(ctx, eventsdb.InsertOutboxEventParams{
		ID:               e.ID,
		OrganizationID:   e.OrganizationID,
		EventType:        e.Type,
		EventVersion:     e.Version,
		AggregateType:    e.AggregateType,
		AggregateID:      e.AggregateID,
		AggregateVersion: e.AggregateVersion,
		Data:             e.Data,
		CorrelationID:    pgtype.Text{String: e.CorrelationID, Valid: e.CorrelationID != ""},
		CausationID:      e.CausationID,
	})
	if err != nil {
		return Event{}, fmt.Errorf("append %s event: %w", e.Type, err)
	}
	return e, nil
}

func fromRow(row eventsdb.OutboxEvent) Event {
	return Event{
		ID:               row.ID,
		Type:             row.EventType,
		Version:          row.EventVersion,
		OrganizationID:   row.OrganizationID,
		AggregateType:    row.AggregateType,
		AggregateID:      row.AggregateID,
		AggregateVersion: row.AggregateVersion,
		OccurredAt:       row.OccurredAt.Time,
		CorrelationID:    row.CorrelationID.String,
		CausationID:      row.CausationID,
		Data:             row.Data,
	}
}
