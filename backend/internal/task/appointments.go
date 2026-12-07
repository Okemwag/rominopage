package task

import (
	"context"
	"errors"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/Okemwag/rominopage/backend/db/generated/workdb"
	"github.com/Okemwag/rominopage/backend/internal/activity"
	"github.com/Okemwag/rominopage/backend/internal/authorization"
	"github.com/Okemwag/rominopage/backend/internal/contact"
	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/events"
	"github.com/Okemwag/rominopage/backend/internal/platform/ids"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/riverqueue/river"
)

type Appointment struct {
	ID                uuid.UUID  `json:"id"`
	Title             string     `json:"title"`
	Description       *string    `json:"description"`
	Location          *string    `json:"location"`
	StartsAt          time.Time  `json:"starts_at"`
	EndsAt            time.Time  `json:"ends_at"`
	Timezone          string     `json:"timezone"`
	Status            string     `json:"status"`
	OwnerMembershipID uuid.UUID  `json:"owner_membership_id"`
	OwnerName         *string    `json:"owner_name,omitempty"`
	ContactID         *uuid.UUID `json:"contact_id"`
	ContactName       *string    `json:"contact_name,omitempty"`
	LeadID            *uuid.UUID `json:"lead_id"`
	DealID            *uuid.UUID `json:"deal_id"`
	ReminderAt        *time.Time `json:"reminder_at"`
	Version           int32      `json:"version"`
	Conflicts         []Conflict `json:"conflicts,omitempty"`
}

// Conflict is an overlapping appointment for the same owner (a warning).
type Conflict struct {
	ID       uuid.UUID `json:"id"`
	Title    string    `json:"title"`
	StartsAt time.Time `json:"starts_at"`
	EndsAt   time.Time `json:"ends_at"`
}

var ErrAppointmentNotFound = apperr.NotFound("Appointment not found.")

type AppointmentInput struct {
	ExpectedVersion   int32      `json:"expected_version"`
	Title             string     `json:"title" validate:"required,max=200"`
	Description       *string    `json:"description" validate:"omitempty,max=5000"`
	Location          *string    `json:"location" validate:"omitempty,max=300"`
	StartsAt          time.Time  `json:"starts_at" validate:"required"`
	EndsAt            time.Time  `json:"ends_at" validate:"required"`
	Timezone          string     `json:"timezone"`
	OwnerMembershipID *uuid.UUID `json:"owner_membership_id"`
	ContactID         *uuid.UUID `json:"contact_id"`
	LeadID            *uuid.UUID `json:"lead_id"`
	DealID            *uuid.UUID `json:"deal_id"`
	ReminderMinutes   *int       `json:"reminder_minutes_before" validate:"omitempty,min=0,max=10080"`
	Status            string     `json:"status"`
}

func (in *AppointmentInput) normalize(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) error {
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" {
		return apperr.Field("title", "Name the appointment.")
	}
	if !in.EndsAt.After(in.StartsAt) {
		return apperr.Field("ends_at", "The end must be after the start.")
	}
	if in.EndsAt.Sub(in.StartsAt) > 24*time.Hour {
		return apperr.Field("ends_at", "Appointments can last at most 24 hours.")
	}
	if in.Timezone == "" {
		if err := tx.QueryRow(ctx, "SELECT timezone FROM organizations WHERE id = $1", orgID).Scan(&in.Timezone); err != nil {
			return err
		}
	}
	if _, err := time.LoadLocation(in.Timezone); err != nil {
		return apperr.Field("timezone", "Use an IANA timezone such as Africa/Nairobi.")
	}
	if in.Status == "" {
		in.Status = "scheduled"
	}
	if in.Status != "scheduled" && in.Status != "completed" && in.Status != "cancelled" && in.Status != "no_show" {
		return apperr.Field("status", "Use scheduled, completed, cancelled or no_show.")
	}
	return nil
}

func (in AppointmentInput) reminder() pgtype.Timestamptz {
	minutes := 30
	if in.ReminderMinutes != nil {
		minutes = *in.ReminderMinutes
	}
	if minutes == 0 {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: in.StartsAt.Add(-time.Duration(minutes) * time.Minute), Valid: true}
}

func (s *Service) scheduleAppointment(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, a workdb.Appointment) error {
	if !a.ReminderAt.Valid || !a.ReminderAt.Time.After(time.Now()) || a.Status != "scheduled" {
		return nil
	}
	_, err := s.Jobs.InsertTx(ctx, tx, ReminderArgs{OrganizationID: orgID, AppointmentID: a.ID, Type: "appointment", At: a.ReminderAt.Time.Unix()},
		&river.InsertOpts{ScheduledAt: a.ReminderAt.Time})
	return err
}

