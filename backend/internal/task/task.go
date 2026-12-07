// Package task owns tasks, appointments and their reminders (M09; B§7.10;
// A§19).
package task

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/Okemwag/rominopage/backend/db/generated/workdb"
	"github.com/Okemwag/rominopage/backend/internal/activity"
	"github.com/Okemwag/rominopage/backend/internal/authorization"
	"github.com/Okemwag/rominopage/backend/internal/contact"
	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/events"
	"github.com/Okemwag/rominopage/backend/internal/platform/ids"
	"github.com/Okemwag/rominopage/backend/internal/platform/jobs"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
)

var taskTypes = map[string]bool{"call": true, "whatsapp_follow_up": true, "email": true, "meeting": true, "demonstration": true,
	"site_visit": true, "quotation": true, "payment_follow_up": true, "contract": true, "general": true}
var priorities = map[string]bool{"low": true, "normal": true, "high": true, "urgent": true}

// Contact-touching task types update last_contacted_at and first response.
var outreachTypes = map[string]bool{"call": true, "whatsapp_follow_up": true, "email": true, "meeting": true, "demonstration": true, "site_visit": true}

// Recurrence repeats a task when it is completed.
type Recurrence struct {
	Frequency string  `json:"frequency"` // daily | weekly | monthly
	Interval  int     `json:"interval"`
	Until     *string `json:"until,omitempty"` // YYYY-MM-DD
}

func (r *Recurrence) validate() error {
	if r == nil {
		return nil
	}
	if r.Frequency != "daily" && r.Frequency != "weekly" && r.Frequency != "monthly" {
		return apperr.Field("recurrence.frequency", "Use daily, weekly or monthly.")
	}
	if r.Interval == 0 {
		r.Interval = 1
	}
	if r.Interval < 1 || r.Interval > 365 {
		return apperr.Field("recurrence.interval", "Use an interval between 1 and 365.")
	}
	if r.Until != nil {
		if _, err := time.Parse("2006-01-02", *r.Until); err != nil {
			return apperr.Field("recurrence.until", "Use a date like 2026-12-31.")
		}
	}
	return nil
}

// next returns the following due time in loc, or false when the series ends.
func (r Recurrence) next(due time.Time, loc *time.Location) (time.Time, bool) {
	d := due.In(loc)
	switch r.Frequency {
	case "daily":
		d = d.AddDate(0, 0, r.Interval)
	case "weekly":
		d = d.AddDate(0, 0, 7*r.Interval)
	default:
		d = d.AddDate(0, r.Interval, 0)
	}
	if r.Until != nil {
		until, _ := time.ParseInLocation("2006-01-02", *r.Until, loc)
		if d.After(until.Add(24*time.Hour - time.Nanosecond)) {
			return time.Time{}, false
		}
	}
	return d, true
}

type Task struct {
	ID                uuid.UUID   `json:"id"`
	Title             string      `json:"title"`
	Description       *string     `json:"description"`
	Type              string      `json:"task_type"`
	Priority          string      `json:"priority"`
	Status            string      `json:"status"`
	IsOverdue         bool        `json:"is_overdue"`
	OwnerMembershipID *uuid.UUID  `json:"owner_membership_id"`
	OwnerName         *string     `json:"owner_name,omitempty"`
	OwnerTeamID       *uuid.UUID  `json:"owner_team_id"`
	CreatedBy         *uuid.UUID  `json:"created_by"`
	ContactID         *uuid.UUID  `json:"contact_id"`
	ContactName       *string     `json:"contact_name,omitempty"`
	CompanyID         *uuid.UUID  `json:"company_id"`
	LeadID            *uuid.UUID  `json:"lead_id"`
	LeadTitle         *string     `json:"lead_title,omitempty"`
	DealID            *uuid.UUID  `json:"deal_id"`
	DealTitle         *string     `json:"deal_title,omitempty"`
	DueAt             *time.Time  `json:"due_at"`
	ReminderAt        *time.Time  `json:"reminder_at"`
	CompletedAt       *time.Time  `json:"completed_at"`
	Recurrence        *Recurrence `json:"recurrence"`
	ParentTaskID      *uuid.UUID  `json:"parent_task_id"`
	Version           int32       `json:"version"`
	CreatedAt         time.Time   `json:"created_at"`
	UpdatedAt         time.Time   `json:"updated_at"`
}

