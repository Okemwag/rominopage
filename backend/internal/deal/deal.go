// Package deal owns sales opportunities, stage transitions and forecasting
// (M05; B§7.4; A§11).
package deal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Okemwag/rominopage/backend/db/generated/salesdb"
	"github.com/Okemwag/rominopage/backend/internal/activity"
	"github.com/Okemwag/rominopage/backend/internal/audit"
	"github.com/Okemwag/rominopage/backend/internal/authorization"
	"github.com/Okemwag/rominopage/backend/internal/contact"
	"github.com/Okemwag/rominopage/backend/internal/customfield"
	"github.com/Okemwag/rominopage/backend/internal/pipeline"
	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/events"
	"github.com/Okemwag/rominopage/backend/internal/platform/ids"
	"github.com/Okemwag/rominopage/backend/internal/platform/money"
	"github.com/Okemwag/rominopage/backend/internal/platform/pagination"
	"github.com/Okemwag/rominopage/backend/internal/platform/requestinfo"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Deal struct {
	ID                uuid.UUID      `json:"id"`
	Title             string         `json:"title"`
	Description       *string        `json:"description"`
	ContactID         uuid.UUID      `json:"contact_id"`
	ContactName       string         `json:"contact_name,omitempty"`
	CompanyID         *uuid.UUID     `json:"company_id"`
	LeadID            *uuid.UUID     `json:"lead_id"`
	PipelineID        uuid.UUID      `json:"pipeline_id"`
	PipelineName      string         `json:"pipeline_name,omitempty"`
	StageID           uuid.UUID      `json:"stage_id"`
	StageName         string         `json:"stage_name,omitempty"`
	OwnerMembershipID *uuid.UUID     `json:"owner_membership_id"`
	OwnerName         *string        `json:"owner_name,omitempty"`
	OwnerTeamID       *uuid.UUID     `json:"owner_team_id"`
	ValueMinor        money.Minor    `json:"value_minor"`
	Currency          string         `json:"currency"`
	Probability       int16          `json:"probability"`
	ProbabilityManual bool           `json:"probability_manual"`
	WeightedMinor     money.Minor    `json:"weighted_minor"`
	ExpectedCloseDate *string        `json:"expected_close_date"`
	Status            string         `json:"status"`
	ClosedAt          *time.Time     `json:"closed_at"`
	WinReason         *string        `json:"win_reason"`
	LossReason        *string        `json:"loss_reason"`
	Competitors       *string        `json:"competitors"`
	CustomFields      map[string]any `json:"custom_fields"`
	StageEnteredAt    time.Time      `json:"stage_entered_at"`
	IsStagnant        bool           `json:"is_stagnant"`
	Version           int32          `json:"version"`
	CreatedAt         time.Time      `json:"created_at"`
	UpdatedAt         time.Time      `json:"updated_at"`
	DeletedAt         *time.Time     `json:"deleted_at"`
}

var ErrNotFound = apperr.NotFound("Deal not found.")

type Service struct{ Pool *pgxpool.Pool }

type CreateInput struct {
	Title             string         `json:"title" validate:"required,max=200"`
	Description       *string        `json:"description" validate:"omitempty,max=5000"`
	ContactID         uuid.UUID      `json:"contact_id" validate:"required"`
	CompanyID         *uuid.UUID     `json:"company_id"`
	PipelineID        *uuid.UUID     `json:"pipeline_id"`
	StageID           *uuid.UUID     `json:"stage_id"`
	OwnerMembershipID *uuid.UUID     `json:"owner_membership_id"`
	OwnerTeamID       *uuid.UUID     `json:"owner_team_id"`
	ValueMinor        money.Minor    `json:"value_minor"`
	Currency          string         `json:"currency" validate:"omitempty,len=3"`
	Probability       *int16         `json:"probability" validate:"omitempty,min=0,max=100"`
	ExpectedCloseDate *string        `json:"expected_close_date"`
	CustomFields      map[string]any `json:"custom_fields"`
	// LeadID is set by lead conversion only.
	LeadID *uuid.UUID `json:"-"`
}

func parseDate(s *string) (pgtype.Date, error) {
	if s == nil || *s == "" {
		return pgtype.Date{}, nil
	}
	t, err := time.Parse("2006-01-02", *s)
	if err != nil {
		return pgtype.Date{}, apperr.Field("expected_close_date", "Use a date like 2026-12-31.")
	}
	return pgtype.Date{Time: t, Valid: true}, nil
}

func orgCurrency(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) (string, error) {
	var c string
	err := tx.QueryRow(ctx, "SELECT currency FROM organizations WHERE id = $1", orgID).Scan(&c)
	return c, err
}

