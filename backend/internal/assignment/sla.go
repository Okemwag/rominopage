package assignment

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Okemwag/rominopage/backend/db/generated/acquisitiondb"
	"github.com/Okemwag/rominopage/backend/internal/activity"
	"github.com/Okemwag/rominopage/backend/internal/audit"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/events"
	"github.com/Okemwag/rominopage/backend/internal/platform/ids"
	"github.com/Okemwag/rominopage/backend/internal/platform/jobs"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
)

// SLAArgs fires when a lead's first-response deadline passes. At pins the
// job to the deadline it was scheduled for; a lead whose deadline changed or
// that was already answered makes the job a no-op.
type SLAArgs struct {
	OrganizationID uuid.UUID `json:"organization_id"`
	LeadID         uuid.UUID `json:"lead_id"`
	At             int64     `json:"at"`
}

func (SLAArgs) Kind() string { return "lead.sla" }
func (SLAArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueScheduled, MaxAttempts: 10}
}

type SLAWorker struct {
	river.WorkerDefaults[SLAArgs]
	Pool *pgxpool.Pool
	Jobs jobs.Inserter
}

func (w *SLAWorker) Work(ctx context.Context, job *river.Job[SLAArgs]) error {
	a := job.Args
	return database.InTenantTx(ctx, w.Pool, a.OrganizationID, func(tx pgx.Tx) error {
		return CheckSLA(ctx, tx, w.Jobs, a)
	})
}

// CheckSLA records a missed first response, notifies the owner and the
// people who assign leads, and (for "reassign" rules) hands the lead to the
// next available member with a fresh deadline.
func CheckSLA(ctx context.Context, tx pgx.Tx, ins jobs.Inserter, a SLAArgs) error {
	q := acquisitiondb.New(tx)
	l, err := q.LockLeadForSLA(ctx, acquisitiondb.LockLeadForSLAParams{OrganizationID: a.OrganizationID, ID: a.LeadID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	stale := !l.SlaDueAt.Valid || l.SlaDueAt.Time.Unix() != a.At
	if stale || l.DeletedAt.Valid || l.FirstResponseAt.Valid || l.SlaBreachedAt.Valid || (l.Status != "new" && l.Status != "assigned") {
		return nil
	}
	if err := q.MarkSLABreached(ctx, acquisitiondb.MarkSLABreachedParams{OrganizationID: a.OrganizationID, ID: l.ID}); err != nil {
		return err
	}
	if _, err := events.Append(ctx, tx, events.Event{OrganizationID: a.OrganizationID, Type: "lead.sla_breached", AggregateType: "lead",
		AggregateID: l.ID, AggregateVersion: l.Version + 1, Data: mustJSON(map[string]any{"owner_membership_id": l.OwnerMembershipID})}); err != nil {
		return err
	}
	if err := activity.Record(ctx, tx, activity.Entry{OrganizationID: a.OrganizationID, LeadID: l.ID, Type: "lead.sla_breached",
		Description: "First-response time was missed"}); err != nil {
		return err
	}
	key := fmt.Sprintf("sla:%s:%d", l.ID, a.At)
	if l.OwnerMembershipID.Valid {
		if err := Notify(ctx, tx, a.OrganizationID, l.OwnerMembershipID.UUID, l.ID, "lead.sla_breached",
			"Response overdue: "+l.Title, "This lead is still waiting for a first response.", key+":owner"); err != nil {
			return err
		}
	}
	if err := NotifyAssigners(ctx, tx, a.OrganizationID, l.ID, "lead.sla_breached", "Response overdue: "+l.Title,
		"No one has responded to this lead in time.", key); err != nil {
		return err
	}
	if !l.AssignmentRuleID.Valid {
		return nil
	}
	rule, err := q.GetRule(ctx, acquisitiondb.GetRuleParams{OrganizationID: a.OrganizationID, ID: l.AssignmentRuleID.UUID})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && rule.SlaAction != "reassign") {
		return nil
	}
	if err != nil {
		return err
	}
	var exclude []uuid.UUID
	if l.OwnerMembershipID.Valid {
		exclude = append(exclude, l.OwnerMembershipID.UUID)
	}
	res, err := PickUnder(ctx, tx, a.OrganizationID, rule.ID, exclude...)
	if err != nil || !res.Owner.Valid {
		return err
	}
	if err := q.ReassignForSLA(ctx, acquisitiondb.ReassignForSLAParams{OrganizationID: a.OrganizationID, ID: l.ID,
		OwnerMembershipID: res.Owner, SlaDueAt: res.SLADueAt}); err != nil {
		return err
	}
	if err := q.InsertAssignment(ctx, acquisitiondb.InsertAssignmentParams{ID: ids.New(), OrganizationID: a.OrganizationID, LeadID: l.ID,
		PreviousMembershipID: l.OwnerMembershipID, AssignedMembershipID: res.Owner, Reason: "sla_escalation"}); err != nil {
		return err
	}
	if _, err := events.Append(ctx, tx, events.Event{OrganizationID: a.OrganizationID, Type: "lead.assigned", AggregateType: "lead",
		AggregateID: l.ID, AggregateVersion: l.Version + 2, Data: mustJSON(map[string]any{
			"previous_owner_membership_id": l.OwnerMembershipID, "owner_membership_id": res.Owner, "reason": "sla_escalation"})}); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.Entry{OrganizationID: a.OrganizationID, ActorType: audit.ActorSystem, Action: "lead.reassigned",
		ResourceType: "lead", ResourceID: l.ID, Changes: map[string]audit.Change{"owner_membership_id": {Before: uuidOrNil(l.OwnerMembershipID), After: uuidOrNil(res.Owner)}}}); err != nil {
		return err
	}
	if err := activity.Record(ctx, tx, activity.Entry{OrganizationID: a.OrganizationID, LeadID: l.ID, Type: "lead.assigned",
		Description: "Reassigned after the first-response time was missed"}); err != nil {
		return err
	}
	if err := Notify(ctx, tx, a.OrganizationID, res.Owner.UUID, l.ID, "lead.assigned", "Lead reassigned to you: "+l.Title,
		"Respond soon: the previous owner missed the first-response time.", fmt.Sprintf("assigned:%s:%d", l.ID, time.Now().Unix())); err != nil {
		return err
	}
	return ScheduleSLA(ctx, tx, ins, a.OrganizationID, l.ID, res.SLADueAt)
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

func uuidOrNil(u uuid.NullUUID) any {
	if !u.Valid {
		return nil
	}
	return u.UUID.String()
}
