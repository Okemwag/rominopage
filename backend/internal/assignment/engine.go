// Package assignment owns assignment rules, the round-robin cursor and SLA
// escalation (E11, ADR 0007 §2–§3).
package assignment

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Okemwag/rominopage/backend/db/generated/acquisitiondb"
	"github.com/Okemwag/rominopage/backend/internal/platform/ids"
	"github.com/Okemwag/rominopage/backend/internal/platform/jobs"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/riverqueue/river"
)

// Strategies.
const (
	RoundRobin     = "round_robin"
	LoadBalanced   = "load_balanced"
	SpecificMember = "specific_member"
)

// Conditions select the leads a rule applies to. Empty lists match all.
type Conditions struct {
	SourceTypes []string `json:"source_types"`
	Priorities  []string `json:"priorities"`
}

func (c Conditions) matches(l Lead) bool {
	if len(c.SourceTypes) > 0 && !slices.Contains(c.SourceTypes, l.SourceType) {
		return false
	}
	if len(c.Priorities) > 0 && !slices.Contains(c.Priorities, l.Priority) {
		return false
	}
	return true
}

// Lead is what rules are matched on.
type Lead struct {
	SourceType string
	Priority   string
}

// Result of an assignment. Owner is invalid when no rule matched or every
// member was unavailable (inactive or at capacity).
type Result struct {
	Owner    uuid.NullUUID
	RuleID   uuid.NullUUID
	RuleName string
	SLADueAt pgtype.Timestamptz
	// Matched is true when a rule applied, even if no member was free.
	Matched bool
}

// Pick chooses an owner for a lead under the first matching active rule,
// inside the caller's tenant transaction. The rule row stays locked until
// the transaction ends, so concurrent leads see each other's assignments
// and advance the cursor in turn (T006). exclude lists members to skip
// (the current owner when escalating).
func Pick(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, l Lead, exclude ...uuid.UUID) (Result, error) {
	q := acquisitiondb.New(tx)
	rules, err := q.ActiveRules(ctx, orgID)
	if err != nil {
		return Result{}, err
	}
	for _, r := range rules {
		var c Conditions
		if err := json.Unmarshal(r.Conditions, &c); err != nil {
			continue // unreadable conditions must not match every lead
		}
		if !c.matches(l) {
			continue
		}
		res, err := pickUnder(ctx, q, orgID, r.ID, exclude)
		if err != nil || res.Matched {
			return res, err
		}
		// The rule was deleted or paused since it was listed: try the next one.
	}
	return Result{}, nil
}

// PickUnder assigns with a specific rule (SLA reassignment keeps the rule).
func PickUnder(ctx context.Context, tx pgx.Tx, orgID, ruleID uuid.UUID, exclude ...uuid.UUID) (Result, error) {
	return pickUnder(ctx, acquisitiondb.New(tx), orgID, ruleID, exclude)
}