// resolveStage picks the pipeline and stage, defaulting to the default
// pipeline's first open stage.
func resolveStage(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, pipelineID, stageID *uuid.UUID) (salesdb.PipelineStage, error) {
	q := salesdb.New(tx)
	if stageID != nil {
		st, err := q.GetStageForShare(ctx, salesdb.GetStageForShareParams{OrganizationID: orgID, ID: *stageID})
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && pipelineID != nil && st.PipelineID != *pipelineID) {
			return st, apperr.Field("stage_id", "Unknown stage for this pipeline.")
		}
		return st, err
	}
	var pid uuid.UUID
	if pipelineID != nil {
		pid = *pipelineID
	} else {
		p, err := q.DefaultPipeline(ctx, orgID)
		if errors.Is(err, pgx.ErrNoRows) {
			return salesdb.PipelineStage{}, apperr.Conflict("Create a pipeline first.")
		}
		if err != nil {
			return salesdb.PipelineStage{}, err
		}
		pid = p.ID
	}
	stages, err := q.ListStages(ctx, salesdb.ListStagesParams{OrganizationID: orgID, PipelineID: pid})
	if err != nil {
		return salesdb.PipelineStage{}, err
	}
	for _, st := range stages {
		if st.StageType == "open" {
			// Share-lock it so a concurrent stage delete waits for this deal.
			return q.GetStageForShare(ctx, salesdb.GetStageForShareParams{OrganizationID: orgID, ID: st.ID})
		}
	}
	return salesdb.PipelineStage{}, apperr.Field("pipeline_id", "Unknown pipeline, or it has no open stage.")
}

// CreateTx creates a deal inside an existing tenant transaction.
func (s *Service) CreateTx(ctx context.Context, tx pgx.Tx, p authorization.Principal, in CreateInput) (Deal, error) {
	if err := p.Require(authorization.DealCreate); err != nil {
		return Deal{}, err
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return Deal{}, apperr.Field("title", "Enter a deal name.")
	}
	if in.ValueMinor < 0 {
		return Deal{}, apperr.Field("value_minor", "Value can't be negative.")
	}
	if _, err := contact.AccessibleTx(ctx, tx, p, in.ContactID); err != nil {
		return Deal{}, apperr.Field("contact_id", "Unknown contact.")
	}
	stage, err := resolveStage(ctx, tx, p.OrganizationID, in.PipelineID, in.StageID)
	if err != nil {
		return Deal{}, err
	}
	if stage.StageType != "open" {
		return Deal{}, apperr.Field("stage_id", "New deals start in an open stage.")
	}
	currency := strings.ToUpper(in.Currency)
	if currency == "" {
		if currency, err = orgCurrency(ctx, tx, p.OrganizationID); err != nil {
			return Deal{}, err
		}
	}
	if !money.ValidCurrency(currency) {
		return Deal{}, apperr.Field("currency", "Use a three-letter ISO currency code.")
	}
	date, err := parseDate(in.ExpectedCloseDate)
	if err != nil {
		return Deal{}, err
	}
	owner := in.OwnerMembershipID
	if owner == nil {
		owner = &p.MembershipID
	}
	if err := contact.CheckOwner(ctx, tx, p, authorization.DealUpdate, owner, in.OwnerTeamID); err != nil {
		return Deal{}, err
	}
	fields, err := customfield.Validate(ctx, tx, p.OrganizationID, "deal", in.CustomFields, false)
	if err != nil {
		return Deal{}, err
	}
	fj, _ := json.Marshal(fields)
	prob := pgtype.Int2{}
	if in.Probability != nil {
		prob = pgtype.Int2{Int16: *in.Probability, Valid: true}
	}
	row, err := salesdb.New(tx).InsertDeal(ctx, salesdb.InsertDealParams{ID: ids.New(), OrganizationID: p.OrganizationID, ContactID: in.ContactID,
		CompanyID: nullUUID(in.CompanyID), LeadID: nullUUID(in.LeadID), PipelineID: stage.PipelineID, StageID: stage.ID,
		OwnerMembershipID: nullUUID(owner), OwnerTeamID: nullUUID(in.OwnerTeamID), Title: title, Description: text(in.Description),
		ValueMinor: int64(in.ValueMinor), Currency: currency, Probability: prob, ExpectedCloseDate: date, Status: "open", CustomFields: fj})
	if err := contact.FKError(err); err != nil {
		return Deal{}, err
	}
	q := salesdb.New(tx)
	if err := q.InsertStageHistory(ctx, salesdb.InsertStageHistoryParams{ID: ids.New(), OrganizationID: p.OrganizationID, DealID: row.ID,
		ToStageID: stage.ID, ToStatus: "open", ChangedBy: uuid.NullUUID{UUID: p.MembershipID, Valid: true}, Reason: pgtype.Text{String: "created", Valid: true}}); err != nil {
		return Deal{}, err
	}
	if err := activity.Record(ctx, tx, activity.Entry{OrganizationID: p.OrganizationID, ActorID: p.MembershipID, DealID: row.ID, ContactID: in.ContactID,
		LeadID: deref(in.LeadID), Type: "deal.created", Description: "Deal created in " + stage.Name}); err != nil {
		return Deal{}, err
	}
	if _, err := events.Append(ctx, tx, events.Event{OrganizationID: p.OrganizationID, Type: "deal.created", AggregateType: "deal", AggregateID: row.ID,
		AggregateVersion: row.Version, CorrelationID: requestinfo.From(ctx).RequestID,
		Data: mustJSON(map[string]any{"contact_id": in.ContactID, "pipeline_id": stage.PipelineID, "stage_id": stage.ID, "lead_id": in.LeadID})}); err != nil {
		return Deal{}, err
	}
	return s.load(ctx, tx, p.OrganizationID, row.ID)
}

func (s *Service) Create(ctx context.Context, p authorization.Principal, in CreateInput) (Deal, error) {
	var out Deal
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		var err error
		out, err = s.CreateTx(ctx, tx, p, in)
		return err
	})
	return out, err
}

