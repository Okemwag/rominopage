package lead

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/Okemwag/rominopage/backend/db/generated/crmdb"
	"github.com/Okemwag/rominopage/backend/db/generated/salesdb"
	"github.com/Okemwag/rominopage/backend/internal/audit"
	"github.com/Okemwag/rominopage/backend/internal/authorization"
	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/ids"
	"github.com/Okemwag/rominopage/backend/internal/tag"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type Source struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	Type     string    `json:"source_type"`
	IsSystem bool      `json:"is_system"`
	Active   bool      `json:"active"`
}

var sourceTypes = map[string]bool{"manual": true, "website": true, "whatsapp": true, "meta_lead_ads": true, "instagram_lead_ads": true,
	"phone": true, "email": true, "sms": true, "messenger": true, "instagram_dm": true, "referral": true, "walk_in": true,
	"import": true, "api": true, "qr_code": true, "other": true}

func (s *Service) ListSources(ctx context.Context, p authorization.Principal) ([]Source, error) {
	if err := p.Require(authorization.LeadRead); err != nil {
		return nil, err
	}
	var out []Source
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		rows, err := salesdb.New(tx).ListLeadSources(ctx, p.OrganizationID)
		for _, r := range rows {
			out = append(out, Source{ID: r.ID, Name: r.Name, Type: r.SourceType, IsSystem: r.IsSystem, Active: r.Active})
		}
		return err
	})
	return out, err
}

type SourceInput struct {
	Name   string `json:"name" validate:"required,max=100"`
	Type   string `json:"source_type"`
	Active *bool  `json:"active"`
}

func (s *Service) CreateSource(ctx context.Context, p authorization.Principal, in SourceInput) (Source, error) {
	if err := p.Require(authorization.OrganizationManage); err != nil {
		return Source{}, err
	}
	if in.Type == "" {
		in.Type = "other"
	}
	if !sourceTypes[in.Type] {
		return Source{}, apperr.Field("source_type", "Unknown source type.")
	}
	var out Source
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		r, err := salesdb.New(tx).InsertLeadSource(ctx, salesdb.InsertLeadSourceParams{ID: ids.New(), OrganizationID: p.OrganizationID, Name: strings.TrimSpace(in.Name), SourceType: in.Type})
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return apperr.Field("name", "A source with this name already exists.")
		}
		out = Source{ID: r.ID, Name: r.Name, Type: r.SourceType, Active: r.Active}
		return err
	})
	return out, err
}

func (s *Service) UpdateSource(ctx context.Context, p authorization.Principal, id uuid.UUID, in SourceInput) (Source, error) {
	if err := p.Require(authorization.OrganizationManage); err != nil {
		return Source{}, err
	}
	var out Source
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		q := salesdb.New(tx)
		cur, err := q.GetLeadSource(ctx, salesdb.GetLeadSourceParams{OrganizationID: p.OrganizationID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("Lead source not found.")
		}
		if err != nil {
			return err
		}
		active := cur.Active
		if in.Active != nil {
			active = *in.Active
		}
		r, err := q.UpdateLeadSource(ctx, salesdb.UpdateLeadSourceParams{OrganizationID: p.OrganizationID, ID: id, Name: strings.TrimSpace(in.Name), Active: active})
		out = Source{ID: r.ID, Name: r.Name, Type: r.SourceType, IsSystem: r.IsSystem, Active: r.Active}
		return err
	})
	return out, err
}

type QualificationResponse struct {
	Qualification
	Templates []string `json:"templates"`
}

func templateNames() []string {
	out := make([]string, 0, len(Frameworks))
	for k := range Frameworks {
		out = append(out, k)
	}
	return out
}

func (s *Service) GetQualification(ctx context.Context, p authorization.Principal) (QualificationResponse, error) {
	if err := p.Require(authorization.LeadRead); err != nil {
		return QualificationResponse{}, err
	}
	var out QualificationResponse
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		q, _, err := loadQualification(ctx, tx, p.OrganizationID)
		out = QualificationResponse{Qualification: q, Templates: templateNames()}
		return err
	})
	return out, err
}

type QualificationInput struct {
	Template string `json:"template"`
	*Qualification
}