var ErrNotFound = apperr.NotFound("Task not found.")

type Service struct {
	Pool *pgxpool.Pool
	Jobs jobs.Inserter
}

type Input struct {
	ExpectedVersion   int32       `json:"expected_version"`
	Title             string      `json:"title" validate:"required,max=200"`
	Description       *string     `json:"description" validate:"omitempty,max=5000"`
	Type              string      `json:"task_type"`
	Priority          string      `json:"priority"`
	OwnerMembershipID *uuid.UUID  `json:"owner_membership_id"`
	OwnerTeamID       *uuid.UUID  `json:"owner_team_id"`
	ContactID         *uuid.UUID  `json:"contact_id"`
	CompanyID         *uuid.UUID  `json:"company_id"`
	LeadID            *uuid.UUID  `json:"lead_id"`
	DealID            *uuid.UUID  `json:"deal_id"`
	DueAt             *time.Time  `json:"due_at"`
	ReminderAt        *time.Time  `json:"reminder_at"`
	Recurrence        *Recurrence `json:"recurrence"`
}

func (in *Input) normalize() error {
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" {
		return apperr.Field("title", "Describe the task.")
	}
	if in.Type == "" {
		in.Type = "general"
	}
	if !taskTypes[in.Type] {
		return apperr.Field("task_type", "Unknown task type.")
	}
	if in.Priority == "" {
		in.Priority = "normal"
	}
	if !priorities[in.Priority] {
		return apperr.Field("priority", "Use low, normal, high or urgent.")
	}
	if in.Recurrence != nil && in.DueAt == nil {
		return apperr.Field("due_at", "Recurring tasks need a due date.")
	}
	if in.ReminderAt != nil && in.DueAt != nil && in.ReminderAt.After(*in.DueAt) {
		return apperr.Field("reminder_at", "The reminder must be before the due time.")
	}
	return in.Recurrence.validate()
}

// checkLinks verifies linked records exist and are visible to the caller.
func checkLinks(ctx context.Context, tx pgx.Tx, p authorization.Principal, in Input) error {
	for _, l := range []struct {
		id     *uuid.UUID
		entity string
		field  string
	}{{in.ContactID, activity.EntityContact, "contact_id"}, {in.CompanyID, activity.EntityCompany, "company_id"},
		{in.LeadID, activity.EntityLead, "lead_id"}, {in.DealID, activity.EntityDeal, "deal_id"}} {
		if l.id == nil {
			continue
		}
		if err := activity.CheckAccess(ctx, tx, p, l.entity, *l.id, false); err != nil {
			return apperr.Field(l.field, "Unknown or inaccessible record.")
		}
	}
	return nil
}

// scheduleReminders enqueues the reminder and the overdue check at their
// exact times. Workers ignore stale jobs, so rescheduling is safe.
func (s *Service) scheduleReminders(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, t workdb.Task) error {
	now := time.Now()
	if t.ReminderAt.Valid && t.ReminderAt.Time.After(now) {
		if _, err := s.Jobs.InsertTx(ctx, tx, ReminderArgs{OrganizationID: orgID, TaskID: t.ID, Type: "reminder", At: t.ReminderAt.Time.Unix()},
			&river.InsertOpts{ScheduledAt: t.ReminderAt.Time}); err != nil {
			return err
		}
	}
	if t.DueAt.Valid && t.DueAt.Time.After(now) {
		if _, err := s.Jobs.InsertTx(ctx, tx, ReminderArgs{OrganizationID: orgID, TaskID: t.ID, Type: "overdue", At: t.DueAt.Time.Unix()},
			&river.InsertOpts{ScheduledAt: t.DueAt.Time}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) Create(ctx context.Context, p authorization.Principal, in Input) (Task, error) {
	if err := p.Require(authorization.TaskManage); err != nil {
		return Task{}, err
	}
	if err := in.normalize(); err != nil {
		return Task{}, err
	}
	var out Task
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		if err := checkLinks(ctx, tx, p, in); err != nil {
			return err
		}
		owner := in.OwnerMembershipID
		if owner == nil {
			owner = &p.MembershipID
		}
		if err := contact.CheckOwner(ctx, tx, p, authorization.TaskManage, owner, in.OwnerTeamID); err != nil {
			return err
		}
		row, err := s.insert(ctx, tx, p, in, owner, uuid.NullUUID{})
		if err != nil {
			return err
		}
		out, err = s.load(ctx, tx, p.OrganizationID, row.ID)
		return err
	})
	return out, err
}