func (s *Service) load(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID) (Deal, error) {
	q := salesdb.New(tx)
	row, err := q.GetDeal(ctx, salesdb.GetDealParams{OrganizationID: orgID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return Deal{}, ErrNotFound
	}
	if err != nil {
		return Deal{}, err
	}
	st, err := q.GetStage(ctx, salesdb.GetStageParams{OrganizationID: orgID, ID: row.StageID})
	if err != nil {
		return Deal{}, err
	}
	d := fromRow(row, st.Probability, st.RottingDays)
	d.StageName = st.Name
	var ownerName pgtype.Text
	_ = tx.QueryRow(ctx, `SELECT c.display_name, p.name, u.full_name FROM contacts c, pipelines p
		LEFT JOIN memberships m ON m.organization_id = p.organization_id AND m.id = $4
		LEFT JOIN users u ON u.id = m.user_id
		WHERE c.organization_id = $1 AND c.id = $2 AND p.organization_id = $1 AND p.id = $3`,
		orgID, row.ContactID, row.PipelineID, row.OwnerMembershipID).Scan(&d.ContactName, &d.PipelineName, &ownerName)
	d.OwnerName = textPtr(ownerName)
	return d, nil
}

// access loads a deal and enforces record scope.
func access(ctx context.Context, tx pgx.Tx, p authorization.Principal, id uuid.UUID, perm string, lock bool) (salesdb.Deal, error) {
	vis, err := authorization.VisibilityFor(ctx, tx, p, perm)
	if err != nil {
		return salesdb.Deal{}, err
	}
	q := salesdb.New(tx)
	var row salesdb.Deal
	if lock {
		row, err = q.LockDeal(ctx, salesdb.LockDealParams{OrganizationID: p.OrganizationID, ID: id})
	} else {
		row, err = q.GetDeal(ctx, salesdb.GetDealParams{OrganizationID: p.OrganizationID, ID: id})
	}
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !vis.Allows(row.OwnerMembershipID, row.OwnerTeamID)) {
		return salesdb.Deal{}, ErrNotFound
	}
	return row, err
}

func (s *Service) Get(ctx context.Context, p authorization.Principal, id uuid.UUID) (Deal, error) {
	var out Deal
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		var err error
		out, err = s.GetTx(ctx, tx, p, id)
		return err
	})
	return out, err
}

// GetTx reads a deal inside the caller's tenant transaction.
func (s *Service) GetTx(ctx context.Context, tx pgx.Tx, p authorization.Principal, id uuid.UUID) (Deal, error) {
	if _, err := access(ctx, tx, p, id, authorization.DealRead, false); err != nil {
		return Deal{}, err
	}
	return s.load(ctx, tx, p.OrganizationID, id)
}

// LoadConvertedTx returns the deal a lead was converted into, without a
// visibility check: replaying a conversion the caller was allowed to perform
// must return the same deal even when it's owned by a colleague.
func (s *Service) LoadConvertedTx(ctx context.Context, tx pgx.Tx, p authorization.Principal, id uuid.UUID) (Deal, error) {
	return s.load(ctx, tx, p.OrganizationID, id)
}

type UpdateInput struct {
	ExpectedVersion   int32          `json:"expected_version" validate:"required,min=1"`
	Title             *string        `json:"title" validate:"omitempty,max=200"`
	Description       *string        `json:"description" validate:"omitempty,max=5000"`
	ContactID         *uuid.UUID     `json:"contact_id"`
	CompanyID         *uuid.UUID     `json:"company_id"`
	ClearCompany      bool           `json:"clear_company"`
	OwnerMembershipID *uuid.UUID     `json:"owner_membership_id"`
	OwnerTeamID       *uuid.UUID     `json:"owner_team_id"`
	ValueMinor        *money.Minor   `json:"value_minor"`
	Currency          *string        `json:"currency" validate:"omitempty,len=3"`
	Probability       *int16         `json:"probability" validate:"omitempty,min=0,max=100"`
	ClearProbability  bool           `json:"clear_probability"`
	ExpectedCloseDate *string        `json:"expected_close_date"`
	Competitors       *string        `json:"competitors" validate:"omitempty,max=1000"`
	CustomFields      map[string]any `json:"custom_fields"`
}