// SetQualification replaces the framework from a template or a custom
// definition (organization.manage). Existing lead scores are unchanged until
// each lead is requalified.
func (s *Service) SetQualification(ctx context.Context, p authorization.Principal, in QualificationInput) (QualificationResponse, error) {
	if err := p.Require(authorization.OrganizationManage); err != nil {
		return QualificationResponse{}, err
	}
	var q Qualification
	switch {
	case in.Template != "":
		t, ok := Frameworks[in.Template]
		if !ok {
			return QualificationResponse{}, apperr.Field("template", "Unknown template.")
		}
		q = t
	case in.Qualification != nil:
		q = *in.Qualification
		if q.Framework == "" {
			q.Framework = "custom"
		}
	default:
		return QualificationResponse{}, apperr.Field("template", "Choose a template or define criteria.")
	}
	if err := q.validate(); err != nil {
		return QualificationResponse{}, err
	}
	raw, _ := json.Marshal(q)
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "UPDATE organizations SET settings = jsonb_set(settings, '{lead_qualification}', $2::jsonb), updated_at = now() WHERE id = $1",
			p.OrganizationID, raw); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{OrganizationID: p.OrganizationID, ActorType: audit.ActorUser, ActorID: p.UserID,
			Action: "lead.qualification_configured", ResourceType: "organization", ResourceID: p.OrganizationID})
	})
	return QualificationResponse{Qualification: q, Templates: templateNames()}, err
}

type StatusChange struct {
	PreviousStatus *string   `json:"previous_status"`
	NewStatus      string    `json:"new_status"`
	ChangedBy      *string   `json:"changed_by_name"`
	Reason         *string   `json:"reason"`
	ChangedAt      time.Time `json:"changed_at"`
}

type Assignment struct {
	PreviousName *string    `json:"previous_name"`
	AssignedID   *uuid.UUID `json:"assigned_membership_id"`
	AssignedName *string    `json:"assigned_name"`
	TeamID       *uuid.UUID `json:"assigned_team_id"`
	Reason       string     `json:"reason"`
	AssignedBy   *string    `json:"assigned_by_name"`
	AssignedAt   time.Time  `json:"assigned_at"`
}

func (s *Service) StatusHistory(ctx context.Context, p authorization.Principal, id uuid.UUID) ([]StatusChange, error) {
	var out []StatusChange
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		if _, err := access(ctx, tx, p, id, authorization.LeadRead, false); err != nil {
			return err
		}
		rows, err := salesdb.New(tx).LeadStatusHistory(ctx, salesdb.LeadStatusHistoryParams{OrganizationID: p.OrganizationID, LeadID: id})
		for _, r := range rows {
			out = append(out, StatusChange{PreviousStatus: textPtr(r.PreviousStatus), NewStatus: r.NewStatus, ChangedBy: textPtr(r.ChangedByName), Reason: textPtr(r.Reason), ChangedAt: r.ChangedAt.Time})
		}
		return err
	})
	return out, err
}

func (s *Service) AssignmentHistory(ctx context.Context, p authorization.Principal, id uuid.UUID) ([]Assignment, error) {
	var out []Assignment
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		if _, err := access(ctx, tx, p, id, authorization.LeadRead, false); err != nil {
			return err
		}
		rows, err := salesdb.New(tx).LeadAssignmentHistory(ctx, salesdb.LeadAssignmentHistoryParams{OrganizationID: p.OrganizationID, LeadID: id})
		for _, r := range rows {
			out = append(out, Assignment{PreviousName: textPtr(r.PreviousName), AssignedID: uuidPtr(r.AssignedMembershipID), AssignedName: textPtr(r.AssignedName),
				TeamID: uuidPtr(r.AssignedTeamID), Reason: r.Reason, AssignedBy: textPtr(r.AssignedByName), AssignedAt: r.AssignedAt.Time})
		}
		return err
	})
	return out, err
}

func (s *Service) AddTag(ctx context.Context, p authorization.Principal, id uuid.UUID, name string) (tag.Tag, error) {
	var out tag.Tag
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		if _, err := access(ctx, tx, p, id, authorization.LeadUpdate, false); err != nil {
			return err
		}
		t, err := tag.Ensure(ctx, tx, p.OrganizationID, name)
		if err != nil {
			return err
		}
		out = t
		return crmdb.New(tx).TagLead(ctx, crmdb.TagLeadParams{OrganizationID: p.OrganizationID, LeadID: id, TagID: t.ID})
	})
	return out, err
}

func (s *Service) RemoveTag(ctx context.Context, p authorization.Principal, id, tagID uuid.UUID) error {
	return database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		if _, err := access(ctx, tx, p, id, authorization.LeadUpdate, false); err != nil {
			return err
		}
		return crmdb.New(tx).UntagLead(ctx, crmdb.UntagLeadParams{OrganizationID: p.OrganizationID, LeadID: id, TagID: tagID})
	})
}