func (s *Service) insert(ctx context.Context, tx pgx.Tx, p authorization.Principal, in Input, owner *uuid.UUID, parent uuid.NullUUID) (workdb.Task, error) {
	var rec []byte
	if in.Recurrence != nil {
		rec, _ = json.Marshal(in.Recurrence)
	}
	row, err := workdb.New(tx).InsertTask(ctx, workdb.InsertTaskParams{ID: ids.New(), OrganizationID: p.OrganizationID, Title: in.Title,
		Description: text(in.Description), TaskType: in.Type, Priority: in.Priority, OwnerMembershipID: nullUUID(owner),
		OwnerTeamID: nullUUID(in.OwnerTeamID), CreatedBy: uuid.NullUUID{UUID: p.MembershipID, Valid: true}, ContactID: nullUUID(in.ContactID),
		CompanyID: nullUUID(in.CompanyID), LeadID: nullUUID(in.LeadID), DealID: nullUUID(in.DealID), DueAt: ts(in.DueAt), ReminderAt: ts(in.ReminderAt),
		Recurrence: rec, ParentTaskID: parent})
	if err := contact.FKError(err); err != nil {
		return row, err
	}
	if err := s.scheduleReminders(ctx, tx, p.OrganizationID, row); err != nil {
		return row, err
	}
	if err := activity.Record(ctx, tx, activity.Entry{OrganizationID: p.OrganizationID, ActorID: p.MembershipID, ContactID: deref(in.ContactID),
		LeadID: deref(in.LeadID), DealID: deref(in.DealID), CompanyID: deref(in.CompanyID), Type: "task.created", Description: "Task: " + in.Title,
		Metadata: map[string]any{"task_id": row.ID, "task_type": in.Type}}); err != nil {
		return row, err
	}
	_, err = events.Append(ctx, tx, events.Event{OrganizationID: p.OrganizationID, Type: "task.created", AggregateType: "task", AggregateID: row.ID,
		AggregateVersion: row.Version, Data: mustJSON(map[string]any{"owner_membership_id": owner, "due_at": in.DueAt})})
	return row, err
}

func access(ctx context.Context, tx pgx.Tx, p authorization.Principal, id uuid.UUID, perm string, lock bool) (workdb.Task, error) {
	vis, err := authorization.VisibilityFor(ctx, tx, p, perm)
	if err != nil {
		return workdb.Task{}, err
	}
	q := workdb.New(tx)
	var row workdb.Task
	if lock {
		row, err = q.LockTask(ctx, workdb.LockTaskParams{OrganizationID: p.OrganizationID, ID: id})
	} else {
		row, err = q.GetTask(ctx, workdb.GetTaskParams{OrganizationID: p.OrganizationID, ID: id})
	}
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (row.DeletedAt.Valid || !vis.Allows(row.OwnerMembershipID, row.OwnerTeamID))) {
		return workdb.Task{}, ErrNotFound
	}
	return row, err
}

