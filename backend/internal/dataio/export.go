package dataio

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Okemwag/rominopage/backend/db/generated/workdb"
	"github.com/Okemwag/rominopage/backend/internal/audit"
	"github.com/Okemwag/rominopage/backend/internal/authorization"
	"github.com/Okemwag/rominopage/backend/internal/contact"
	"github.com/Okemwag/rominopage/backend/internal/deal"
	"github.com/Okemwag/rominopage/backend/internal/lead"
	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/ids"
	"github.com/Okemwag/rominopage/backend/internal/platform/jobs"
	"github.com/Okemwag/rominopage/backend/internal/platform/pagination"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
)

const maxExportRows = 50000

type Export struct {
	ID          uuid.UUID  `json:"id"`
	EntityType  string     `json:"entity_type"`
	Status      string     `json:"status"`
	RowCount    int32      `json:"row_count"`
	Error       *string    `json:"error"`
	CreatedAt   time.Time  `json:"created_at"`
	CompletedAt *time.Time `json:"completed_at"`
	ExpiresAt   time.Time  `json:"expires_at"`
}

// StartExport queues a CSV export of what the member can see (data.export).
func (s *Service) StartExport(ctx context.Context, p authorization.Principal, entity string) (Export, error) {
	if err := p.Require(authorization.DataExport); err != nil {
		return Export{}, err
	}
	if entity != "contact" && entity != "lead" && entity != "deal" {
		return Export{}, apperr.Field("entity_type", "Export contacts, leads or deals.")
	}
	var out Export
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		row, err := workdb.New(tx).InsertExport(ctx, workdb.InsertExportParams{ID: ids.New(), OrganizationID: p.OrganizationID, EntityType: entity,
			Filters: []byte("{}"), CreatedBy: p.MembershipID})
		if err != nil {
			return err
		}
		out = Export{ID: row.ID, EntityType: row.EntityType, Status: row.Status, CreatedAt: row.CreatedAt.Time, ExpiresAt: row.ExpiresAt.Time}
		if _, err := s.Jobs.InsertTx(ctx, tx, ExportArgs{OrganizationID: p.OrganizationID, ExportID: row.ID, UserID: p.UserID}, nil); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{OrganizationID: p.OrganizationID, ActorType: audit.ActorUser, ActorID: p.UserID,
			Action: "data.export_requested", ResourceType: "export", ResourceID: row.ID, Changes: map[string]audit.Change{"entity_type": {After: entity}}})
	})
	return out, err
}

func exportFrom(r workdb.DataExport) Export {
	e := Export{ID: r.ID, EntityType: r.EntityType, Status: r.Status, RowCount: r.RowCount, CreatedAt: r.CreatedAt.Time, ExpiresAt: r.ExpiresAt.Time}
	if r.Error.Valid {
		e.Error = &r.Error.String
	}
	if r.CompletedAt.Valid {
		t := r.CompletedAt.Time
		e.CompletedAt = &t
	}
	return e
}

func (s *Service) ListExports(ctx context.Context, p authorization.Principal) ([]Export, error) {
	var out []Export
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		rows, err := workdb.New(tx).ListExports(ctx, workdb.ListExportsParams{OrganizationID: p.OrganizationID, CreatedBy: p.MembershipID})
		for _, r := range rows {
			out = append(out, exportFrom(workdb.DataExport{ID: r.ID, EntityType: r.EntityType, Status: r.Status, RowCount: r.RowCount, Error: r.Error,
				CreatedAt: r.CreatedAt, CompletedAt: r.CompletedAt, ExpiresAt: r.ExpiresAt}))
		}
		return err
	})
	return out, err
}

// Download returns the CSV. Only the member who requested it may download.
func (s *Service) Download(ctx context.Context, p authorization.Principal, id uuid.UUID) (string, []byte, error) {
	// Re-checked at download time: losing data.export also ends access to earlier files.
	if err := p.Require(authorization.DataExport); err != nil {
		return "", nil, err
	}
	var name string
	var data []byte
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		row, err := workdb.New(tx).GetExport(ctx, workdb.GetExportParams{OrganizationID: p.OrganizationID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && row.CreatedBy != p.MembershipID) {
			return apperr.NotFound("Export not found.")
		}
		if err != nil {
			return err
		}
		if row.Status != "completed" || row.ExpiresAt.Time.Before(time.Now()) {
			return apperr.Conflict("This export is not ready or has expired.")
		}
		name = fmt.Sprintf("salesflow-%ss-%s.csv", row.EntityType, row.CreatedAt.Time.Format("2006-01-02"))
		data = row.FileData
		return audit.Record(ctx, tx, audit.Entry{OrganizationID: p.OrganizationID, ActorType: audit.ActorUser, ActorID: p.UserID,
			Action: "data.export_downloaded", ResourceType: "export", ResourceID: id})
	})
	return name, data, err
}

type ExportArgs struct {
	OrganizationID uuid.UUID `json:"organization_id"`
	ExportID       uuid.UUID `json:"export_id"`
	UserID         uuid.UUID `json:"user_id"`
}

func (ExportArgs) Kind() string { return "dataio.export" }
func (ExportArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueExports, MaxAttempts: 3}
}

