package assignment

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/Okemwag/rominopage/backend/db/generated/acquisitiondb"
	"github.com/Okemwag/rominopage/backend/internal/audit"
	"github.com/Okemwag/rominopage/backend/internal/authorization"
	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/events"
	"github.com/Okemwag/rominopage/backend/internal/platform/http/kit"
	"github.com/Okemwag/rominopage/backend/internal/platform/ids"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrRuleNotFound = apperr.NotFound("Assignment rule not found.")

// Rule is an assignment rule with its members in rotation order.
type Rule struct {
	ID         uuid.UUID    `json:"id"`
	Name       string       `json:"name"`
	Priority   int32        `json:"priority"`
	Active     bool         `json:"active"`
	Strategy   string       `json:"strategy"`
	Conditions Conditions   `json:"conditions"`
	Members    []RuleMember `json:"members"`
	SLAMinutes *int32       `json:"sla_minutes"`
	SLAAction  string       `json:"sla_action"`
	Version    int32        `json:"version"`
	CreatedAt  time.Time    `json:"created_at"`
	UpdatedAt  time.Time    `json:"updated_at"`
}

type RuleMember struct {
	MembershipID uuid.UUID `json:"membership_id"`
	FullName     string    `json:"full_name"`
	Active       bool      `json:"active"`
	MaxOpenLeads *int32    `json:"max_open_leads"`
	OpenLeads    int32     `json:"open_leads"`
}

type MemberInput struct {
	MembershipID uuid.UUID `json:"membership_id" validate:"required"`
	MaxOpenLeads *int32    `json:"max_open_leads" validate:"omitempty,min=1,max=100000"`
}

type RuleInput struct {
	ExpectedVersion int32         `json:"expected_version"`
	Name            string        `json:"name" validate:"required,max=100"`
	Priority        *int32        `json:"priority" validate:"omitempty,min=0,max=10000"`
	Active          *bool         `json:"active"`
	Strategy        string        `json:"strategy" validate:"required"`
	Conditions      Conditions    `json:"conditions"`
	Members         []MemberInput `json:"members" validate:"required,min=1,max=100,dive"`
	SLAMinutes      *int32        `json:"sla_minutes" validate:"omitempty,min=1,max=10080"`
	SLAAction       string        `json:"sla_action"`
}

var (
	strategies  = []string{RoundRobin, LoadBalanced, SpecificMember}
	priorities  = []string{"low", "normal", "high", "urgent"}
	sourceTypes = []string{"manual", "website", "whatsapp", "meta_lead_ads", "instagram_lead_ads", "phone", "email", "sms",
		"messenger", "instagram_dm", "referral", "walk_in", "import", "api", "qr_code", "other"}
)

func (in *RuleInput) normalize() error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return apperr.Field("name", "Give the rule a name.")
	}
	if !slices.Contains(strategies, in.Strategy) {
		return apperr.Field("strategy", "Use round_robin, load_balanced or specific_member.")
	}
	if in.SLAAction == "" {
		in.SLAAction = "notify"
	}
	if in.SLAAction != "notify" && in.SLAAction != "reassign" {
		return apperr.Field("sla_action", "Use notify or reassign.")
	}
	for _, s := range in.Conditions.SourceTypes {
		if !slices.Contains(sourceTypes, s) {
			return apperr.Field("conditions", "Unknown source type "+s+".")
		}
	}
	for _, p := range in.Conditions.Priorities {
		if !slices.Contains(priorities, p) {
			return apperr.Field("conditions", "Unknown priority "+p+".")
		}
	}
	seen := map[uuid.UUID]bool{}
	for _, m := range in.Members {
		if seen[m.MembershipID] {
			return apperr.Field("members", "Each member can appear once.")
		}
		seen[m.MembershipID] = true
	}
	if in.Conditions.SourceTypes == nil {
		in.Conditions.SourceTypes = []string{}
	}
	if in.Conditions.Priorities == nil {
		in.Conditions.Priorities = []string{}
	}
	return nil
}

type Service struct {
	Pool *pgxpool.Pool
}

// Managing rules affects every lead, so it needs lead.assign at "all" scope.
func requireManage(p authorization.Principal) error {
	if s, ok := p.ScopeOf(authorization.LeadAssign); !ok || s != authorization.ScopeAll {
		return authorization.ErrForbidden
	}
	return nil
}

func (s *Service) List(ctx context.Context, p authorization.Principal) ([]Rule, error) {
	if err := p.Require(authorization.LeadAssign); err != nil {
		return nil, err
	}
	var out []Rule
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		rows, err := acquisitiondb.New(tx).ListRules(ctx, p.OrganizationID)
		if err != nil {
			return err
		}
		out, err = withMembers(ctx, tx, p.OrganizationID, rows)
		return err
	})
	return out, err
}