func conflicts(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, a workdb.Appointment) ([]Conflict, error) {
	rows, err := workdb.New(tx).OverlappingAppointments(ctx, workdb.OverlappingAppointmentsParams{OrganizationID: orgID,
		OwnerMembershipID: a.OwnerMembershipID, ExcludeID: a.ID, StartsAt: a.StartsAt, EndsAt: a.EndsAt})
	var out []Conflict
	for _, r := range rows {
		out = append(out, Conflict{ID: r.ID, Title: r.Title, StartsAt: r.StartsAt.Time, EndsAt: r.EndsAt.Time})
	}
	return out, err
}

func (s *Service) CreateAppointment(ctx context.Context, p authorization.Principal, in AppointmentInput) (Appointment, error) {
	if err := p.Require(authorization.TaskManage); err != nil {
		return Appointment{}, err
	}
	var out Appointment
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		if err := in.normalize(ctx, tx, p.OrganizationID); err != nil {
			return err
		}
		if err := checkLinks(ctx, tx, p, Input{ContactID: in.ContactID, LeadID: in.LeadID, DealID: in.DealID}); err != nil {
			return err
		}
		owner := in.OwnerMembershipID
		if owner == nil {
			owner = &p.MembershipID
		}
		if err := contact.CheckOwner(ctx, tx, p, authorization.TaskManage, owner, nil); err != nil {
			return err
		}
		row, err := workdb.New(tx).InsertAppointment(ctx, workdb.InsertAppointmentParams{ID: ids.New(), OrganizationID: p.OrganizationID,
			Title: in.Title, Description: text(in.Description), Location: text(in.Location), StartsAt: pgtype.Timestamptz{Time: in.StartsAt, Valid: true},
			EndsAt: pgtype.Timestamptz{Time: in.EndsAt, Valid: true}, Timezone: in.Timezone, OwnerMembershipID: *owner,
			ContactID: nullUUID(in.ContactID), LeadID: nullUUID(in.LeadID), DealID: nullUUID(in.DealID), ReminderAt: in.reminder(),
			CreatedBy: uuid.NullUUID{UUID: p.MembershipID, Valid: true}})
		if err := contact.FKError(err); err != nil {
			return err
		}
		if err := s.scheduleAppointment(ctx, tx, p.OrganizationID, row); err != nil {
			return err
		}
		if err := activity.Record(ctx, tx, activity.Entry{OrganizationID: p.OrganizationID, ActorID: p.MembershipID, ContactID: deref(in.ContactID),
			LeadID: deref(in.LeadID), DealID: deref(in.DealID), Type: "appointment.created", Description: "Appointment: " + in.Title,
			Metadata: map[string]any{"appointment_id": row.ID, "starts_at": in.StartsAt}}); err != nil {
			return err
		}
		if _, err := events.Append(ctx, tx, events.Event{OrganizationID: p.OrganizationID, Type: "appointment.created", AggregateType: "appointment",
			AggregateID: row.ID, AggregateVersion: row.Version}); err != nil {
			return err
		}
		out = appointmentFrom(row)
		out.Conflicts, err = conflicts(ctx, tx, p.OrganizationID, row)
		return err
	})
	return out, err
}

func (s *Service) accessAppointment(ctx context.Context, tx pgx.Tx, p authorization.Principal, id uuid.UUID, perm string) (workdb.Appointment, error) {
	vis, err := authorization.VisibilityFor(ctx, tx, p, perm)
	if err != nil {
		return workdb.Appointment{}, err
	}
	row, err := workdb.New(tx).GetAppointment(ctx, workdb.GetAppointmentParams{OrganizationID: p.OrganizationID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (row.DeletedAt.Valid || !vis.Allows(uuid.NullUUID{UUID: row.OwnerMembershipID, Valid: true}, uuid.NullUUID{}))) {
		return workdb.Appointment{}, ErrAppointmentNotFound
	}
	return row, err
}

func (s *Service) GetAppointment(ctx context.Context, p authorization.Principal, id uuid.UUID) (Appointment, error) {
	var out Appointment
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		row, err := s.accessAppointment(ctx, tx, p, id, authorization.TaskRead)
		out = appointmentFrom(row)
		return err
	})
	return out, err
}