func (s *Service) load(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID) (Task, error) {
	row, err := workdb.New(tx).GetTask(ctx, workdb.GetTaskParams{OrganizationID: orgID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return Task{}, ErrNotFound
	}
	return fromRow(row), err
}

func (s *Service) Get(ctx context.Context, p authorization.Principal, id uuid.UUID) (Task, error) {
	var out Task
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		row, err := access(ctx, tx, p, id, authorization.TaskRead, false)
		out = fromRow(row)
		return err
	})
	return out, err
}

func (s *Service) Update(ctx context.Context, p authorization.Principal, id uuid.UUID, in Input) (Task, error) {
	if err := in.normalize(); err != nil {
		return Task{}, err
	}
	var out Task
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		row, err := access(ctx, tx, p, id, authorization.TaskManage, false)
		if err != nil {
			return err
		}
		if err := checkLinks(ctx, tx, p, in); err != nil {
			return err
		}
		owner := uuidPtr(row.OwnerMembershipID)
		if in.OwnerMembershipID != nil {
			if err := contact.CheckOwner(ctx, tx, p, authorization.TaskManage, in.OwnerMembershipID, in.OwnerTeamID); err != nil {
				return err
			}
			owner = in.OwnerMembershipID
		}
		var rec []byte
		if in.Recurrence != nil {
			rec, _ = json.Marshal(in.Recurrence)
		}
		updated, err := workdb.New(tx).UpdateTask(ctx, workdb.UpdateTaskParams{OrganizationID: p.OrganizationID, ID: id, ExpectedVersion: in.ExpectedVersion,
			Title: in.Title, Description: text(in.Description), TaskType: in.Type, Priority: in.Priority, OwnerMembershipID: nullUUID(owner),
			OwnerTeamID: nullUUID(in.OwnerTeamID), ContactID: nullUUID(in.ContactID), CompanyID: nullUUID(in.CompanyID), LeadID: nullUUID(in.LeadID),
			DealID: nullUUID(in.DealID), DueAt: ts(in.DueAt), ReminderAt: ts(in.ReminderAt), Recurrence: rec})
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.VersionConflict
		}
		if err := contact.FKError(err); err != nil {
			return err
		}
		if !timesEqual(row.ReminderAt, updated.ReminderAt) || !timesEqual(row.DueAt, updated.DueAt) {
			if err := s.scheduleReminders(ctx, tx, p.OrganizationID, updated); err != nil {
				return err
			}
		}
		out = fromRow(updated)
		return nil
	})
	return out, err
}

// SetStatus moves a task through pending → in_progress → completed |
// cancelled. Completing a recurring task creates its next occurrence once.
func (s *Service) SetStatus(ctx context.Context, p authorization.Principal, id uuid.UUID, status string) (Task, error) {
	if status != "pending" && status != "in_progress" && status != "completed" && status != "cancelled" {
		return Task{}, apperr.Field("status", "Use pending, in_progress, completed or cancelled.")
	}
	var out Task
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		row, err := access(ctx, tx, p, id, authorization.TaskManage, true)
		if err != nil {
			return err
		}
		if row.Status == status {
			out = fromRow(row)
			return nil // idempotent
		}
		completed := pgtype.Timestamptz{}
		if status == "completed" {
			completed = pgtype.Timestamptz{Time: time.Now(), Valid: true}
		}
		updated, err := workdb.New(tx).SetTaskStatus(ctx, workdb.SetTaskStatusParams{OrganizationID: p.OrganizationID, ID: id, Status: status, CompletedAt: completed})
		if err != nil {
			return err
		}
		if status == "completed" {
			if err := s.afterComplete(ctx, tx, p, updated); err != nil {
				return err
			}
		}
		if _, err := events.Append(ctx, tx, events.Event{OrganizationID: p.OrganizationID, Type: "task." + map[string]string{
			"completed": "completed", "cancelled": "cancelled", "pending": "reopened", "in_progress": "started"}[status],
			AggregateType: "task", AggregateID: id, AggregateVersion: updated.Version}); err != nil {
			return err
		}
		out = fromRow(updated)
		return nil
	})
	return out, err
}