func (s *Service) Update(ctx context.Context, p authorization.Principal, id uuid.UUID, in UpdateInput) (Deal, error) {
	var out Deal
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		row, err := access(ctx, tx, p, id, authorization.DealUpdate, false)
		if err != nil {
			return err
		}
		title := row.Title
		if in.Title != nil {
			if title = strings.TrimSpace(*in.Title); title == "" {
				return apperr.Field("title", "Enter a deal name.")
			}
		}
		contactID := row.ContactID
		if in.ContactID != nil && *in.ContactID != row.ContactID {
			if _, err := contact.AccessibleTx(ctx, tx, p, *in.ContactID); err != nil {
				return apperr.Field("contact_id", "Unknown contact.")
			}
			contactID = *in.ContactID
		}
		company := row.CompanyID
		if in.CompanyID != nil {
			company = nullUUID(in.CompanyID)
		} else if in.ClearCompany {
			company = uuid.NullUUID{}
		}
		owner, team := row.OwnerMembershipID, row.OwnerTeamID
		if in.OwnerMembershipID != nil && (!owner.Valid || owner.UUID != *in.OwnerMembershipID) {
			if err := contact.CheckOwner(ctx, tx, p, authorization.DealUpdate, in.OwnerMembershipID, nil); err != nil {
				return err
			}
			owner = nullUUID(in.OwnerMembershipID)
		}
		if in.OwnerTeamID != nil && (!team.Valid || team.UUID != *in.OwnerTeamID) {
			// Same scope rule as owners (and as leads): no pushing deals into another team's view.
			if err := contact.CheckOwner(ctx, tx, p, authorization.DealUpdate, nil, in.OwnerTeamID); err != nil {
				return err
			}
			team = nullUUID(in.OwnerTeamID)
		}
		value := row.ValueMinor
		if in.ValueMinor != nil {
			if *in.ValueMinor < 0 {
				return apperr.Field("value_minor", "Value can't be negative.")
			}
			value = int64(*in.ValueMinor)
		}
		currency := row.Currency
		if in.Currency != nil {
			if currency = strings.ToUpper(*in.Currency); !money.ValidCurrency(currency) {
				return apperr.Field("currency", "Use a three-letter ISO currency code.")
			}
		}
		prob := row.Probability
		if in.Probability != nil {
			prob = pgtype.Int2{Int16: *in.Probability, Valid: true}
		} else if in.ClearProbability {
			prob = pgtype.Int2{}
		}
		date := row.ExpectedCloseDate
		if in.ExpectedCloseDate != nil {
			if date, err = parseDate(in.ExpectedCloseDate); err != nil {
				return err
			}
		}
		fields := customfield.Merge(row.CustomFields, nil)
		if in.CustomFields != nil {
			clean, err := customfield.Validate(ctx, tx, p.OrganizationID, "deal", in.CustomFields, true)
			if err != nil {
				return err
			}
			fields = customfield.Merge(row.CustomFields, clean)
		}
		fj, _ := json.Marshal(fields)
		desc := row.Description
		if in.Description != nil {
			desc = text(in.Description)
		}
		comp := row.Competitors
		if in.Competitors != nil {
			comp = text(in.Competitors)
		}
		updated, err := salesdb.New(tx).UpdateDeal(ctx, salesdb.UpdateDealParams{OrganizationID: p.OrganizationID, ID: id, ExpectedVersion: in.ExpectedVersion,
			ContactID: contactID, CompanyID: company, OwnerMembershipID: owner, OwnerTeamID: team, Title: title, Description: desc,
			ValueMinor: value, Currency: currency, Probability: prob, ExpectedCloseDate: date, Competitors: comp, CustomFields: fj})
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.VersionConflict
		}
		if err := contact.FKError(err); err != nil {
			return err
		}
		if owner != row.OwnerMembershipID {
			if err := audit.Record(ctx, tx, audit.Entry{OrganizationID: p.OrganizationID, ActorType: audit.ActorUser, ActorID: p.UserID,
				Action: "deal.reassigned", ResourceType: "deal", ResourceID: id}); err != nil {
				return err
			}
		}
		if err := activity.Record(ctx, tx, activity.Entry{OrganizationID: p.OrganizationID, ActorID: p.MembershipID, DealID: id, ContactID: contactID,
			Type: "deal.updated", Description: "Deal updated"}); err != nil {
			return err
		}
		if _, err := events.Append(ctx, tx, events.Event{OrganizationID: p.OrganizationID, Type: "deal.updated", AggregateType: "deal",
			AggregateID: id, AggregateVersion: updated.Version}); err != nil {
			return err
		}
		out, err = s.load(ctx, tx, p.OrganizationID, id)
		return err
	})
	return out, err
}

type MoveInput struct {
	StageID         uuid.UUID `json:"target_stage_id" validate:"required"`
	ExpectedVersion int32     `json:"expected_version" validate:"required,min=1"`
	Reason          string    `json:"reason" validate:"max=500"`
	WinReason       string    `json:"win_reason" validate:"max=200"`
	LossReason      string    `json:"loss_reason" validate:"max=200"`
}

