package task

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Okemwag/rominopage/backend/db/generated/workdb"
	"github.com/Okemwag/rominopage/backend/internal/notification"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/events"
	"github.com/Okemwag/rominopage/backend/internal/platform/ids"
	"github.com/Okemwag/rominopage/backend/internal/platform/jobs"
	"github.com/Okemwag/rominopage/backend/internal/platform/mail"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
)

// ReminderArgs fires at a task's reminder or due time, or an appointment's
// reminder time. At pins the job to the schedule it was created for; a
// rescheduled record makes older jobs stale and they do nothing.
type ReminderArgs struct {
	OrganizationID uuid.UUID `json:"organization_id"`
	TaskID         uuid.UUID `json:"task_id,omitempty"`
	AppointmentID  uuid.UUID `json:"appointment_id,omitempty"`
	Type           string    `json:"type"` // reminder | overdue | appointment
	At             int64     `json:"at"`
}

func (ReminderArgs) Kind() string { return "task.reminder" }
func (ReminderArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueScheduled, MaxAttempts: 10}
}

type ReminderWorker struct {
	river.WorkerDefaults[ReminderArgs]
	Pool       *pgxpool.Pool
	Mailer     mail.Sender
	WebBaseURL string
}

type reminderEmail struct {
	to, template string
	data         map[string]string
	key          string
}

func (w *ReminderWorker) Work(ctx context.Context, job *river.Job[ReminderArgs]) error {
	var email *reminderEmail
	err := database.InTenantTx(ctx, w.Pool, job.Args.OrganizationID, func(tx pgx.Tx) error {
		var err error
		if job.Args.Type == "appointment" {
			email, err = w.appointment(ctx, tx, job.Args)
		} else {
			email, err = w.task(ctx, tx, job.Args)
		}
		return err
	})
	if err != nil || email == nil {
		return err
	}
	rendered, err := notification.RenderEmail(email.template, email.data)
	if err != nil {
		return river.JobCancel(err)
	}
	err = w.Mailer.Send(ctx, mail.Message{To: email.to, Subject: rendered.Subject, HTML: rendered.HTML, Text: rendered.Text, IdempotencyKey: email.key})
	if errors.Is(err, mail.ErrPermanent) {
		return river.JobCancel(err)
	}
	return err
}

func orgLocation(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) (*time.Location, string) {
	var tz, slug string
	_ = tx.QueryRow(ctx, "SELECT timezone, slug FROM organizations WHERE id = $1", orgID).Scan(&tz, &slug)
	loc, err := time.LoadLocation(tz)
	if err != nil {
		loc = time.UTC
	}
	return loc, slug
}

func (w *ReminderWorker) task(ctx context.Context, tx pgx.Tx, a ReminderArgs) (*reminderEmail, error) {
	q := workdb.New(tx)
	t, err := q.GetTask(ctx, workdb.GetTaskParams{OrganizationID: a.OrganizationID, ID: a.TaskID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	scheduled := t.ReminderAt
	if a.Type == "overdue" {
		scheduled = t.DueAt
	}
	stale := !scheduled.Valid || scheduled.Time.Unix() != a.At
	if stale || t.DeletedAt.Valid || (t.Status != "pending" && t.Status != "in_progress") || !t.OwnerMembershipID.Valid {
		return nil, nil
	}
	loc, slug := orgLocation(ctx, tx, a.OrganizationID)
	title, ntype := "Reminder: "+t.Title, "task.reminder"
	if a.Type == "overdue" {
		title, ntype = "Overdue: "+t.Title, "task.overdue"
		if _, err := events.Append(ctx, tx, events.Event{OrganizationID: a.OrganizationID, Type: "task.overdue", AggregateType: "task",
			AggregateID: t.ID, AggregateVersion: t.Version}); err != nil {
			return nil, err
		}
	}
	due := "soon"
	if t.DueAt.Valid {
		due = "at " + t.DueAt.Time.In(loc).Format("Mon 2 Jan, 15:04")
	}
	if err := q.InsertNotification(ctx, workdb.InsertNotificationParams{ID: ids.New(), OrganizationID: a.OrganizationID,
		RecipientMembershipID: t.OwnerMembershipID.UUID, NotificationType: ntype, Title: title, Body: "Due " + due,
		EntityType: pgtype.Text{String: "task", Valid: true}, EntityID: uuid.NullUUID{UUID: t.ID, Valid: true},
		DedupeKey: pgtype.Text{String: fmt.Sprintf("%s:%s:%d", a.Type, t.ID, a.At), Valid: true}}); err != nil {
		return nil, err
	}
	if a.Type == "overdue" {
		return nil, nil // overdue is in-app only; the reminder already emailed
	}
	m, err := q.MemberContact(ctx, workdb.MemberContactParams{OrganizationID: a.OrganizationID, ID: t.OwnerMembershipID.UUID})
	if err != nil || m.Status != "active" {
		return nil, err
	}
	return &reminderEmail{to: m.Email, template: "task_reminder", key: fmt.Sprintf("task-reminder-%s-%d", t.ID, a.At),
		data: map[string]string{"Name": m.FullName, "Title": t.Title, "Due": due, "Link": w.WebBaseURL + "/" + slug + "/tasks"}}, nil
}

func (w *ReminderWorker) appointment(ctx context.Context, tx pgx.Tx, a ReminderArgs) (*reminderEmail, error) {
	q := workdb.New(tx)
	ap, err := q.GetAppointment(ctx, workdb.GetAppointmentParams{OrganizationID: a.OrganizationID, ID: a.AppointmentID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !ap.ReminderAt.Valid || ap.ReminderAt.Time.Unix() != a.At || ap.Status != "scheduled" || ap.DeletedAt.Valid {
		return nil, nil
	}
	loc, slug := orgLocation(ctx, tx, a.OrganizationID)
	starts := ap.StartsAt.Time.In(loc).Format("Mon 2 Jan, 15:04")
	if err := q.InsertNotification(ctx, workdb.InsertNotificationParams{ID: ids.New(), OrganizationID: a.OrganizationID,
		RecipientMembershipID: ap.OwnerMembershipID, NotificationType: "appointment.reminder", Title: "Upcoming: " + ap.Title, Body: "Starts " + starts,
		EntityType: pgtype.Text{String: "appointment", Valid: true}, EntityID: uuid.NullUUID{UUID: ap.ID, Valid: true},
		DedupeKey: pgtype.Text{String: fmt.Sprintf("appointment:%s:%d", ap.ID, a.At), Valid: true}}); err != nil {
		return nil, err
	}
	m, err := q.MemberContact(ctx, workdb.MemberContactParams{OrganizationID: a.OrganizationID, ID: ap.OwnerMembershipID})
	if err != nil || m.Status != "active" {
		return nil, err
	}
	return &reminderEmail{to: m.Email, template: "appointment_reminder", key: fmt.Sprintf("appointment-reminder-%s-%d", ap.ID, a.At),
		data: map[string]string{"Name": m.FullName, "Title": ap.Title, "Starts": starts, "Location": ap.Location.String, "Link": w.WebBaseURL + "/" + slug + "/calendar"}}, nil
}