func (s *Service) afterComplete(ctx context.Context, tx pgx.Tx, p authorization.Principal, t workdb.Task) error {
	if err := activity.Record(ctx, tx, activity.Entry{OrganizationID: p.OrganizationID, ActorID: p.MembershipID, ContactID: nullOrNil(t.ContactID),
		LeadID: nullOrNil(t.LeadID), DealID: nullOrNil(t.DealID), CompanyID: nullOrNil(t.CompanyID), Type: "task.completed",
		Description: "Completed: " + t.Title, Metadata: map[string]any{"task_id": t.ID, "task_type": t.TaskType}}); err != nil {
		return err
	}
	if outreachTypes[t.TaskType] {
		if t.ContactID.Valid {
			if _, err := tx.Exec(ctx, "UPDATE contacts SET last_contacted_at = now() WHERE organization_id = $1 AND id = $2", p.OrganizationID, t.ContactID.UUID); err != nil {
				return err
			}
		}
		if t.LeadID.Valid { // first outreach marks the lead contacted
			if _, err := tx.Exec(ctx, `WITH changed AS (
					UPDATE leads SET first_response_at = COALESCE(first_response_at, now()),
					  status = CASE WHEN status IN ('new', 'assigned') THEN 'contacted' ELSE status END,
					  last_activity_at = now(), version = version + 1, updated_at = now()
					WHERE organization_id = $1 AND id = $2 AND deleted_at IS NULL
					RETURNING status, (SELECT status FROM leads WHERE organization_id = $1 AND id = $2) AS old_status)
				INSERT INTO lead_status_history (id, organization_id, lead_id, previous_status, new_status, changed_by, reason)
				SELECT gen_random_uuid(), $1, $2, old_status, status, $3, 'outreach task completed' FROM changed WHERE status <> old_status`,
				p.OrganizationID, t.LeadID.UUID, p.MembershipID); err != nil {
				return err
			}
		}
	}
	if len(t.Recurrence) == 0 || !t.DueAt.Valid {
		return nil
	}
	var rec Recurrence
	if err := json.Unmarshal(t.Recurrence, &rec); err != nil {
		return nil
	}
	var tz string
	if err := tx.QueryRow(ctx, "SELECT timezone FROM organizations WHERE id = $1", p.OrganizationID).Scan(&tz); err != nil {
		return err
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		loc = time.UTC
	}
	nextDue, ok := rec.next(t.DueAt.Time, loc)
	if !ok {
		return nil
	}
	var reminder *time.Time
	if t.ReminderAt.Valid {
		r := nextDue.Add(t.ReminderAt.Time.Sub(t.DueAt.Time))
		reminder = &r
	}
	in := Input{Title: t.Title, Description: textPtr(t.Description), Type: t.TaskType, Priority: t.Priority, OwnerTeamID: uuidPtr(t.OwnerTeamID),
		ContactID: uuidPtr(t.ContactID), CompanyID: uuidPtr(t.CompanyID), LeadID: uuidPtr(t.LeadID), DealID: uuidPtr(t.DealID),
		DueAt: &nextDue, ReminderAt: reminder, Recurrence: &rec}
	_, err = s.insert(ctx, tx, p, in, uuidPtr(t.OwnerMembershipID), uuid.NullUUID{UUID: t.ID, Valid: true})
	if isUnique(err) { // successor already exists (double completion)
		return nil
	}
	return err
}

func (s *Service) Delete(ctx context.Context, p authorization.Principal, id uuid.UUID) error {
	return database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		if _, err := access(ctx, tx, p, id, authorization.TaskManage, true); err != nil {
			return err
		}
		_, err := workdb.New(tx).SetTaskDeleted(ctx, workdb.SetTaskDeletedParams{OrganizationID: p.OrganizationID, ID: id,
			DeletedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true}})
		return err
	})
}

type ListFilter struct {
	OwnerID, ContactID, LeadID, DealID *uuid.UUID
	Status                             string
	OpenOnly, OverdueOnly              bool
	DueBefore, DueAfter                *time.Time
	Limit, Offset                      int
}

