// Package activity owns the CRM timeline: system-recorded activities and
// user notes on contacts, companies, leads and deals (CON-010, B§7.2).
package activity

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Okemwag/rominopage/backend/db/generated/activitydb"
	"github.com/Okemwag/rominopage/backend/internal/authorization"
	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/Okemwag/rominopage/backend/internal/platform/ids"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// Entry is one system activity. At least one subject ID must be set.
type Entry struct {
	OrganizationID uuid.UUID
	ActorID        uuid.UUID // membership; uuid.Nil for system
	ContactID      uuid.UUID
	CompanyID      uuid.UUID
	LeadID         uuid.UUID
	DealID         uuid.UUID
	Type           string // e.g. "lead.created", "deal.stage_changed"
	Description    string
	Metadata       map[string]any
	OccurredAt     time.Time
}

// Record appends an activity inside the caller's transaction.
func Record(ctx context.Context, tx pgx.Tx, e Entry) error {
	meta := []byte("{}")
	if len(e.Metadata) > 0 {
		var err error
		if meta, err = json.Marshal(e.Metadata); err != nil {
			return err
		}
	}
	at := e.OccurredAt
	if at.IsZero() {
		at = time.Now()
	}
	err := activitydb.New(tx).InsertActivity(ctx, activitydb.InsertActivityParams{
		ID: ids.New(), OrganizationID: e.OrganizationID, ActorMembershipID: null(e.ActorID),
		ContactID: null(e.ContactID), CompanyID: null(e.CompanyID), LeadID: null(e.LeadID), DealID: null(e.DealID),
		ActivityType: e.Type, Description: e.Description, Metadata: meta, OccurredAt: pgtype.Timestamptz{Time: at, Valid: true},
	})
	if err != nil {
		return fmt.Errorf("record activity %s: %w", e.Type, err)
	}
	return nil
}

func null(id uuid.UUID) uuid.NullUUID { return uuid.NullUUID{UUID: id, Valid: id != uuid.Nil} }

// Entity types that carry a timeline.
const (
	EntityContact = "contact"
	EntityCompany = "company"
	EntityLead    = "lead"
	EntityDeal    = "deal"
)

var entityPermissions = map[string][2]string{
	EntityContact: {authorization.ContactRead, authorization.ContactUpdate},
	EntityCompany: {authorization.ContactRead, authorization.ContactUpdate},
	EntityLead:    {authorization.LeadRead, authorization.LeadUpdate},
	EntityDeal:    {authorization.DealRead, authorization.DealUpdate},
}

var entityTables = map[string]string{
	EntityContact: "SELECT owner_membership_id, owner_team_id FROM contacts WHERE organization_id = $1 AND id = $2 AND deleted_at IS NULL",
	EntityCompany: "SELECT owner_membership_id, NULL::uuid FROM companies WHERE organization_id = $1 AND id = $2 AND deleted_at IS NULL",
	EntityLead:    "SELECT owner_membership_id, owner_team_id FROM leads WHERE organization_id = $1 AND id = $2 AND deleted_at IS NULL",
	EntityDeal:    "SELECT owner_membership_id, owner_team_id FROM deals WHERE organization_id = $1 AND id = $2 AND deleted_at IS NULL",
}

var ErrEntityNotFound = apperr.NotFound("Record not found.")

// CheckAccess verifies the principal may read (write=false) or update
// (write=true) the entity, honouring record scope. Hidden records are 404.
func CheckAccess(ctx context.Context, tx pgx.Tx, p authorization.Principal, entityType string, id uuid.UUID, write bool) error {
	perms, ok := entityPermissions[entityType]
	if !ok {
		return apperr.Field("entity_type", "Use contact, company, lead or deal.")
	}
	perm := perms[0]
	if write {
		perm = perms[1]
	}
	vis, err := authorization.VisibilityFor(ctx, tx, p, perm)
	if err != nil {
		return err
	}
	var owner, team uuid.NullUUID
	err = tx.QueryRow(ctx, entityTables[entityType], p.OrganizationID, id).Scan(&owner, &team)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrEntityNotFound
	}
	if err != nil {
		return err
	}
	if entityType == EntityCompany && !vis.All {
		// Companies are shared directory records; contact.read at any scope sees them.
		return nil
	}
	if !vis.Allows(owner, team) {
		return ErrEntityNotFound
	}
	return nil
}

// TimelineItem is an activity or a note.
type TimelineItem struct {
	ID         uuid.UUID      `json:"id"`
	Kind       string         `json:"kind"` // activity | note
	Type       string         `json:"type"`
	Body       string         `json:"body"`
	Metadata   map[string]any `json:"metadata"`
	ActorID    *uuid.UUID     `json:"actor_membership_id"`
	ActorName  *string        `json:"actor_name"`
	OccurredAt time.Time      `json:"occurred_at"`
	Version    int32          `json:"version,omitempty"`
}

func normalizeBody(body string) (string, error) {
	body = strings.TrimSpace(body)
	if body == "" || len(body) > 10000 {
		return "", apperr.Field("body", "Notes must be 1–10,000 characters.")
	}
	return body, nil
}