// Move transitions a deal to a stage (PIP-003/005/009/011). Moving into a won
// or lost stage closes the deal and needs deal.close; leaving one reopens it.
// A stale expected_version returns 409 VERSION_CONFLICT (T008).
func (s *Service) Move(ctx context.Context, p authorization.Principal, id uuid.UUID, in MoveInput) (Deal, error) {
	var out Deal
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		row, err := access(ctx, tx, p, id, authorization.DealUpdate, true)
		if err != nil {
			return err
		}
		if row.DeletedAt.Valid {
			return apperr.Conflict("Restore this deal before moving it.")
		}
		if row.Version != in.ExpectedVersion {
			return apperr.VersionConflict
		}
		q := salesdb.New(tx)
		target, err := q.GetStageForShare(ctx, salesdb.GetStageForShareParams{OrganizationID: p.OrganizationID, ID: in.StageID})
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.Field("target_stage_id", "Unknown stage.")
		}
		if err != nil {
			return err
		}
		from, err := q.GetStage(ctx, salesdb.GetStageParams{OrganizationID: p.OrganizationID, ID: row.StageID})
		if err != nil {
			return err
		}
		newStatus := map[string]string{"open": "open", "won": "won", "lost": "lost"}[target.StageType]
		if newStatus != row.Status && !p.Can(authorization.DealClose) {
			return apperr.Forbidden("You can't close or reopen deals.")
		}
		if err := checkRequired(row, target); err != nil {
			return err
		}
		win, loss := row.WinReason, row.LossReason
		closedAt := row.ClosedAt
		switch {
		case newStatus == "won" && row.Status != "won":
			win, loss, closedAt = text(&in.WinReason), pgtype.Text{}, pgtype.Timestamptz{Time: time.Now(), Valid: true}
		case newStatus == "lost" && row.Status != "lost":
			if strings.TrimSpace(in.LossReason) == "" {
				return apperr.Field("loss_reason", "Say why this deal was lost.")
			}
			win, loss, closedAt = pgtype.Text{}, text(&in.LossReason), pgtype.Timestamptz{Time: time.Now(), Valid: true}
		case newStatus == "open":
			win, loss, closedAt = pgtype.Text{}, pgtype.Text{}, pgtype.Timestamptz{}
		}
		updated, err := q.MoveDeal(ctx, salesdb.MoveDealParams{OrganizationID: p.OrganizationID, ID: id, ExpectedVersion: in.ExpectedVersion,
			PipelineID: target.PipelineID, StageID: target.ID, Status: newStatus, ClosedAt: closedAt, WinReason: win, LossReason: loss})
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.VersionConflict
		}
		if err != nil {
			return err
		}
		if err := q.InsertStageHistory(ctx, salesdb.InsertStageHistoryParams{ID: ids.New(), OrganizationID: p.OrganizationID, DealID: id,
			FromStageID: uuid.NullUUID{UUID: from.ID, Valid: true}, ToStageID: target.ID, FromStatus: pgtype.Text{String: row.Status, Valid: true},
			ToStatus: newStatus, ChangedBy: uuid.NullUUID{UUID: p.MembershipID, Valid: true}, Reason: text(&in.Reason)}); err != nil {
			return err
		}
		desc := fmt.Sprintf("Moved from %s to %s", from.Name, target.Name)
		eventType := "deal.stage_changed"
		switch {
		case newStatus == "won" && row.Status != "won":
			eventType, desc = "deal.won", "Deal won"
		case newStatus == "lost" && row.Status != "lost":
			eventType, desc = "deal.lost", "Deal lost: "+in.LossReason
		case newStatus == "open" && row.Status != "open":
			eventType, desc = "deal.reopened", "Deal reopened in "+target.Name
		}
		if err := activity.Record(ctx, tx, activity.Entry{OrganizationID: p.OrganizationID, ActorID: p.MembershipID, DealID: id, ContactID: row.ContactID,
			Type: eventType, Description: desc, Metadata: map[string]any{"from_stage_id": from.ID, "to_stage_id": target.ID}}); err != nil {
			return err
		}
		if eventType != "deal.stage_changed" {
			if err := audit.Record(ctx, tx, audit.Entry{OrganizationID: p.OrganizationID, ActorType: audit.ActorUser, ActorID: p.UserID,
				Action: eventType, ResourceType: "deal", ResourceID: id, Changes: map[string]audit.Change{"status": {Before: row.Status, After: newStatus}}}); err != nil {
				return err
			}
			if newStatus == "won" {
				// A won deal makes the contact a customer (or repeat customer).
				if _, err := tx.Exec(ctx, `UPDATE contacts SET lifecycle_status = CASE WHEN lifecycle_status IN ('customer','repeat_customer')
					THEN 'repeat_customer' ELSE 'customer' END, updated_at = now() WHERE organization_id = $1 AND id = $2`, p.OrganizationID, row.ContactID); err != nil {
					return err
				}
			}
		}
		if _, err := events.Append(ctx, tx, events.Event{OrganizationID: p.OrganizationID, Type: "deal.stage_changed", AggregateType: "deal",
			AggregateID: id, AggregateVersion: updated.Version, Data: mustJSON(map[string]any{"from_stage_id": from.ID, "to_stage_id": target.ID, "status": newStatus})}); err != nil {
			return err
		}
		if eventType != "deal.stage_changed" {
			if _, err := events.Append(ctx, tx, events.Event{OrganizationID: p.OrganizationID, Type: eventType, AggregateType: "deal",
				AggregateID: id, AggregateVersion: updated.Version}); err != nil {
				return err
			}
		}
		out, err = s.load(ctx, tx, p.OrganizationID, id)
		return err
	})
	return out, err
}

// checkRequired enforces a stage's required fields before entry (PIP-005).
func checkRequired(d salesdb.Deal, target salesdb.PipelineStage) error {
	var fields []string
	_ = json.Unmarshal(target.RequiredFields, &fields)
	custom := map[string]any{}
	_ = json.Unmarshal(d.CustomFields, &custom)
	for _, f := range fields {
		missing := false
		switch f {
		case "value_minor":
			missing = d.ValueMinor <= 0
		case "expected_close_date":
			missing = !d.ExpectedCloseDate.Valid
		case "company_id":
			missing = !d.CompanyID.Valid
		case "description":
			missing = !d.Description.Valid
		default:
			if key, ok := strings.CutPrefix(f, "custom_fields."); ok {
				_, has := custom[key]
				missing = !has
			}
		}
		if missing {
			return apperr.Field(f, fmt.Sprintf("Fill in %s before moving to %s.", strings.TrimPrefix(f, "custom_fields."), target.Name))
		}
	}
	return nil
}

