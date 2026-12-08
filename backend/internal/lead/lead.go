package lead

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Okemwag/rominopage/backend/internal/assignment"
	"github.com/Okemwag/rominopage/backend/internal/platform/jobs"
	"strings"
	"time"

	"github.com/Okemwag/rominopage/backend/db/generated/crmdb"
	"github.com/Okemwag/rominopage/backend/db/generated/salesdb"
	"github.com/Okemwag/rominopage/backend/internal/activity"
	"github.com/Okemwag/rominopage/backend/internal/audit"
	"github.com/Okemwag/rominopage/backend/internal/authorization"
	"github.com/Okemwag/rominopage/backend/internal/contact"
	"github.com/Okemwag/rominopage/backend/internal/customfield"
	"github.com/Okemwag/rominopage/backend/internal/deal"
	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/events"
	"github.com/Okemwag/rominopage/backend/internal/platform/ids"
	"github.com/Okemwag/rominopage/backend/internal/platform/money"
	"github.com/Okemwag/rominopage/backend/internal/platform/pagination"
	"github.com/Okemwag/rominopage/backend/internal/platform/requestinfo"
	"github.com/Okemwag/rominopage/backend/internal/tag"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Lead struct {
	ID                     uuid.UUID      `json:"id"`
	Title                  string         `json:"title"`
	Description            *string        `json:"description"`
	ContactID              uuid.UUID      `json:"contact_id"`
	ContactName            string         `json:"contact_name,omitempty"`
	CompanyID              *uuid.UUID     `json:"company_id"`
	SourceID               *uuid.UUID     `json:"source_id"`
	SourceName             *string        `json:"source_name,omitempty"`
	SourceType             *string        `json:"source_type,omitempty"`
	OwnerMembershipID      *uuid.UUID     `json:"owner_membership_id"`
	OwnerName              *string        `json:"owner_name,omitempty"`
	OwnerTeamID            *uuid.UUID     `json:"owner_team_id"`
	Status                 string         `json:"status"`
	Priority               string         `json:"priority"`
	Temperature            string         `json:"temperature"`
	Score                  int16          `json:"score"`
	BudgetMinor            *money.Minor   `json:"budget_minor"`
	Currency               string         `json:"currency"`
	ProductInterest        *string        `json:"product_interest"`
	Requirements           *string        `json:"requirements"`
	PurchaseTimeframe      *string        `json:"purchase_timeframe"`
	NextAction             *string        `json:"next_action"`
	NextFollowUpAt         *time.Time     `json:"next_follow_up_at"`
	QualificationData      map[string]any `json:"qualification_data"`
	CustomFields           map[string]any `json:"custom_fields"`
	DisqualificationReason *string        `json:"disqualification_reason"`
	FirstResponseAt        *time.Time     `json:"first_response_at"`
	QualifiedAt            *time.Time     `json:"qualified_at"`
	ConvertedAt            *time.Time     `json:"converted_at"`
	ConvertedDealID        *uuid.UUID     `json:"converted_deal_id"`
	// Where the lead came from (form, ad, campaign, UTM tags); set by integrations.
	Attribution map[string]string `json:"attribution"`
	// First-response deadline from the assignment rule, and when it was missed.
	SLADueAt      *time.Time `json:"sla_due_at"`
	SLABreachedAt *time.Time `json:"sla_breached_at"`
	Tags          []tag.Tag  `json:"tags,omitempty"`
	Version       int32      `json:"version"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
	DeletedAt     *time.Time `json:"deleted_at"`
}

var (
	ErrNotFound   = apperr.NotFound("Lead not found.")
	priorities    = map[string]bool{"low": true, "normal": true, "high": true, "urgent": true}
	timeframes    = map[string]bool{"immediate": true, "within_30_days": true, "within_90_days": true, "within_6_months": true, "later": true, "unknown": true}
	manualTargets = map[string]map[string]bool{
		"new":         {"assigned": true, "contacted": true, "qualifying": true, "unqualified": true},
		"assigned":    {"new": true, "contacted": true, "qualifying": true, "unqualified": true},
		"contacted":   {"qualifying": true, "unqualified": true},
		"qualifying":  {"contacted": true, "unqualified": true},
		"qualified":   {"qualifying": true, "unqualified": true},
		"unqualified": {"contacted": true, "qualifying": true},
	}
)

type Service struct {
	Pool     *pgxpool.Pool
	Contacts *contact.Service
	Deals    *deal.Service
	Jobs     jobs.Inserter
}

// CreateInput accepts an existing contact_id or inline contact details that go
// through identity resolution (B§15.6).
type CreateInput struct {
	Title             string               `json:"title" validate:"required,max=200"`
	Description       *string              `json:"description" validate:"omitempty,max=5000"`
	ContactID         *uuid.UUID           `json:"contact_id"`
	Contact           *contact.CreateInput `json:"contact"`
	CompanyID         *uuid.UUID           `json:"company_id"`
	SourceID          *uuid.UUID           `json:"source_id"`
	SourceType        string               `json:"source_type"`
	OwnerMembershipID *uuid.UUID           `json:"owner_membership_id"`
	OwnerTeamID       *uuid.UUID           `json:"owner_team_id"`
	Unassigned        bool                 `json:"unassigned"`
	Priority          string               `json:"priority"`
	BudgetMinor       *money.Minor         `json:"budget_minor"`
	Currency          string               `json:"currency" validate:"omitempty,len=3"`
	ProductInterest   *string              `json:"product_interest" validate:"omitempty,max=200"`
	Requirements      *string              `json:"requirements" validate:"omitempty,max=5000"`
	PurchaseTimeframe *string              `json:"purchase_timeframe"`
	NextAction        *string              `json:"next_action" validate:"omitempty,max=500"`
	NextFollowUpAt    *time.Time           `json:"next_follow_up_at"`
	QualificationData map[string]any       `json:"qualification_data"`
	CustomFields      map[string]any       `json:"custom_fields"`
	Tags              []string             `json:"tags" validate:"max=20"`
	// AutoAssign hands the lead to the assignment rules instead of an owner.
	AutoAssign bool `json:"auto_assign"`
	// Attribution is set by integrations and public forms, never by clients.
	Attribution map[string]string `json:"-"`
}

type CreateResult struct {
	Lead           Lead `json:"lead"`
	ContactCreated bool `json:"contact_created"`
}

func (s *Service) Create(ctx context.Context, p authorization.Principal, in CreateInput) (CreateResult, error) {
	var out CreateResult
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		var err error
		out, err = s.CreateTx(ctx, tx, p, in)
		return err
	})
	return out, err
}

// CreateTx creates a lead inside an existing tenant transaction (imports).
func (s *Service) CreateTx(ctx context.Context, tx pgx.Tx, p authorization.Principal, in CreateInput) (CreateResult, error) {
	if err := p.Require(authorization.LeadCreate); err != nil {
		return CreateResult{}, err
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return CreateResult{}, apperr.Field("title", "Describe what the customer is interested in.")
	}
	if in.Priority == "" {
		in.Priority = "normal"
	}
	if !priorities[in.Priority] {
		return CreateResult{}, apperr.Field("priority", "Use low, normal, high or urgent.")
	}
	if in.PurchaseTimeframe != nil && !timeframes[*in.PurchaseTimeframe] {
		return CreateResult{}, apperr.Field("purchase_timeframe", "Unknown timeframe.")
	}
	q := salesdb.New(tx)
	var res CreateResult
	var contactID uuid.UUID
	switch {
	case in.ContactID != nil:
		if _, err := contact.AccessibleTx(ctx, tx, p, *in.ContactID); err != nil {
			return CreateResult{}, apperr.Field("contact_id", "Unknown contact.")
		}
		contactID = *in.ContactID
	case in.Contact != nil:
		c, created, err := s.Contacts.ResolveOrCreate(ctx, tx, p, *in.Contact)
		if err != nil {
			return CreateResult{}, err
		}
		contactID, res.ContactCreated = c.ID, created
	default:
		return CreateResult{}, apperr.Field("contact_id", "Choose a contact or enter the customer's details.")
	}
	sourceID := in.SourceID
	if sourceID == nil {
		st := in.SourceType
		if st == "" {
			st = "manual"
		}
		src, err := q.LeadSourceByType(ctx, salesdb.LeadSourceByTypeParams{OrganizationID: p.OrganizationID, SourceType: st})
		if err == nil {
			sourceID = &src.ID
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return CreateResult{}, err
		}
	}
	// Integrations and public forms always go through the rules; members
	// opt in with auto_assign (B§7.3, ADR 0007 §2).
	autoAssign := in.AutoAssign || (p.IsSystem() && in.OwnerMembershipID == nil && in.OwnerTeamID == nil)
	if autoAssign && (in.OwnerMembershipID != nil || in.OwnerTeamID != nil) {
		return CreateResult{}, apperr.Field("auto_assign", "Choose an owner or automatic assignment, not both.")
	}
	if in.AutoAssign && !p.IsSystem() {
		// Rules hand the lead to someone else, which is assigning.
		if err := p.Require(authorization.LeadAssign); err != nil {
			return CreateResult{}, err
		}
	}
	var picked assignment.Result
	owner := in.OwnerMembershipID
	switch {
	case autoAssign:
		srcType := in.SourceType
		if sourceID != nil {
			if err := tx.QueryRow(ctx, "SELECT source_type FROM lead_sources WHERE organization_id = $1 AND id = $2", p.OrganizationID, *sourceID).Scan(&srcType); err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return CreateResult{}, fmt.Errorf("lead source type: %w", err)
			}
		}
		if srcType == "" {
			srcType = "manual"
		}
		var err error
		if picked, err = assignment.Pick(ctx, tx, p.OrganizationID, assignment.Lead{SourceType: srcType, Priority: in.Priority}); err != nil {
			return CreateResult{}, err
		}
		if picked.Owner.Valid {
			owner = &picked.Owner.UUID
		}
	case owner == nil && !in.Unassigned && !p.IsSystem():
		owner = &p.MembershipID
	}
	if !autoAssign && (owner != nil || in.OwnerTeamID != nil) {
		if err := contact.CheckOwner(ctx, tx, p, authorization.LeadUpdate, owner, in.OwnerTeamID); err != nil {
			return CreateResult{}, err
		}
		if (owner != nil && *owner != p.MembershipID) || in.OwnerTeamID != nil {
			if err := p.Require(authorization.LeadAssign); err != nil {
				return CreateResult{}, err
			}
		}
	}
	qual, _, err := loadQualification(ctx, tx, p.OrganizationID)
	if err != nil {
		return CreateResult{}, err
	}
	qdata, err := qual.Clean(in.QualificationData)
	if err != nil {
		return CreateResult{}, err
	}
	score, temp := qual.Score(qdata)
	fields, err := customfield.Validate(ctx, tx, p.OrganizationID, "lead", in.CustomFields, p.IsSystem())
	if err != nil {
		return CreateResult{}, err
	}
	currency := strings.ToUpper(in.Currency)
	if currency == "" {
		_ = tx.QueryRow(ctx, "SELECT currency FROM organizations WHERE id = $1", p.OrganizationID).Scan(&currency)
	}
	if !money.ValidCurrency(currency) {
		return CreateResult{}, apperr.Field("currency", "Use a three-letter ISO currency code.")
	}
	status := "new"
	if owner != nil {
		status = "assigned"
	}
	qj, _ := json.Marshal(qdata)
	fj, _ := json.Marshal(fields)
	if in.Attribution == nil {
		in.Attribution = map[string]string{}
	}
	attr, _ := json.Marshal(in.Attribution)
	budget := pgtype.Int8{}
	if in.BudgetMinor != nil {
		if *in.BudgetMinor < 0 {
			return CreateResult{}, apperr.Field("budget_minor", "Budget can't be negative.")
		}
		budget = pgtype.Int8{Int64: int64(*in.BudgetMinor), Valid: true}
	}
	follow := pgtype.Timestamptz{}
	if in.NextFollowUpAt != nil {
		follow = pgtype.Timestamptz{Time: *in.NextFollowUpAt, Valid: true}
	}
	row, err := q.InsertLead(ctx, salesdb.InsertLeadParams{ID: ids.New(), OrganizationID: p.OrganizationID, ContactID: contactID,
		CompanyID: nullUUID(in.CompanyID), SourceID: nullUUID(sourceID), Title: title, Description: text(in.Description),
		OwnerMembershipID: nullUUID(owner), OwnerTeamID: nullUUID(in.OwnerTeamID), Status: status, Priority: in.Priority, Temperature: temp,
		Score: score, BudgetMinor: budget, Currency: currency, ProductInterest: text(in.ProductInterest), Requirements: text(in.Requirements),
		PurchaseTimeframe: text(in.PurchaseTimeframe), NextAction: text(in.NextAction), NextFollowUpAt: follow, QualificationData: qj, CustomFields: fj,
		AssignmentRuleID: picked.RuleID, SlaDueAt: picked.SLADueAt, Attribution: attr})
	if err := contact.FKError(err); err != nil {
		return CreateResult{}, err
	}
	if err := q.InsertLeadStatusHistory(ctx, salesdb.InsertLeadStatusHistoryParams{ID: ids.New(), OrganizationID: p.OrganizationID, LeadID: row.ID,
		NewStatus: status, ChangedBy: p.Actor(), Reason: pgtype.Text{String: "created", Valid: true}}); err != nil {
		return CreateResult{}, err
	}
	if owner != nil || in.OwnerTeamID != nil {
		reason := "manual"
		if autoAssign {
			reason = "rule:" + picked.RuleName
		}
		if err := q.InsertLeadAssignment(ctx, salesdb.InsertLeadAssignmentParams{ID: ids.New(), OrganizationID: p.OrganizationID, LeadID: row.ID,
			AssignedMembershipID: nullUUID(owner), AssignedTeamID: nullUUID(in.OwnerTeamID), Reason: reason,
			AssignedBy: p.Actor()}); err != nil {
			return CreateResult{}, err
		}
	}
	if autoAssign {
		if err := s.afterAutoAssign(ctx, tx, p, row.ID, title, picked); err != nil {
			return CreateResult{}, err
		}
	}
	cq := crmdb.New(tx)
	for _, name := range in.Tags {
		t, err := tag.Ensure(ctx, tx, p.OrganizationID, name)
		if err != nil {
			return CreateResult{}, err
		}
		if err := cq.TagLead(ctx, crmdb.TagLeadParams{OrganizationID: p.OrganizationID, LeadID: row.ID, TagID: t.ID}); err != nil {
			return CreateResult{}, err
		}
	}
	// A new inquiry moves a prospect into active engagement.
	if _, err := tx.Exec(ctx, "UPDATE contacts SET lifecycle_status = 'engaged', updated_at = now() WHERE organization_id = $1 AND id = $2 AND lifecycle_status IN ('prospect', 'inactive')", p.OrganizationID, contactID); err != nil {
		return CreateResult{}, err
	}
	if err := activity.Record(ctx, tx, activity.Entry{OrganizationID: p.OrganizationID, ActorID: p.MembershipID, LeadID: row.ID, ContactID: contactID,
		Type: "lead.created", Description: "Lead created"}); err != nil {
		return CreateResult{}, err
	}
	if _, err := events.Append(ctx, tx, events.Event{OrganizationID: p.OrganizationID, Type: "lead.created", AggregateType: "lead", AggregateID: row.ID,
		AggregateVersion: row.Version, CorrelationID: requestinfo.From(ctx).RequestID,
		Data: mustJSON(map[string]any{"contact_id": contactID, "source_id": sourceID, "owner_membership_id": owner})}); err != nil {
		return CreateResult{}, err
	}
	res.Lead, err = s.load(ctx, tx, p.OrganizationID, row.ID)
	return res, err
}

// afterAutoAssign tells the new owner, starts the SLA timer, or, when no
// member was free, alerts the people who assign leads.
func (s *Service) afterAutoAssign(ctx context.Context, tx pgx.Tx, p authorization.Principal, leadID uuid.UUID, title string, picked assignment.Result) error {
	if !picked.Owner.Valid {
		body := "No assignment rule matched this lead. Assign it to someone."
		if picked.Matched {
			body = "Everyone in \"" + picked.RuleName + "\" is unavailable or at capacity. Assign it to someone."
		}
		return assignment.NotifyAssigners(ctx, tx, p.OrganizationID, leadID, "lead.unassigned", "Unassigned lead: "+title, body, "unassigned:"+leadID.String())
	}
	if picked.Owner.UUID != p.MembershipID {
		if err := assignment.Notify(ctx, tx, p.OrganizationID, picked.Owner.UUID, leadID, "lead.assigned", "New lead: "+title,
			"Assigned to you by "+picked.RuleName+".", "assigned:"+leadID.String()); err != nil {
			return err
		}
	}
	return assignment.ScheduleSLA(ctx, tx, s.Jobs, p.OrganizationID, leadID, picked.SLADueAt)
}

func (s *Service) load(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID) (Lead, error) {
	row, err := salesdb.New(tx).GetLead(ctx, salesdb.GetLeadParams{OrganizationID: orgID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return Lead{}, ErrNotFound
	}
	if err != nil {
		return Lead{}, err
	}
	l := fromRow(row)
	var srcName, srcType, owner pgtype.Text
	_ = tx.QueryRow(ctx, `SELECT c.display_name, s.name, s.source_type, u.full_name
		FROM contacts c
		LEFT JOIN lead_sources s ON s.organization_id = c.organization_id AND s.id = $3
		LEFT JOIN memberships m ON m.organization_id = c.organization_id AND m.id = $4
		LEFT JOIN users u ON u.id = m.user_id
		WHERE c.organization_id = $1 AND c.id = $2`, orgID, row.ContactID, row.SourceID, row.OwnerMembershipID).Scan(&l.ContactName, &srcName, &srcType, &owner)
	l.SourceName, l.SourceType, l.OwnerName = textPtr(srcName), textPtr(srcType), textPtr(owner)
	tags, err := crmdb.New(tx).LeadTags(ctx, crmdb.LeadTagsParams{OrganizationID: orgID, LeadID: id})
	if err != nil {
		return Lead{}, err
	}
	l.Tags = tag.FromRows(tags)
	return l, nil
}

func access(ctx context.Context, tx pgx.Tx, p authorization.Principal, id uuid.UUID, perm string, lock bool) (salesdb.Lead, error) {
	vis, err := authorization.VisibilityFor(ctx, tx, p, perm)
	if err != nil {
		return salesdb.Lead{}, err
	}
	q := salesdb.New(tx)
	var row salesdb.Lead
	if lock {
		row, err = q.LockLead(ctx, salesdb.LockLeadParams{OrganizationID: p.OrganizationID, ID: id})
	} else {
		row, err = q.GetLead(ctx, salesdb.GetLeadParams{OrganizationID: p.OrganizationID, ID: id})
	}
	// Managers who can assign also see the unassigned queue.
	unassignedVisible := !row.OwnerMembershipID.Valid && !row.OwnerTeamID.Valid && p.Can(authorization.LeadAssign)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !vis.Allows(row.OwnerMembershipID, row.OwnerTeamID) && !unassignedVisible) {
		return salesdb.Lead{}, ErrNotFound
	}
	return row, err
}

func (s *Service) Get(ctx context.Context, p authorization.Principal, id uuid.UUID) (Lead, error) {
	var out Lead
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		if _, err := access(ctx, tx, p, id, authorization.LeadRead, false); err != nil {
			return err
		}
		var err error
		out, err = s.load(ctx, tx, p.OrganizationID, id)
		return err
	})
	return out, err
}

type ListFilter struct {
	Status, Temperature, Priority, Query string
	SourceID, OwnerID, ContactID, TagID  *uuid.UUID
	Unassigned, Deleted                  bool
	FollowUpDue                          bool
	// SourceType filters by channel (website, meta_lead_ads …); SLABreached
	// keeps leads still waiting after their first-response time.
	SourceType  string
	SLABreached bool
}

func (s *Service) List(ctx context.Context, p authorization.Principal, f ListFilter, page pagination.Params) ([]Lead, string, error) {
	var out []Lead
	var next string
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		vis, err := authorization.VisibilityFor(ctx, tx, p, authorization.LeadRead)
		if err != nil {
			return err
		}
		params := salesdb.ListLeadsParams{OrganizationID: p.OrganizationID, Deleted: f.Deleted, AllVisible: vis.All, OwnerIds: vis.Owners(),
			TeamIds: vis.Teams(), IncludeUnassigned: p.Can(authorization.LeadAssign), SourceID: nullUUID(f.SourceID),
			OwnerMembershipID: nullUUID(f.OwnerID), Unassigned: f.Unassigned, ContactID: nullUUID(f.ContactID), TagID: nullUUID(f.TagID),
			RowLimit: int32(page.Limit + 1), SlaBreached: f.SLABreached}
		if f.SourceType != "" {
			params.SourceType = pgtype.Text{String: f.SourceType, Valid: true}
		}
		for v, dst := range map[string]*pgtype.Text{f.Status: &params.Status, f.Temperature: &params.Temperature, f.Priority: &params.Priority, strings.TrimSpace(f.Query): &params.Q} {
			if v != "" {
				*dst = pgtype.Text{String: v, Valid: true}
			}
		}
		if f.FollowUpDue {
			params.FollowUpBefore = pgtype.Timestamptz{Time: time.Now(), Valid: true}
		}
		if page.Cursor != nil {
			params.AfterCreatedAt = pgtype.Timestamptz{Time: page.Cursor.At, Valid: true}
			params.AfterID = uuid.NullUUID{UUID: page.Cursor.ID, Valid: true}
		}
		rows, err := salesdb.New(tx).ListLeads(ctx, params)
		if err != nil {
			return err
		}
		if len(rows) > page.Limit {
			last := rows[page.Limit-1]
			next = pagination.Encode(pagination.Cursor{Kind: "leads", At: last.CreatedAt.Time, ID: last.ID})
			rows = rows[:page.Limit]
		}
		for _, r := range rows {
			l := fromRow(salesdb.Lead{ID: r.ID, OrganizationID: r.OrganizationID, ContactID: r.ContactID, CompanyID: r.CompanyID, SourceID: r.SourceID,
				Title: r.Title, Description: r.Description, OwnerMembershipID: r.OwnerMembershipID, OwnerTeamID: r.OwnerTeamID, Status: r.Status,
				Priority: r.Priority, Temperature: r.Temperature, Score: r.Score, BudgetMinor: r.BudgetMinor, Currency: r.Currency,
				ProductInterest: r.ProductInterest, Requirements: r.Requirements, PurchaseTimeframe: r.PurchaseTimeframe, NextAction: r.NextAction,
				NextFollowUpAt: r.NextFollowUpAt, QualificationData: r.QualificationData, CustomFields: r.CustomFields,
				DisqualificationReason: r.DisqualificationReason, FirstResponseAt: r.FirstResponseAt, LastActivityAt: r.LastActivityAt,
				QualifiedAt: r.QualifiedAt, ConvertedAt: r.ConvertedAt, ConvertedDealID: r.ConvertedDealID, Version: r.Version,
				DeletedAt: r.DeletedAt, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
				AssignmentRuleID: r.AssignmentRuleID, SlaDueAt: r.SlaDueAt, SlaBreachedAt: r.SlaBreachedAt, Attribution: r.Attribution})
			l.ContactName, l.SourceName, l.SourceType, l.OwnerName = r.ContactName, textPtr(r.SourceName), textPtr(r.SourceType), textPtr(r.OwnerName)
			out = append(out, l)
		}
		return nil
	})
	return out, next, err
}

type UpdateInput struct {
	ExpectedVersion   int32          `json:"expected_version" validate:"required,min=1"`
	Title             *string        `json:"title" validate:"omitempty,max=200"`
	Description       *string        `json:"description" validate:"omitempty,max=5000"`
	ContactID         *uuid.UUID     `json:"contact_id"`
	CompanyID         *uuid.UUID     `json:"company_id"`
	SourceID          *uuid.UUID     `json:"source_id"`
	Priority          *string        `json:"priority"`
	BudgetMinor       *money.Minor   `json:"budget_minor"`
	Currency          *string        `json:"currency" validate:"omitempty,len=3"`
	ProductInterest   *string        `json:"product_interest" validate:"omitempty,max=200"`
	Requirements      *string        `json:"requirements" validate:"omitempty,max=5000"`
	PurchaseTimeframe *string        `json:"purchase_timeframe"`
	NextAction        *string        `json:"next_action" validate:"omitempty,max=500"`
	NextFollowUpAt    *time.Time     `json:"next_follow_up_at"`
	ClearFollowUp     bool           `json:"clear_follow_up"`
	CustomFields      map[string]any `json:"custom_fields"`
}

func (s *Service) Update(ctx context.Context, p authorization.Principal, id uuid.UUID, in UpdateInput) (Lead, error) {
	var out Lead
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		row, err := access(ctx, tx, p, id, authorization.LeadUpdate, false)
		if err != nil {
			return err
		}
		if row.Status == "converted" || row.DeletedAt.Valid {
			return apperr.Conflict("Converted or deleted leads can't be edited. Work on the deal instead.")
		}
		title := row.Title
		if in.Title != nil {
			if title = strings.TrimSpace(*in.Title); title == "" {
				return apperr.Field("title", "Describe what the customer is interested in.")
			}
		}
		contactID := row.ContactID
		if in.ContactID != nil && *in.ContactID != row.ContactID {
			if _, err := contact.AccessibleTx(ctx, tx, p, *in.ContactID); err != nil {
				return apperr.Field("contact_id", "Unknown contact.")
			}
			contactID = *in.ContactID
		}
		priority := row.Priority
		if in.Priority != nil {
			if !priorities[*in.Priority] {
				return apperr.Field("priority", "Use low, normal, high or urgent.")
			}
			priority = *in.Priority
		}
		if in.PurchaseTimeframe != nil && *in.PurchaseTimeframe != "" && !timeframes[*in.PurchaseTimeframe] {
			return apperr.Field("purchase_timeframe", "Unknown timeframe.")
		}
		budget := row.BudgetMinor
		if in.BudgetMinor != nil {
			if *in.BudgetMinor < 0 {
				return apperr.Field("budget_minor", "Budget can't be negative.")
			}
			budget = pgtype.Int8{Int64: int64(*in.BudgetMinor), Valid: true}
		}
		currency := row.Currency
		if in.Currency != nil {
			if currency = strings.ToUpper(*in.Currency); !money.ValidCurrency(currency) {
				return apperr.Field("currency", "Use a three-letter ISO currency code.")
			}
		}
		follow := row.NextFollowUpAt
		if in.NextFollowUpAt != nil {
			follow = pgtype.Timestamptz{Time: *in.NextFollowUpAt, Valid: true}
		} else if in.ClearFollowUp {
			follow = pgtype.Timestamptz{}
		}
		fields := customfield.Merge(row.CustomFields, nil)
		if in.CustomFields != nil {
			clean, err := customfield.Validate(ctx, tx, p.OrganizationID, "lead", in.CustomFields, true)
			if err != nil {
				return err
			}
			fields = customfield.Merge(row.CustomFields, clean)
		}
		fj, _ := json.Marshal(fields)
		company, source := row.CompanyID, row.SourceID
		if in.CompanyID != nil {
			company = nullUUID(in.CompanyID)
		}
		if in.SourceID != nil {
			source = nullUUID(in.SourceID)
		}
		updated, err := salesdb.New(tx).UpdateLead(ctx, salesdb.UpdateLeadParams{OrganizationID: p.OrganizationID, ID: id, ExpectedVersion: in.ExpectedVersion,
			ContactID: contactID, CompanyID: company, SourceID: source, Title: title, Description: pick(in.Description, row.Description),
			Priority: priority, BudgetMinor: budget, Currency: currency, ProductInterest: pick(in.ProductInterest, row.ProductInterest),
			Requirements: pick(in.Requirements, row.Requirements), PurchaseTimeframe: pick(in.PurchaseTimeframe, row.PurchaseTimeframe),
			NextAction: pick(in.NextAction, row.NextAction), NextFollowUpAt: follow, CustomFields: fj})
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.VersionConflict
		}
		if err := contact.FKError(err); err != nil {
			return err
		}
		if err := activity.Record(ctx, tx, activity.Entry{OrganizationID: p.OrganizationID, ActorID: p.MembershipID, LeadID: id, ContactID: contactID,
			Type: "lead.updated", Description: "Lead updated"}); err != nil {
			return err
		}
		if _, err := events.Append(ctx, tx, events.Event{OrganizationID: p.OrganizationID, Type: "lead.updated", AggregateType: "lead",
			AggregateID: id, AggregateVersion: updated.Version}); err != nil {
			return err
		}
		out, err = s.load(ctx, tx, p.OrganizationID, id)
		return err
	})
	return out, err
}

// state is the mutable workflow state written by SetLeadState.
type state struct {
	status                     string
	owner, team                uuid.NullUUID
	qualification              []byte
	score                      int16
	temperature                string
	disqualification           pgtype.Text
	firstResponse, qualifiedAt pgtype.Timestamptz
	convertedAt                pgtype.Timestamptz
	convertedDeal              uuid.NullUUID
}

func stateOf(r salesdb.Lead) state {
	return state{status: r.Status, owner: r.OwnerMembershipID, team: r.OwnerTeamID, qualification: r.QualificationData, score: r.Score,
		temperature: r.Temperature, disqualification: r.DisqualificationReason, firstResponse: r.FirstResponseAt, qualifiedAt: r.QualifiedAt,
		convertedAt: r.ConvertedAt, convertedDeal: r.ConvertedDealID}
}

// apply writes state and records status history, activity and events.
func apply(ctx context.Context, tx pgx.Tx, p authorization.Principal, before salesdb.Lead, st state, reason, eventType, description string) (salesdb.Lead, error) {
	q := salesdb.New(tx)
	// Any progress past assignment means someone responded; this also stops the SLA timer.
	if st.status != "new" && st.status != "assigned" && !st.firstResponse.Valid {
		st.firstResponse = pgtype.Timestamptz{Time: time.Now(), Valid: true}
	}
	if st.status == "qualified" && !st.qualifiedAt.Valid {
		st.qualifiedAt = pgtype.Timestamptz{Time: time.Now(), Valid: true}
	}
	row, err := q.SetLeadState(ctx, salesdb.SetLeadStateParams{OrganizationID: p.OrganizationID, ID: before.ID, Status: st.status,
		OwnerMembershipID: st.owner, OwnerTeamID: st.team, QualificationData: st.qualification, Score: st.score, Temperature: st.temperature,
		DisqualificationReason: st.disqualification, FirstResponseAt: st.firstResponse, QualifiedAt: st.qualifiedAt,
		ConvertedAt: st.convertedAt, ConvertedDealID: st.convertedDeal})
	if err != nil {
		return row, err
	}
	if st.status != before.Status {
		if err := q.InsertLeadStatusHistory(ctx, salesdb.InsertLeadStatusHistoryParams{ID: ids.New(), OrganizationID: p.OrganizationID, LeadID: before.ID,
			PreviousStatus: pgtype.Text{String: before.Status, Valid: true}, NewStatus: st.status,
			ChangedBy: p.Actor(), Reason: text(&reason)}); err != nil {
			return row, err
		}
		if _, err := events.Append(ctx, tx, events.Event{OrganizationID: p.OrganizationID, Type: "lead.status_changed", AggregateType: "lead",
			AggregateID: before.ID, AggregateVersion: row.Version, Data: mustJSON(map[string]any{"from": before.Status, "to": st.status})}); err != nil {
			return row, err
		}
	}
	if err := activity.Record(ctx, tx, activity.Entry{OrganizationID: p.OrganizationID, ActorID: p.MembershipID, LeadID: before.ID,
		ContactID: before.ContactID, Type: eventType, Description: description}); err != nil {
		return row, err
	}
	if eventType != "lead.status_changed" {
		if _, err := events.Append(ctx, tx, events.Event{OrganizationID: p.OrganizationID, Type: eventType, AggregateType: "lead",
			AggregateID: before.ID, AggregateVersion: row.Version}); err != nil {
			return row, err
		}
	}
	return row, nil
}

// ChangeStatus applies a manual status transition (qualify, convert and
// archive have their own operations).
func (s *Service) ChangeStatus(ctx context.Context, p authorization.Principal, id uuid.UUID, status, reason string) (Lead, error) {
	var out Lead
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		row, err := access(ctx, tx, p, id, authorization.LeadUpdate, true)
		if err != nil {
			return err
		}
		if !manualTargets[row.Status][status] {
			return apperr.Conflict("A lead can't move from " + row.Status + " to " + status + ".")
		}
		st := stateOf(row)
		st.status = status
		if status == "unqualified" {
			if strings.TrimSpace(reason) == "" {
				return apperr.Field("reason", "Say why this lead is unqualified.")
			}
			st.disqualification = text(&reason)
		} else {
			st.disqualification = pgtype.Text{}
		}
		event := "lead.status_changed"
		if status == "unqualified" {
			event = "lead.disqualified"
		}
		if _, err := apply(ctx, tx, p, row, st, reason, event, "Status changed to "+strings.ReplaceAll(status, "_", " ")); err != nil {
			return err
		}
		out, err = s.load(ctx, tx, p.OrganizationID, id)
		return err
	})
	return out, err
}

type AssignInput struct {
	OwnerMembershipID *uuid.UUID `json:"owner_membership_id"`
	OwnerTeamID       *uuid.UUID `json:"owner_team_id"`
	Reason            string     `json:"reason" validate:"max=200"`
}

// Assign sets or clears the owner (lead.assign), keeping assignment history.
func (s *Service) Assign(ctx context.Context, p authorization.Principal, id uuid.UUID, in AssignInput) (Lead, error) {
	if err := p.Require(authorization.LeadAssign); err != nil {
		return Lead{}, err
	}
	var out Lead
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		row, err := s.assignTx(ctx, tx, p, id, in)
		if err != nil {
			return err
		}
		out, err = s.load(ctx, tx, p.OrganizationID, row.ID)
		return err
	})
	return out, err
}

func (s *Service) assignTx(ctx context.Context, tx pgx.Tx, p authorization.Principal, id uuid.UUID, in AssignInput) (salesdb.Lead, error) {
	row, err := access(ctx, tx, p, id, authorization.LeadRead, true)
	if err != nil {
		return row, err
	}
	if row.Status == "converted" || row.Status == "archived" || row.DeletedAt.Valid {
		return row, apperr.Conflict("Converted or archived leads can't be reassigned.")
	}
	if err := contact.CheckOwner(ctx, tx, p, authorization.LeadAssign, in.OwnerMembershipID, in.OwnerTeamID); err != nil {
		return row, err
	}
	st := stateOf(row)
	st.owner, st.team = nullUUID(in.OwnerMembershipID), nullUUID(in.OwnerTeamID)
	switch {
	case st.owner.Valid && row.Status == "new":
		st.status = "assigned"
	case !st.owner.Valid && row.Status == "assigned":
		st.status = "new"
	}
	updated, err := apply(ctx, tx, p, row, st, in.Reason, "lead.assigned", "Lead assigned")
	if err != nil {
		return updated, err
	}
	if updated.SlaDueAt.Valid && st.owner != row.OwnerMembershipID {
		// A person chose the owner: the rule's reply timer no longer applies,
		// and its pending job finds no deadline and does nothing.
		if _, err := tx.Exec(ctx, "UPDATE leads SET sla_due_at = NULL, sla_breached_at = NULL, assignment_rule_id = NULL WHERE organization_id = $1 AND id = $2",
			p.OrganizationID, id); err != nil {
			return updated, err
		}
		updated.SlaDueAt, updated.SlaBreachedAt, updated.AssignmentRuleID = pgtype.Timestamptz{}, pgtype.Timestamptz{}, uuid.NullUUID{}
	}
	if err := salesdb.New(tx).InsertLeadAssignment(ctx, salesdb.InsertLeadAssignmentParams{ID: ids.New(), OrganizationID: p.OrganizationID, LeadID: id,
		PreviousMembershipID: row.OwnerMembershipID, AssignedMembershipID: st.owner, AssignedTeamID: st.team, Reason: orDefault(in.Reason, "manual"),
		AssignedBy: p.Actor()}); err != nil {
		return updated, err
	}
	err = audit.Record(ctx, tx, audit.Entry{OrganizationID: p.OrganizationID, ActorType: audit.ActorUser, ActorID: p.UserID, Action: "lead.reassigned",
		ResourceType: "lead", ResourceID: id, Changes: map[string]audit.Change{"owner_membership_id": {Before: uuidStr(row.OwnerMembershipID), After: uuidStr(st.owner)}}})
	return updated, err
}

type BulkAssignInput struct {
	LeadIDs []uuid.UUID `json:"lead_ids" validate:"required,min=1,max=500"`
	AssignInput
}

type BulkResult struct {
	Updated int `json:"updated"`
	Skipped int `json:"skipped"`
}

func (s *Service) BulkAssign(ctx context.Context, p authorization.Principal, in BulkAssignInput) (BulkResult, error) {
	if err := p.Require(authorization.LeadAssign); err != nil {
		return BulkResult{}, err
	}
	var res BulkResult
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		for _, id := range in.LeadIDs {
			_, err := s.assignTx(ctx, tx, p, id, in.AssignInput)
			var ae *apperr.Error
			switch {
			case err == nil:
				res.Updated++
			case errors.As(err, &ae) && ae.Status != 403:
				res.Skipped++
			default:
				return err
			}
		}
		return nil
	})
	return res, err
}

type QualifyInput struct {
	QualificationData map[string]any `json:"qualification_data" validate:"required"`
	MarkQualified     bool           `json:"mark_qualified"`
}

// Qualify records qualification answers, rescoring the lead (B§7.3); with
// mark_qualified it also moves the lead to qualified.
func (s *Service) Qualify(ctx context.Context, p authorization.Principal, id uuid.UUID, in QualifyInput) (Lead, error) {
	var out Lead
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		row, err := access(ctx, tx, p, id, authorization.LeadUpdate, true)
		if err != nil {
			return err
		}
		if row.Status == "converted" || row.Status == "archived" {
			return apperr.Conflict("Converted or archived leads can't be requalified.")
		}
		qual, _, err := loadQualification(ctx, tx, p.OrganizationID)
		if err != nil {
			return err
		}
		patch, err := qual.Clean(in.QualificationData)
		if err != nil {
			return err
		}
		current := map[string]any{}
		_ = json.Unmarshal(row.QualificationData, &current)
		for k, v := range in.QualificationData {
			if v == nil {
				delete(current, k)
			} else {
				current[k] = patch[k]
			}
		}
		st := stateOf(row)
		st.qualification, _ = json.Marshal(current)
		st.score, st.temperature = qual.Score(current)
		event, desc := "lead.qualification_updated", "Qualification updated"
		if in.MarkQualified {
			if missing := qual.missingForConversion(current); len(missing) > 0 {
				return apperr.Field("qualification_data", "Still needed: "+strings.Join(missing, ", ")+".")
			}
			st.status, st.disqualification = "qualified", pgtype.Text{}
			event, desc = "lead.qualified", "Lead qualified"
		} else if row.Status == "new" || row.Status == "assigned" || row.Status == "contacted" {
			st.status = "qualifying"
		}
		if _, err := apply(ctx, tx, p, row, st, "", event, desc); err != nil {
			return err
		}
		out, err = s.load(ctx, tx, p.OrganizationID, id)
		return err
	})
	return out, err
}

// SetArchived archives a lead or restores it to new/assigned.
func (s *Service) SetArchived(ctx context.Context, p authorization.Principal, id uuid.UUID, archived bool) (Lead, error) {
	var out Lead
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		row, err := access(ctx, tx, p, id, authorization.LeadUpdate, true)
		if err != nil {
			return err
		}
		st := stateOf(row)
		event, desc := "lead.archived", "Lead archived"
		switch {
		case archived && (row.Status == "converted" || row.Status == "archived"):
			return apperr.Conflict("This lead can't be archived.")
		case archived:
			st.status = "archived"
		case row.Status != "archived":
			return apperr.Conflict("Only archived leads can be restored.")
		default:
			st.status, event, desc = "new", "lead.restored", "Lead restored"
			if row.OwnerMembershipID.Valid {
				st.status = "assigned"
			}
		}
		if _, err := apply(ctx, tx, p, row, st, "", event, desc); err != nil {
			return err
		}
		out, err = s.load(ctx, tx, p.OrganizationID, id)
		return err
	})
	return out, err
}

type ConvertInput struct {
	DealTitle         string       `json:"deal_title" validate:"max=200"`
	PipelineID        *uuid.UUID   `json:"pipeline_id"`
	StageID           *uuid.UUID   `json:"stage_id"`
	ValueMinor        *money.Minor `json:"value_minor"`
	Currency          string       `json:"currency" validate:"omitempty,len=3"`
	ExpectedCloseDate *string      `json:"expected_close_date"`
	OwnerMembershipID *uuid.UUID   `json:"owner_membership_id"`
}

type ConvertResult struct {
	Lead    Lead      `json:"lead"`
	Deal    deal.Deal `json:"deal"`
	Created bool      `json:"created"`
}

// Convert turns a lead into a deal in one transaction (B§7.3, A§10.9). The
// lead row is locked first, so concurrent or repeated conversions return the
// same deal instead of creating another (T007).
func (s *Service) Convert(ctx context.Context, p authorization.Principal, id uuid.UUID, in ConvertInput) (ConvertResult, error) {
	if err := p.Require(authorization.LeadConvert); err != nil {
		return ConvertResult{}, err
	}
	var out ConvertResult
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		row, err := access(ctx, tx, p, id, authorization.LeadUpdate, true)
		if err != nil {
			return err
		}
		if row.Status == "converted" && row.ConvertedDealID.Valid {
			// Read inside this transaction: a second connection here can exhaust the pool under concurrent retries.
			if out.Deal, err = s.Deals.LoadConvertedTx(ctx, tx, p, row.ConvertedDealID.UUID); err != nil {
				return err
			}
			out.Lead, err = s.load(ctx, tx, p.OrganizationID, id)
			return err
		}
		if row.Status == "unqualified" || row.Status == "archived" || row.DeletedAt.Valid {
			return apperr.Conflict("Unqualified, archived or deleted leads can't be converted. Restore or requalify it first.")
		}
		qual, _, err := loadQualification(ctx, tx, p.OrganizationID)
		if err != nil {
			return err
		}
		data := map[string]any{}
		_ = json.Unmarshal(row.QualificationData, &data)
		if missing := qual.missingForConversion(data); len(missing) > 0 {
			return apperr.Field("qualification_data", "Qualify the lead first. Still needed: "+strings.Join(missing, ", ")+".")
		}
		value := money.Minor(row.BudgetMinor.Int64)
		if in.ValueMinor != nil {
			value = *in.ValueMinor
		}
		currency := in.Currency
		if currency == "" {
			currency = row.Currency
		}
		owner := in.OwnerMembershipID
		if owner == nil {
			if row.OwnerMembershipID.Valid {
				owner = &row.OwnerMembershipID.UUID
			} else {
				owner = &p.MembershipID
			}
		}
		title := strings.TrimSpace(in.DealTitle)
		if title == "" {
			title = row.Title
		}
		leadID := row.ID
		d, err := s.Deals.CreateTx(ctx, tx, p, deal.CreateInput{Title: title, Description: textPtr(row.Requirements), ContactID: row.ContactID,
			CompanyID: uuidPtr(row.CompanyID), PipelineID: in.PipelineID, StageID: in.StageID, OwnerMembershipID: owner,
			OwnerTeamID: uuidPtr(row.OwnerTeamID), ValueMinor: value, Currency: currency, ExpectedCloseDate: in.ExpectedCloseDate, LeadID: &leadID})
		if err != nil {
			return err
		}
		st := stateOf(row)
		st.status = "converted"
		st.convertedAt = pgtype.Timestamptz{Time: time.Now(), Valid: true}
		st.convertedDeal = uuid.NullUUID{UUID: d.ID, Valid: true}
		if !st.qualifiedAt.Valid {
			st.qualifiedAt = st.convertedAt
		}
		if _, err := apply(ctx, tx, p, row, st, "converted to deal", "lead.converted", "Converted to a deal"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE contacts SET lifecycle_status = 'qualified', updated_at = now() WHERE organization_id = $1 AND id = $2 AND lifecycle_status IN ('prospect', 'engaged')", p.OrganizationID, row.ContactID); err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Entry{OrganizationID: p.OrganizationID, ActorType: audit.ActorUser, ActorID: p.UserID,
			Action: "lead.converted", ResourceType: "lead", ResourceID: id, Changes: map[string]audit.Change{"deal_id": {After: d.ID}}}); err != nil {
			return err
		}
		out.Deal, out.Created = d, true
		out.Lead, err = s.load(ctx, tx, p.OrganizationID, id)
		return err
	})
	return out, err
}

func (s *Service) SetDeleted(ctx context.Context, p authorization.Principal, id uuid.UUID, deleted bool) (Lead, error) {
	var out Lead
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		row, err := access(ctx, tx, p, id, authorization.LeadUpdate, true)
		if err != nil {
			return err
		}
		if deleted && row.Status == "converted" {
			return apperr.Conflict("Converted leads can't be deleted.")
		}
		at := pgtype.Timestamptz{}
		action := "lead.restored"
		if deleted {
			at, action = pgtype.Timestamptz{Time: time.Now(), Valid: true}, "lead.deleted"
		}
		if _, err := salesdb.New(tx).SetLeadDeleted(ctx, salesdb.SetLeadDeletedParams{OrganizationID: p.OrganizationID, ID: id, DeletedAt: at}); err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Entry{OrganizationID: p.OrganizationID, ActorType: audit.ActorUser, ActorID: p.UserID,
			Action: action, ResourceType: "lead", ResourceID: id}); err != nil {
			return err
		}
		out, err = s.load(ctx, tx, p.OrganizationID, id)
		return err
	})
	return out, err
}

func fromRow(r salesdb.Lead) Lead {
	l := Lead{ID: r.ID, Title: r.Title, Description: textPtr(r.Description), ContactID: r.ContactID, CompanyID: uuidPtr(r.CompanyID),
		SourceID: uuidPtr(r.SourceID), OwnerMembershipID: uuidPtr(r.OwnerMembershipID), OwnerTeamID: uuidPtr(r.OwnerTeamID), Status: r.Status,
		Priority: r.Priority, Temperature: r.Temperature, Score: r.Score, Currency: r.Currency, ProductInterest: textPtr(r.ProductInterest),
		Requirements: textPtr(r.Requirements), PurchaseTimeframe: textPtr(r.PurchaseTimeframe), NextAction: textPtr(r.NextAction),
		DisqualificationReason: textPtr(r.DisqualificationReason), ConvertedDealID: uuidPtr(r.ConvertedDealID), Version: r.Version,
		CreatedAt: r.CreatedAt.Time, UpdatedAt: r.UpdatedAt.Time, QualificationData: map[string]any{}, CustomFields: map[string]any{}}
	_ = json.Unmarshal(r.QualificationData, &l.QualificationData)
	_ = json.Unmarshal(r.CustomFields, &l.CustomFields)
	if r.BudgetMinor.Valid {
		m := money.Minor(r.BudgetMinor.Int64)
		l.BudgetMinor = &m
	}
	l.NextFollowUpAt, l.FirstResponseAt, l.QualifiedAt = timePtr(r.NextFollowUpAt), timePtr(r.FirstResponseAt), timePtr(r.QualifiedAt)
	l.ConvertedAt, l.DeletedAt = timePtr(r.ConvertedAt), timePtr(r.DeletedAt)
	l.SLADueAt, l.SLABreachedAt = timePtr(r.SlaDueAt), timePtr(r.SlaBreachedAt)
	l.Attribution = map[string]string{}
	_ = json.Unmarshal(r.Attribution, &l.Attribution)
	return l
}

func timePtr(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	v := t.Time
	return &v
}

func text(s *string) pgtype.Text {
	if s == nil || strings.TrimSpace(*s) == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: strings.TrimSpace(*s), Valid: true}
}

func pick(s *string, old pgtype.Text) pgtype.Text {
	if s == nil {
		return old
	}
	return text(s)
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

func uuidStr(n uuid.NullUUID) string {
	if !n.Valid {
		return ""
	}
	return n.UUID.String()
}

func orDefault(s, d string) string {
	if strings.TrimSpace(s) == "" {
		return d
	}
	return s
}

func mustJSON(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

// RecordResponseTx marks a member's first reply to the contact (a WhatsApp
// message, say): a new or assigned lead becomes contacted, which records
// first_response_at and stops the reply timer (ADR 0008 §4). Later replies
// and leads already past that point are left alone.
func (s *Service) RecordResponseTx(ctx context.Context, tx pgx.Tx, p authorization.Principal, id uuid.UUID, channel string) error {
	row, err := salesdb.New(tx).LockLead(ctx, salesdb.LockLeadParams{OrganizationID: p.OrganizationID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if row.FirstResponseAt.Valid || row.DeletedAt.Valid || (row.Status != "new" && row.Status != "assigned") {
		return nil
	}
	st := stateOf(row)
	st.status = "contacted"
	_, err = apply(ctx, tx, p, row, st, "Replied on "+channel, "lead.status_changed", "Replied on "+channel)
	return err
}