func withMembers(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, rows []acquisitiondb.AssignmentRule) ([]Rule, error) {
	out := make([]Rule, 0, len(rows))
	ruleIDs := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		ruleIDs = append(ruleIDs, r.ID)
	}
	members, err := acquisitiondb.New(tx).RuleMembers(ctx, acquisitiondb.RuleMembersParams{OrganizationID: orgID, RuleIds: ruleIDs})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		rule := Rule{ID: r.ID, Name: r.Name, Priority: r.Priority, Active: r.Active, Strategy: r.Strategy, SLAAction: r.SlaAction,
			Version: r.Version, CreatedAt: r.CreatedAt.Time, UpdatedAt: r.UpdatedAt.Time, Members: []RuleMember{}}
		_ = json.Unmarshal(r.Conditions, &rule.Conditions)
		if rule.Conditions.SourceTypes == nil {
			rule.Conditions.SourceTypes = []string{}
		}
		if rule.Conditions.Priorities == nil {
			rule.Conditions.Priorities = []string{}
		}
		if r.SlaMinutes.Valid {
			v := r.SlaMinutes.Int32
			rule.SLAMinutes = &v
		}
		for _, m := range members {
			if m.RuleID != r.ID {
				continue
			}
			rm := RuleMember{MembershipID: m.MembershipID, FullName: m.FullName, Active: m.MembershipStatus == "active", OpenLeads: m.OpenLeads}
			if m.MaxOpenLeads.Valid {
				v := m.MaxOpenLeads.Int32
				rm.MaxOpenLeads = &v
			}
			rule.Members = append(rule.Members, rm)
		}
		out = append(out, rule)
	}
	return out, nil
}

func (s *Service) load(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID) (Rule, error) {
	row, err := acquisitiondb.New(tx).GetRule(ctx, acquisitiondb.GetRuleParams{OrganizationID: orgID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return Rule{}, ErrRuleNotFound
	}
	if err != nil {
		return Rule{}, err
	}
	rules, err := withMembers(ctx, tx, orgID, []acquisitiondb.AssignmentRule{row})
	if err != nil {
		return Rule{}, err
	}
	return rules[0], nil
}

func setMembers(ctx context.Context, tx pgx.Tx, orgID, ruleID uuid.UUID, members []MemberInput) error {
	q := acquisitiondb.New(tx)
	if err := q.ClearRuleMembers(ctx, acquisitiondb.ClearRuleMembersParams{OrganizationID: orgID, RuleID: ruleID}); err != nil {
		return err
	}
	for i, m := range members {
		var active bool
		err := tx.QueryRow(ctx, "SELECT status = 'active' FROM memberships WHERE organization_id = $1 AND id = $2", orgID, m.MembershipID).Scan(&active)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && !active) {
			return apperr.Field("members", "Choose active members only.")
		}
		if err != nil {
			return err
		}
		capacity := pgtype.Int4{}
		if m.MaxOpenLeads != nil {
			capacity = pgtype.Int4{Int32: *m.MaxOpenLeads, Valid: true}
		}
		if err := q.InsertRuleMember(ctx, acquisitiondb.InsertRuleMemberParams{OrganizationID: orgID, RuleID: ruleID,
			MembershipID: m.MembershipID, Position: int32(i), MaxOpenLeads: capacity}); err != nil {
			return err
		}
	}
	return nil
}

func slaParam(v *int32) pgtype.Int4 {
	if v == nil {
		return pgtype.Int4{}
	}
	return pgtype.Int4{Int32: *v, Valid: true}
}

func (s *Service) Create(ctx context.Context, p authorization.Principal, in RuleInput) (Rule, error) {
	if err := requireManage(p); err != nil {
		return Rule{}, err
	}
	if err := in.normalize(); err != nil {
		return Rule{}, err
	}
	var out Rule
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		priority, active := int32(100), true
		if in.Priority != nil {
			priority = *in.Priority
		}
		if in.Active != nil {
			active = *in.Active
		}
		cond, _ := json.Marshal(in.Conditions)
		row, err := acquisitiondb.New(tx).InsertRule(ctx, acquisitiondb.InsertRuleParams{ID: ids.New(), OrganizationID: p.OrganizationID,
			Name: in.Name, Priority: priority, Active: active, Strategy: in.Strategy, Conditions: cond,
			SlaMinutes: slaParam(in.SLAMinutes), SlaAction: in.SLAAction})
		if err != nil {
			return err
		}
		if err := setMembers(ctx, tx, p.OrganizationID, row.ID, in.Members); err != nil {
			return err
		}
		if err := record(ctx, tx, p, "assignment_rule.created", row.ID, row.Version); err != nil {
			return err
		}
		out, err = s.load(ctx, tx, p.OrganizationID, row.ID)
		return err
	})
	return out, err
}