type ExportWorker struct {
	river.WorkerDefaults[ExportArgs]
	Pool     *pgxpool.Pool
	Authz    *authorization.Service
	Contacts *contact.Service
	Leads    *lead.Service
	Deals    *deal.Service
}

func s(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

func t(v *time.Time) string {
	if v == nil {
		return ""
	}
	return v.UTC().Format(time.RFC3339)
}

func (w *ExportWorker) Work(ctx context.Context, job *river.Job[ExportArgs]) error {
	a := job.Args
	var exp workdb.DataExport
	if err := database.InTenantTx(ctx, w.Pool, a.OrganizationID, func(tx pgx.Tx) error {
		var err error
		exp, err = workdb.New(tx).GetExport(ctx, workdb.GetExportParams{OrganizationID: a.OrganizationID, ID: a.ExportID})
		return err
	}); err != nil {
		return err
	}
	if exp.Status == "completed" {
		return nil
	}
	p, err := w.Authz.Resolve(ctx, a.OrganizationID, a.UserID)
	if err != nil || !p.Can(authorization.DataExport) {
		return w.finish(ctx, a, "failed", nil, 0, "The requester no longer has export permission.")
	}
	ctx = database.WithUser(ctx, a.UserID)
	rows, err := w.collect(ctx, p, exp.EntityType)
	if err != nil {
		return err
	}
	data, err := writeCSV(rows)
	if err != nil {
		return err
	}
	return w.finish(ctx, a, "completed", data, int32(len(rows)-1), "")
}

func (w *ExportWorker) collect(ctx context.Context, p authorization.Principal, entity string) ([][]string, error) {
	var out [][]string
	page := pagination.Params{Limit: pagination.MaxLimit}
	switch entity {
	case "contact":
		out = append(out, []string{"id", "display_name", "first_name", "last_name", "primary_phone", "primary_email", "company", "job_title",
			"city", "country_code", "lifecycle_status", "owner_membership_id", "last_contacted_at", "created_at"})
		for len(out) <= maxExportRows {
			items, next, err := w.Contacts.List(ctx, p, contact.ListFilter{}, page)
			if err != nil {
				return nil, err
			}
			for _, c := range items {
				owner := ""
				if c.OwnerMembershipID != nil {
					owner = c.OwnerMembershipID.String()
				}
				out = append(out, []string{c.ID.String(), c.DisplayName, s(c.FirstName), s(c.LastName), s(c.PrimaryPhone), s(c.PrimaryEmail),
					s(c.CompanyName), s(c.JobTitle), s(c.City), s(c.CountryCode), c.LifecycleStatus, owner, t(c.LastContactedAt), c.CreatedAt.UTC().Format(time.RFC3339)})
			}
			if next == "" {
				break
			}
			if page.Cursor, err = pagination.Decode(next, "contacts"); err != nil {
				return nil, err
			}
		}
	case "lead":
		out = append(out, []string{"id", "title", "contact", "status", "priority", "temperature", "score", "source", "owner", "budget_minor",
			"currency", "product_interest", "created_at", "converted_at"})
		for len(out) <= maxExportRows {
			items, next, err := w.Leads.List(ctx, p, lead.ListFilter{}, page)
			if err != nil {
				return nil, err
			}
			for _, l := range items {
				budget := ""
				if l.BudgetMinor != nil {
					budget = fmt.Sprint(int64(*l.BudgetMinor))
				}
				out = append(out, []string{l.ID.String(), l.Title, l.ContactName, l.Status, l.Priority, l.Temperature, fmt.Sprint(l.Score),
					s(l.SourceName), s(l.OwnerName), budget, l.Currency, s(l.ProductInterest), l.CreatedAt.UTC().Format(time.RFC3339), t(l.ConvertedAt)})
			}
			if next == "" {
				break
			}
			if page.Cursor, err = pagination.Decode(next, "leads"); err != nil {
				return nil, err
			}
		}
	case "deal":
		out = append(out, []string{"id", "title", "contact", "pipeline", "stage", "status", "value_minor", "currency", "probability",
			"expected_close_date", "owner", "closed_at", "loss_reason", "created_at"})
		for len(out) <= maxExportRows {
			items, next, err := w.Deals.List(ctx, p, deal.ListFilter{}, page)
			if err != nil {
				return nil, err
			}
			for _, d := range items {
				out = append(out, []string{d.ID.String(), d.Title, d.ContactName, d.PipelineName, d.StageName, d.Status, fmt.Sprint(int64(d.ValueMinor)),
					d.Currency, fmt.Sprint(d.Probability), s(d.ExpectedCloseDate), s(d.OwnerName), t(d.ClosedAt), s(d.LossReason), d.CreatedAt.UTC().Format(time.RFC3339)})
			}
			if next == "" {
				break
			}
			if page.Cursor, err = pagination.Decode(next, "deals"); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

func (w *ExportWorker) finish(ctx context.Context, a ExportArgs, status string, data []byte, n int32, msg string) error {
	return database.InTenantTx(ctx, w.Pool, a.OrganizationID, func(tx pgx.Tx) error {
		return workdb.New(tx).FinishExport(ctx, workdb.FinishExportParams{OrganizationID: a.OrganizationID, ID: a.ExportID, Status: status,
			FileData: data, RowCount: n, Error: pgtype.Text{String: msg, Valid: msg != ""}})
	})
}