func (s *Service) UpdateAppointment(ctx context.Context, p authorization.Principal, id uuid.UUID, in AppointmentInput) (Appointment, error) {
	var out Appointment
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		cur, err := s.accessAppointment(ctx, tx, p, id, authorization.TaskManage)
		if err != nil {
			return err
		}
		if err := in.normalize(ctx, tx, p.OrganizationID); err != nil {
			return err
		}
		if err := checkLinks(ctx, tx, p, Input{ContactID: in.ContactID, LeadID: in.LeadID, DealID: in.DealID}); err != nil {
			return err
		}
		owner := cur.OwnerMembershipID
		if in.OwnerMembershipID != nil && *in.OwnerMembershipID != owner {
			if err := contact.CheckOwner(ctx, tx, p, authorization.TaskManage, in.OwnerMembershipID, nil); err != nil {
				return err
			}
			owner = *in.OwnerMembershipID
		}
		row, err := workdb.New(tx).UpdateAppointment(ctx, workdb.UpdateAppointmentParams{OrganizationID: p.OrganizationID, ID: id,
			ExpectedVersion: in.ExpectedVersion, Title: in.Title, Description: text(in.Description), Location: text(in.Location),
			StartsAt: pgtype.Timestamptz{Time: in.StartsAt, Valid: true}, EndsAt: pgtype.Timestamptz{Time: in.EndsAt, Valid: true},
			Timezone: in.Timezone, OwnerMembershipID: owner, ContactID: nullUUID(in.ContactID), LeadID: nullUUID(in.LeadID),
			DealID: nullUUID(in.DealID), ReminderAt: in.reminder(), Status: in.Status})
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.VersionConflict
		}
		if err := contact.FKError(err); err != nil {
			return err
		}
		if !timesEqual(cur.ReminderAt, row.ReminderAt) {
			if err := s.scheduleAppointment(ctx, tx, p.OrganizationID, row); err != nil {
				return err
			}
		}
		out = appointmentFrom(row)
		out.Conflicts, err = conflicts(ctx, tx, p.OrganizationID, row)
		return err
	})
	return out, err
}

// Calendar returns appointments and due tasks in [from, to) (B§7.10).
type Calendar struct {
	Appointments []Appointment `json:"appointments"`
	Tasks        []Task        `json:"tasks"`
}

func (s *Service) Calendar(ctx context.Context, p authorization.Principal, from, to time.Time, owner *uuid.UUID) (Calendar, error) {
	if !to.After(from) || to.Sub(from) > 62*24*time.Hour {
		return Calendar{}, apperr.Field("to", "Choose a range of up to 62 days.")
	}
	out := Calendar{Appointments: []Appointment{}, Tasks: []Task{}}
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		vis, err := authorization.VisibilityFor(ctx, tx, p, authorization.TaskRead)
		if err != nil {
			return err
		}
		rows, err := workdb.New(tx).ListAppointments(ctx, workdb.ListAppointmentsParams{OrganizationID: p.OrganizationID, AllVisible: vis.All,
			OwnerIds: vis.Owners(), OwnerMembershipID: nullUUID(owner), RangeStart: pgtype.Timestamptz{Time: from, Valid: true},
			RangeEnd: pgtype.Timestamptz{Time: to, Valid: true}})
		if err != nil {
			return err
		}
		for _, r := range rows {
			a := appointmentFrom(workdb.Appointment{ID: r.ID, Title: r.Title, Description: r.Description, Location: r.Location, StartsAt: r.StartsAt,
				EndsAt: r.EndsAt, Timezone: r.Timezone, Status: r.Status, OwnerMembershipID: r.OwnerMembershipID, ContactID: r.ContactID,
				LeadID: r.LeadID, DealID: r.DealID, ReminderAt: r.ReminderAt, Version: r.Version})
			a.OwnerName, a.ContactName = &r.OwnerName, textPtr(r.ContactName)
			out.Appointments = append(out.Appointments, a)
		}
		return nil
	})
	if err != nil {
		return out, err
	}
	tasks, err := s.List(ctx, p, ListFilter{OwnerID: owner, DueAfter: &from, DueBefore: &to, Limit: 500})
	if tasks != nil {
		out.Tasks = tasks
	}
	return out, err
}

func appointmentFrom(r workdb.Appointment) Appointment {
	return Appointment{ID: r.ID, Title: r.Title, Description: textPtr(r.Description), Location: textPtr(r.Location), StartsAt: r.StartsAt.Time,
		EndsAt: r.EndsAt.Time, Timezone: r.Timezone, Status: r.Status, OwnerMembershipID: r.OwnerMembershipID, ContactID: uuidPtr(r.ContactID),
		LeadID: uuidPtr(r.LeadID), DealID: uuidPtr(r.DealID), ReminderAt: timePtr(r.ReminderAt), Version: r.Version}
}