// Close marks a deal won or lost by moving it to the pipeline's matching stage.
func (s *Service) Close(ctx context.Context, p authorization.Principal, id uuid.UUID, outcome string, version int32, reason string) (Deal, error) {
	var target uuid.UUID
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		row, err := access(ctx, tx, p, id, authorization.DealUpdate, false)
		if err != nil {
			return err
		}
		stages, err := salesdb.New(tx).ListStages(ctx, salesdb.ListStagesParams{OrganizationID: p.OrganizationID, PipelineID: row.PipelineID})
		if err != nil {
			return err
		}
		for _, st := range stages {
			if st.StageType == outcome {
				target = st.ID
				return nil
			}
		}
		return apperr.Conflict(fmt.Sprintf("This pipeline has no %s stage.", outcome))
	})
	if err != nil {
		return Deal{}, err
	}
	in := MoveInput{StageID: target, ExpectedVersion: version}
	if outcome == "won" {
		in.WinReason = reason
	} else {
		in.LossReason = reason
	}
	return s.Move(ctx, p, id, in)
}

// Reopen moves a closed deal back to the pipeline's first open stage (PIP-014).
func (s *Service) Reopen(ctx context.Context, p authorization.Principal, id uuid.UUID, version int32) (Deal, error) {
	var target uuid.UUID
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		row, err := access(ctx, tx, p, id, authorization.DealUpdate, false)
		if err != nil {
			return err
		}
		if row.Status == "open" {
			return apperr.Conflict("This deal is already open.")
		}
		st, err := resolveStage(ctx, tx, p.OrganizationID, &row.PipelineID, nil)
		target = st.ID
		return err
	})
	if err != nil {
		return Deal{}, err
	}
	return s.Move(ctx, p, id, MoveInput{StageID: target, ExpectedVersion: version, Reason: "reopened"})
}

func (s *Service) SetDeleted(ctx context.Context, p authorization.Principal, id uuid.UUID, deleted bool) (Deal, error) {
	var out Deal
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		if _, err := access(ctx, tx, p, id, authorization.DealUpdate, true); err != nil {
			return err
		}
		at := pgtype.Timestamptz{}
		action := "deal.restored"
		if deleted {
			at, action = pgtype.Timestamptz{Time: time.Now(), Valid: true}, "deal.deleted"
		}
		if _, err := salesdb.New(tx).SetDealDeleted(ctx, salesdb.SetDealDeletedParams{OrganizationID: p.OrganizationID, ID: id, DeletedAt: at}); err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Entry{OrganizationID: p.OrganizationID, ActorType: audit.ActorUser, ActorID: p.UserID,
			Action: action, ResourceType: "deal", ResourceID: id}); err != nil {
			return err
		}
		var err error
		out, err = s.load(ctx, tx, p.OrganizationID, id)
		return err
	})
	return out, err
}

type HistoryEntry struct {
	FromStageID   *uuid.UUID `json:"from_stage_id"`
	FromStageName *string    `json:"from_stage_name"`
	ToStageID     uuid.UUID  `json:"to_stage_id"`
	ToStageName   string     `json:"to_stage_name"`
	FromStatus    *string    `json:"from_status"`
	ToStatus      string     `json:"to_status"`
	ChangedBy     *string    `json:"changed_by_name"`
	Reason        *string    `json:"reason"`
	ChangedAt     time.Time  `json:"changed_at"`
}

func (s *Service) History(ctx context.Context, p authorization.Principal, id uuid.UUID) ([]HistoryEntry, error) {
	var out []HistoryEntry
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		if _, err := access(ctx, tx, p, id, authorization.DealRead, false); err != nil {
			return err
		}
		rows, err := salesdb.New(tx).StageHistory(ctx, salesdb.StageHistoryParams{OrganizationID: p.OrganizationID, DealID: id})
		for _, r := range rows {
			e := HistoryEntry{ToStageID: r.ToStageID, ToStageName: r.ToStageName, ToStatus: r.ToStatus, ChangedAt: r.ChangedAt.Time,
				FromStageName: textPtr(r.FromStageName), FromStatus: textPtr(r.FromStatus), ChangedBy: textPtr(r.ChangedByName), Reason: textPtr(r.Reason)}
			if r.FromStageID.Valid {
				e.FromStageID = &r.FromStageID.UUID
			}
			out = append(out, e)
		}
		return err
	})
	return out, err
}

type ListFilter struct {
	PipelineID, StageID, OwnerID, ContactID, CompanyID *uuid.UUID
	Status, Query                                      string
	MinValue                                           *int64
	Deleted                                            bool
}