func (s *Service) Update(ctx context.Context, p authorization.Principal, id uuid.UUID, in RuleInput) (Rule, error) {
	if err := requireManage(p); err != nil {
		return Rule{}, err
	}
	if in.ExpectedVersion < 1 {
		return Rule{}, apperr.Field("expected_version", "Send the version you last saw.")
	}
	if err := in.normalize(); err != nil {
		return Rule{}, err
	}
	var out Rule
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		q := acquisitiondb.New(tx)
		cur, err := q.GetRule(ctx, acquisitiondb.GetRuleParams{OrganizationID: p.OrganizationID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrRuleNotFound
		}
		if err != nil {
			return err
		}
		priority, active := cur.Priority, cur.Active
		if in.Priority != nil {
			priority = *in.Priority
		}
		if in.Active != nil {
			active = *in.Active
		}
		cond, _ := json.Marshal(in.Conditions)
		row, err := q.UpdateRule(ctx, acquisitiondb.UpdateRuleParams{OrganizationID: p.OrganizationID, ID: id, Name: in.Name, Priority: priority,
			Active: active, Strategy: in.Strategy, Conditions: cond, SlaMinutes: slaParam(in.SLAMinutes), SlaAction: in.SLAAction,
			ResetCursor: true, ExpectedVersion: in.ExpectedVersion})
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.VersionConflict
		}
		if err != nil {
			return err
		}
		if err := setMembers(ctx, tx, p.OrganizationID, id, in.Members); err != nil {
			return err
		}
		if err := record(ctx, tx, p, "assignment_rule.updated", id, row.Version); err != nil {
			return err
		}
		out, err = s.load(ctx, tx, p.OrganizationID, id)
		return err
	})
	return out, err
}

func (s *Service) Delete(ctx context.Context, p authorization.Principal, id uuid.UUID) error {
	if err := requireManage(p); err != nil {
		return err
	}
	return database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		q := acquisitiondb.New(tx)
		cur, err := q.GetRule(ctx, acquisitiondb.GetRuleParams{OrganizationID: p.OrganizationID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrRuleNotFound
		}
		if err != nil {
			return err
		}
		if err := q.DeleteRule(ctx, acquisitiondb.DeleteRuleParams{OrganizationID: p.OrganizationID, ID: id}); err != nil {
			return err
		}
		return record(ctx, tx, p, "assignment_rule.deleted", id, cur.Version+1)
	})
}

func record(ctx context.Context, tx pgx.Tx, p authorization.Principal, action string, id uuid.UUID, version int32) error {
	if err := audit.Record(ctx, tx, audit.Entry{OrganizationID: p.OrganizationID, ActorType: audit.ActorUser, ActorID: p.UserID,
		Action: action, ResourceType: "assignment_rule", ResourceID: id}); err != nil {
		return err
	}
	_, err := events.Append(ctx, tx, events.Event{OrganizationID: p.OrganizationID, Type: action, AggregateType: "assignment_rule",
		AggregateID: id, AggregateVersion: version})
	return err
}

// Handler ---------------------------------------------------------------------

type Handler struct {
	Svc      *Service
	WriteErr kit.ErrorWriter
}

func (h *Handler) TenantRoutes(r chi.Router) {
	r.Get("/assignment-rules", h.list)
	r.Post("/assignment-rules", h.create)
	r.Patch("/assignment-rules/{rule_id}", h.update)
	r.Delete("/assignment-rules/{rule_id}", h.delete)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	items, err := h.Svc.List(r.Context(), kit.Principal(r))
	kit.List(w, r, h.WriteErr, items, "", len(items), err)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	if in, ok := kit.Decode[RuleInput](w, r, h.WriteErr); ok {
		rule, err := h.Svc.Create(r.Context(), kit.Principal(r), in)
		kit.Reply(w, r, h.WriteErr, http.StatusCreated, rule, err)
	}
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, ok := kit.PathID(w, r, "rule_id", ErrRuleNotFound, h.WriteErr)
	if !ok {
		return
	}
	if in, ok := kit.Decode[RuleInput](w, r, h.WriteErr); ok {
		rule, err := h.Svc.Update(r.Context(), kit.Principal(r), id, in)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, rule, err)
	}
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	id, ok := kit.PathID(w, r, "rule_id", ErrRuleNotFound, h.WriteErr)
	if !ok {
		return
	}
	if err := h.Svc.Delete(r.Context(), kit.Principal(r), id); err != nil {
		h.WriteErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