func (s *Service) List(ctx context.Context, p authorization.Principal, f ListFilter) ([]Task, error) {
	var out []Task
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		vis, err := authorization.VisibilityFor(ctx, tx, p, authorization.TaskRead)
		if err != nil {
			return err
		}
		params := workdb.ListTasksParams{OrganizationID: p.OrganizationID, AllVisible: vis.All, OwnerIds: vis.Owners(), TeamIds: vis.Teams(),
			OwnerMembershipID: nullUUID(f.OwnerID), ContactID: nullUUID(f.ContactID), LeadID: nullUUID(f.LeadID), DealID: nullUUID(f.DealID),
			OpenOnly: f.OpenOnly, OverdueOnly: f.OverdueOnly, DueBefore: ts(f.DueBefore), DueAfter: ts(f.DueAfter),
			RowLimit: int32(f.Limit), RowOffset: int32(f.Offset)}
		if f.Status != "" {
			params.Status = pgtype.Text{String: f.Status, Valid: true}
		}
		rows, err := workdb.New(tx).ListTasks(ctx, params)
		for _, r := range rows {
			t := fromRow(workdb.Task{ID: r.ID, OrganizationID: r.OrganizationID, Title: r.Title, Description: r.Description, TaskType: r.TaskType,
				Priority: r.Priority, Status: r.Status, OwnerMembershipID: r.OwnerMembershipID, OwnerTeamID: r.OwnerTeamID, CreatedBy: r.CreatedBy,
				ContactID: r.ContactID, CompanyID: r.CompanyID, LeadID: r.LeadID, DealID: r.DealID, DueAt: r.DueAt, ReminderAt: r.ReminderAt,
				CompletedAt: r.CompletedAt, Recurrence: r.Recurrence, ParentTaskID: r.ParentTaskID, Version: r.Version, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt})
			t.OwnerName, t.ContactName, t.LeadTitle, t.DealTitle = textPtr(r.OwnerName), textPtr(r.ContactName), textPtr(r.LeadTitle), textPtr(r.DealTitle)
			out = append(out, t)
		}
		return err
	})
	return out, err
}

func fromRow(r workdb.Task) Task {
	t := Task{ID: r.ID, Title: r.Title, Description: textPtr(r.Description), Type: r.TaskType, Priority: r.Priority, Status: r.Status,
		OwnerMembershipID: uuidPtr(r.OwnerMembershipID), OwnerTeamID: uuidPtr(r.OwnerTeamID), CreatedBy: uuidPtr(r.CreatedBy),
		ContactID: uuidPtr(r.ContactID), CompanyID: uuidPtr(r.CompanyID), LeadID: uuidPtr(r.LeadID), DealID: uuidPtr(r.DealID),
		DueAt: timePtr(r.DueAt), ReminderAt: timePtr(r.ReminderAt), CompletedAt: timePtr(r.CompletedAt), ParentTaskID: uuidPtr(r.ParentTaskID),
		Version: r.Version, CreatedAt: r.CreatedAt.Time, UpdatedAt: r.UpdatedAt.Time}
	if len(r.Recurrence) > 0 {
		var rec Recurrence
		if json.Unmarshal(r.Recurrence, &rec) == nil {
			t.Recurrence = &rec
		}
	}
	// Overdue is computed, never stored (B§7.10).
	t.IsOverdue = (r.Status == "pending" || r.Status == "in_progress") && r.DueAt.Valid && r.DueAt.Time.Before(time.Now())
	return t
}

// Helpers -------------------------------------------------------------------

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

func ts(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *t, Valid: true}
}

func timePtr(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	v := t.Time
	return &v
}

func timesEqual(a, b pgtype.Timestamptz) bool {
	return a.Valid == b.Valid && (!a.Valid || a.Time.Equal(b.Time))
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

func nullOrNil(n uuid.NullUUID) uuid.UUID {
	if !n.Valid {
		return uuid.Nil
	}
	return n.UUID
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

func isUnique(err error) bool {
	return err != nil && strings.Contains(err.Error(), "SQLSTATE 23505")
}