func (s *Service) List(ctx context.Context, p authorization.Principal, f ListFilter, page pagination.Params) ([]Deal, string, error) {
	var out []Deal
	var next string
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		vis, err := authorization.VisibilityFor(ctx, tx, p, authorization.DealRead)
		if err != nil {
			return err
		}
		params := salesdb.ListDealsParams{OrganizationID: p.OrganizationID, Deleted: f.Deleted, AllVisible: vis.All, OwnerIds: vis.Owners(),
			TeamIds: vis.Teams(), PipelineID: nullUUID(f.PipelineID), StageID: nullUUID(f.StageID), OwnerMembershipID: nullUUID(f.OwnerID),
			ContactID: nullUUID(f.ContactID), CompanyID: nullUUID(f.CompanyID), RowLimit: int32(page.Limit + 1)}
		if f.Status != "" {
			params.Status = pgtype.Text{String: f.Status, Valid: true}
		}
		if q := strings.TrimSpace(f.Query); q != "" {
			params.Q = pgtype.Text{String: q, Valid: true}
		}
		if f.MinValue != nil {
			params.MinValue = pgtype.Int8{Int64: *f.MinValue, Valid: true}
		}
		if page.Cursor != nil {
			params.AfterCreatedAt = pgtype.Timestamptz{Time: page.Cursor.At, Valid: true}
			params.AfterID = uuid.NullUUID{UUID: page.Cursor.ID, Valid: true}
		}
		rows, err := salesdb.New(tx).ListDeals(ctx, params)
		if err != nil {
			return err
		}
		if len(rows) > page.Limit {
			last := rows[page.Limit-1]
			next = pagination.Encode(pagination.Cursor{Kind: "deals", At: last.CreatedAt.Time, ID: last.ID})
			rows = rows[:page.Limit]
		}
		for _, r := range rows {
			d := fromRow(salesdb.Deal{ID: r.ID, OrganizationID: r.OrganizationID, ContactID: r.ContactID, CompanyID: r.CompanyID, LeadID: r.LeadID,
				PipelineID: r.PipelineID, StageID: r.StageID, OwnerMembershipID: r.OwnerMembershipID, OwnerTeamID: r.OwnerTeamID, Title: r.Title,
				Description: r.Description, ValueMinor: r.ValueMinor, Currency: r.Currency, Probability: r.Probability,
				ExpectedCloseDate: r.ExpectedCloseDate, Status: r.Status, ClosedAt: r.ClosedAt, WinReason: r.WinReason, LossReason: r.LossReason,
				Competitors: r.Competitors, CustomFields: r.CustomFields, StageEnteredAt: r.StageEnteredAt, LastActivityAt: r.LastActivityAt,
				Version: r.Version, DeletedAt: r.DeletedAt, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}, r.StageProbability, r.RottingDays)
			d.ContactName, d.StageName, d.PipelineName, d.OwnerName = r.ContactName, r.StageName, r.PipelineName, textPtr(r.OwnerName)
			out = append(out, d)
		}
		return nil
	})
	return out, next, err
}

// Board is the kanban view of one pipeline with per-stage totals (B§7.4).
type Board struct {
	Pipeline pipeline.Pipeline `json:"pipeline"`
	Columns  []Column          `json:"columns"`
	Totals   []Total           `json:"totals"`
}

type Column struct {
	Stage  pipeline.Stage `json:"stage"`
	Deals  []Deal         `json:"deals"`
	Totals []Total        `json:"totals"`
}

// Total is a sum in one currency; currencies are never added together.
type Total struct {
	Currency      string      `json:"currency"`
	DealCount     int         `json:"deal_count"`
	ValueMinor    money.Minor `json:"value_minor"`
	WeightedMinor money.Minor `json:"weighted_minor"`
}

func addTotal(ts []Total, d Deal) []Total {
	for i := range ts {
		if ts[i].Currency == d.Currency {
			ts[i].DealCount++
			ts[i].ValueMinor += d.ValueMinor
			ts[i].WeightedMinor += d.WeightedMinor
			return ts
		}
	}
	return append(ts, Total{Currency: d.Currency, DealCount: 1, ValueMinor: d.ValueMinor, WeightedMinor: d.WeightedMinor})
}

func (s *Service) Board(ctx context.Context, p authorization.Principal, pipelineID uuid.UUID, owner *uuid.UUID) (Board, error) {
	var out Board
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		vis, err := authorization.VisibilityFor(ctx, tx, p, authorization.DealRead)
		if err != nil {
			return err
		}
		q := salesdb.New(tx)
		pl, err := q.GetPipeline(ctx, salesdb.GetPipelineParams{OrganizationID: p.OrganizationID, ID: pipelineID})
		if errors.Is(err, pgx.ErrNoRows) {
			return pipeline.ErrNotFound
		}
		if err != nil {
			return err
		}
		stages, err := q.ListStages(ctx, salesdb.ListStagesParams{OrganizationID: p.OrganizationID, PipelineID: pipelineID})
		if err != nil {
			return err
		}
		rows, err := q.BoardDeals(ctx, salesdb.BoardDealsParams{OrganizationID: p.OrganizationID, PipelineID: pipelineID, AllVisible: vis.All,
			OwnerIds: vis.Owners(), TeamIds: vis.Teams(), OwnerMembershipID: nullUUID(owner)})
		if err != nil {
			return err
		}
		out.Pipeline = pipelineFrom(pl, stages)
		byStage := map[uuid.UUID]int{}
		for i, st := range stages {
			byStage[st.ID] = i
			out.Columns = append(out.Columns, Column{Stage: pipeline.ToStage(st), Deals: []Deal{}, Totals: []Total{}})
		}
		for _, r := range rows {
			i, ok := byStage[r.StageID]
			if !ok {
				continue
			}
			st := stages[i]
			d := fromRow(salesdb.Deal{ID: r.ID, OrganizationID: r.OrganizationID, ContactID: r.ContactID, CompanyID: r.CompanyID, LeadID: r.LeadID,
				PipelineID: r.PipelineID, StageID: r.StageID, OwnerMembershipID: r.OwnerMembershipID, OwnerTeamID: r.OwnerTeamID, Title: r.Title,
				Description: r.Description, ValueMinor: r.ValueMinor, Currency: r.Currency, Probability: r.Probability,
				ExpectedCloseDate: r.ExpectedCloseDate, Status: r.Status, ClosedAt: r.ClosedAt, WinReason: r.WinReason, LossReason: r.LossReason,
				Competitors: r.Competitors, CustomFields: r.CustomFields, StageEnteredAt: r.StageEnteredAt, LastActivityAt: r.LastActivityAt,
				Version: r.Version, DeletedAt: r.DeletedAt, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}, st.Probability, st.RottingDays)
			d.ContactName, d.StageName, d.OwnerName = r.ContactName, st.Name, textPtr(r.OwnerName)
			col := &out.Columns[i]
			col.Deals = append(col.Deals, d)
			col.Totals = addTotal(col.Totals, d)
			if d.Status == "open" {
				out.Totals = addTotal(out.Totals, d)
			}
		}
		if out.Totals == nil {
			out.Totals = []Total{}
		}
		return nil
	})
	return out, err
}