func pickUnder(ctx context.Context, q *acquisitiondb.Queries, orgID, ruleID uuid.UUID, exclude []uuid.UUID) (Result, error) {
	rule, err := q.LockRule(ctx, acquisitiondb.LockRuleParams{OrganizationID: orgID, ID: ruleID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Result{}, nil
	}
	if err != nil {
		return Result{}, err
	}
	res := Result{RuleID: uuid.NullUUID{UUID: rule.ID, Valid: true}, RuleName: rule.Name, Matched: true}
	candidates, err := q.RuleCandidates(ctx, acquisitiondb.RuleCandidatesParams{OrganizationID: orgID, RuleID: rule.ID})
	if err != nil {
		return res, err
	}
	skip := slices.Clone(exclude)
	idx := -1
	for {
		idx = choose(rule.Strategy, int(rule.NextPosition), candidates, skip)
		if idx < 0 {
			return res, nil
		}
		ok, err := hasRoom(ctx, q, orgID, candidates[idx])
		if err != nil {
			return res, err
		}
		if ok {
			break
		}
		skip = append(skip, candidates[idx].MembershipID)
	}
	if rule.Strategy != SpecificMember {
		// The cursor is a member position, not a list index, so members
		// leaving or pausing don't shift whose turn it is.
		if err := q.SetRuleCursor(ctx, acquisitiondb.SetRuleCursorParams{OrganizationID: orgID, ID: rule.ID,
			NextPosition: candidates[idx].Position + 1}); err != nil {
			return res, err
		}
	}
	res.Owner = uuid.NullUUID{UUID: candidates[idx].MembershipID, Valid: true}
	if rule.SlaMinutes.Valid {
		res.SLADueAt = pgtype.Timestamptz{Time: time.Now().Add(time.Duration(rule.SlaMinutes.Int32) * time.Minute).Truncate(time.Second), Valid: true}
	}
	return res, nil
}

// choose returns the index of the member to assign, or -1.
func choose(strategy string, cursor int, c []acquisitiondb.RuleCandidatesRow, exclude []uuid.UUID) int {
	n := len(c)
	if n == 0 {
		return -1
	}
	available := func(i int) bool {
		if slices.Contains(exclude, c[i].MembershipID) {
			return false
		}
		return !c[i].MaxOpenLeads.Valid || c[i].OpenLeads < c[i].MaxOpenLeads.Int32
	}
	// Start at the first member whose position is at or after the cursor.
	start := 0
	if strategy != SpecificMember {
		for i := range c {
			if int(c[i].Position) >= cursor {
				start = i
				break
			}
		}
	}
	best := -1
	for k := range n {
		i := (start + k) % n
		if !available(i) {
			continue
		}
		if strategy != LoadBalanced {
			return i
		}
		// Fewest open leads wins; ties go to the first after the cursor.
		if best < 0 || c[i].OpenLeads < c[best].OpenLeads {
			best = i
		}
	}
	return best
}

// ScheduleSLA enqueues the SLA check for a lead's due time. Older jobs for
// the same lead become stale because they carry a different At.
func ScheduleSLA(ctx context.Context, tx pgx.Tx, ins jobs.Inserter, orgID, leadID uuid.UUID, due pgtype.Timestamptz) error {
	if !due.Valid || ins == nil {
		return nil
	}
	_, err := ins.InsertTx(ctx, tx, SLAArgs{OrganizationID: orgID, LeadID: leadID, At: due.Time.Unix()}, &river.InsertOpts{ScheduledAt: due.Time})
	return err
}

// NotifyAssigners tells everyone who can assign leads about a lead that
// needs attention (no free member, or a missed SLA).
func NotifyAssigners(ctx context.Context, tx pgx.Tx, orgID, leadID uuid.UUID, kind, title, body, dedupe string) error {
	q := acquisitiondb.New(tx)
	ms, err := q.MembersWithPermission(ctx, acquisitiondb.MembersWithPermissionParams{OrganizationID: orgID, PermissionCode: "lead.assign"})
	if err != nil {
		return err
	}
	for _, m := range ms {
		if err := Notify(ctx, tx, orgID, m, leadID, kind, title, body, fmt.Sprintf("%s:%s", dedupe, m)); err != nil {
			return err
		}
	}
	return nil
}

// Notify inserts one in-app notification about a lead.
func Notify(ctx context.Context, tx pgx.Tx, orgID, member, leadID uuid.UUID, kind, title, body, dedupe string) error {
	return acquisitiondb.New(tx).Notify(ctx, acquisitiondb.NotifyParams{ID: ids.New(), OrganizationID: orgID, RecipientMembershipID: member,
		NotificationType: kind, Title: title, Body: body, EntityType: pgtype.Text{String: "lead", Valid: true},
		EntityID: uuid.NullUUID{UUID: leadID, Valid: true}, DedupeKey: pgtype.Text{String: dedupe, Valid: dedupe != ""}})
}

// hasRoom re-checks a capped member's load under a per-member lock: two rules
// sharing a member (or a manual assignment) don't hold the same rule lock,
// so the count read with the candidates may already be stale.
func hasRoom(ctx context.Context, q *acquisitiondb.Queries, orgID uuid.UUID, c acquisitiondb.RuleCandidatesRow) (bool, error) {
	if !c.MaxOpenLeads.Valid {
		return true, nil
	}
	if err := q.LockMemberLoad(ctx, c.MembershipID.String()); err != nil {
		return false, err
	}
	open, err := q.MemberOpenLeads(ctx, acquisitiondb.MemberOpenLeadsParams{OrganizationID: orgID, OwnerMembershipID: uuid.NullUUID{UUID: c.MembershipID, Valid: true}})
	if err != nil {
		return false, err
	}
	return open < c.MaxOpenLeads.Int32, nil
}
