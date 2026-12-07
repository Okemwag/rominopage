// Package audit records append-only audit events (SPEC §12, B§30.7, M14).
// Records are written inside the caller's transaction so an audited change
// and its audit row commit together.
package audit

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/Okemwag/rominopage/backend/db/generated/auditdb"
	"github.com/Okemwag/rominopage/backend/internal/platform/ids"
	"github.com/Okemwag/rominopage/backend/internal/platform/requestinfo"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type ActorType string

const (
	ActorUser   ActorType = "user"
	ActorSystem ActorType = "system"
)

// Change is a before/after pair. Never put secrets, tokens or message bodies here.
type Change struct {
	Before any `json:"before"`
	After  any `json:"after"`
}

type Entry struct {
	OrganizationID uuid.UUID // uuid.Nil for user-level events
	ActorType      ActorType
	ActorID        uuid.UUID
	Action         string // e.g. "organization.created"
	ResourceType   string
	ResourceID     uuid.UUID
	Changes        map[string]Change
}

// Record appends e using tx. Request ID, IP and user agent come from ctx.
func Record(ctx context.Context, tx pgx.Tx, e Entry) error {
	changes := []byte("{}")
	if len(e.Changes) > 0 {
		var err error
		if changes, err = json.Marshal(e.Changes); err != nil {
			return fmt.Errorf("encode audit changes: %w", err)
		}
	}
	info := requestinfo.From(ctx)
	err := auditdb.New(tx).InsertAuditLog(ctx, auditdb.InsertAuditLogParams{
		ID:             ids.New(),
		OrganizationID: nullable(e.OrganizationID),
		ActorType:      string(e.ActorType),
		ActorID:        nullable(e.ActorID),
		Action:         e.Action,
		ResourceType:   e.ResourceType,
		ResourceID:     nullable(e.ResourceID),
		Changes:        changes,
		RequestID:      pgtype.Text{String: info.RequestID, Valid: info.RequestID != ""},
		IpAddress:      info.IP,
		UserAgent:      pgtype.Text{String: info.UserAgent, Valid: info.UserAgent != ""},
	})
	if err != nil {
		return fmt.Errorf("record audit %s: %w", e.Action, err)
	}
	return nil
}

func nullable(id uuid.UUID) uuid.NullUUID {
	return uuid.NullUUID{UUID: id, Valid: id != uuid.Nil}
}