// Forecast is the weighted open pipeline per currency (B§7.4: E(R) = Σ VᵢPᵢ).
func (s *Service) Forecast(ctx context.Context, p authorization.Principal, pipelineID *uuid.UUID) ([]Total, error) {
	var out []Total
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		vis, err := authorization.VisibilityFor(ctx, tx, p, authorization.DealRead)
		if err != nil {
			return err
		}
		rows, err := salesdb.New(tx).Forecast(ctx, salesdb.ForecastParams{OrganizationID: p.OrganizationID, PipelineID: nullUUID(pipelineID),
			AllVisible: vis.All, OwnerIds: vis.Owners(), TeamIds: vis.Teams()})
		for _, r := range rows {
			out = append(out, Total{Currency: r.Currency, DealCount: int(r.DealCount), ValueMinor: money.Minor(r.ValueMinor), WeightedMinor: money.Minor(r.WeightedMinor)})
		}
		if out == nil {
			out = []Total{}
		}
		return err
	})
	return out, err
}

func pipelineFrom(row salesdb.Pipeline, stages []salesdb.PipelineStage) pipeline.Pipeline {
	p := pipeline.Pipeline{ID: row.ID, Name: row.Name, Description: row.Description, IsDefault: row.IsDefault, IsActive: row.IsActive,
		Version: row.Version, CreatedAt: row.CreatedAt.Time, Stages: []pipeline.Stage{}}
	_ = json.Unmarshal(row.Configuration, &p.Config)
	for _, st := range stages {
		p.Stages = append(p.Stages, pipeline.ToStage(st))
	}
	return p
}

func fromRow(r salesdb.Deal, stageProbability int16, rotting pgtype.Int4) Deal {
	d := Deal{ID: r.ID, Title: r.Title, Description: textPtr(r.Description), ContactID: r.ContactID, CompanyID: uuidPtr(r.CompanyID),
		LeadID: uuidPtr(r.LeadID), PipelineID: r.PipelineID, StageID: r.StageID, OwnerMembershipID: uuidPtr(r.OwnerMembershipID),
		OwnerTeamID: uuidPtr(r.OwnerTeamID), ValueMinor: money.Minor(r.ValueMinor), Currency: r.Currency, Status: r.Status,
		WinReason: textPtr(r.WinReason), LossReason: textPtr(r.LossReason), Competitors: textPtr(r.Competitors),
		StageEnteredAt: r.StageEnteredAt.Time, Version: r.Version, CreatedAt: r.CreatedAt.Time, UpdatedAt: r.UpdatedAt.Time, CustomFields: map[string]any{}}
	_ = json.Unmarshal(r.CustomFields, &d.CustomFields)
	d.Probability = stageProbability
	if r.Probability.Valid {
		d.Probability, d.ProbabilityManual = r.Probability.Int16, true
	}
	if r.Status == "open" {
		d.WeightedMinor = money.Minor(r.ValueMinor * int64(d.Probability) / 100)
	} else if r.Status == "won" {
		d.WeightedMinor = money.Minor(r.ValueMinor)
	}
	if r.ExpectedCloseDate.Valid {
		s := r.ExpectedCloseDate.Time.Format("2006-01-02")
		d.ExpectedCloseDate = &s
	}
	if r.ClosedAt.Valid {
		t := r.ClosedAt.Time
		d.ClosedAt = &t
	}
	if r.DeletedAt.Valid {
		t := r.DeletedAt.Time
		d.DeletedAt = &t
	}
	if rotting.Valid && r.Status == "open" {
		d.IsStagnant = time.Since(r.StageEnteredAt.Time) > time.Duration(rotting.Int32)*24*time.Hour
	}
	return d
}

func text(s *string) pgtype.Text {
	if s == nil || strings.TrimSpace(*s) == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: strings.TrimSpace(*s), Valid: true}
}

func textPtr(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	s := t.String
	return &s
}

func nullUUID(id *uuid.UUID) uuid.NullUUID {
	if id == nil || *id == uuid.Nil {
		return uuid.NullUUID{}
	}
	return uuid.NullUUID{UUID: *id, Valid: true}
}

func uuidPtr(n uuid.NullUUID) *uuid.UUID {
	if !n.Valid {
		return nil
	}
	id := n.UUID
	return &id
}

func deref(id *uuid.UUID) uuid.UUID {
	if id == nil {
		return uuid.Nil
	}
	return *id
}

func mustJSON(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}
