package dataio

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/Okemwag/rominopage/backend/db/generated/activitydb"
	"github.com/Okemwag/rominopage/backend/db/generated/workdb"
	"github.com/Okemwag/rominopage/backend/internal/audit"
	"github.com/Okemwag/rominopage/backend/internal/authorization"
	"github.com/Okemwag/rominopage/backend/internal/contact"
	"github.com/Okemwag/rominopage/backend/internal/lead"
	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/ids"
	"github.com/Okemwag/rominopage/backend/internal/platform/money"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
)

type ImportWorker struct {
	river.WorkerDefaults[ImportArgs]
	Pool     *pgxpool.Pool
	Authz    *authorization.Service
	Contacts *contact.Service
	Leads    *lead.Service
}

const maxReportedErrors = 500

type counts struct {
	created, updated, skipped, failed int32
	errors                            []RowError
}

func (c *counts) fail(row int, err error) {
	c.failed++
	if len(c.errors) < maxReportedErrors {
		msg := err.Error()
		var ae *apperr.Error
		if errors.As(err, &ae) {
			msg = ae.Detail
			for _, f := range ae.Fields {
				msg = f.Field + ": " + f.Message
			}
		}
		c.errors = append(c.errors, RowError{Row: row, Message: msg})
	}
}

// Work runs the whole import in one transaction with a savepoint per row, so
// a crash rolls everything back and the retry starts clean.
func (w *ImportWorker) Work(ctx context.Context, job *river.Job[ImportArgs]) error {
	a := job.Args
	var imp workdb.DataImport
	err := database.InTenantTx(ctx, w.Pool, a.OrganizationID, func(tx pgx.Tx) error {
		q := workdb.New(tx)
		var err error
		if imp, err = q.GetImport(ctx, workdb.GetImportParams{OrganizationID: a.OrganizationID, ID: a.ImportID}); err != nil {
			return err
		}
		if imp.Status == "completed" || imp.Status == "failed" {
			return nil
		}
		_, err = tx.Exec(ctx, "UPDATE data_imports SET status = 'processing', started_at = COALESCE(started_at, now()) WHERE organization_id = $1 AND id = $2", a.OrganizationID, a.ImportID)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return river.JobCancel(err)
	}
	if err != nil || imp.Status == "completed" || imp.Status == "failed" {
		return err
	}
	p, err := w.Authz.Resolve(ctx, a.OrganizationID, a.UserID)
	if err != nil {
		return w.finish(ctx, a, "failed", counts{errors: []RowError{{Row: 0, Message: "The member who started this import no longer has access."}}})
	}
	rows, _, err := readTable(imp.Filename, imp.FileData)
	if err != nil || len(rows) < 2 {
		return w.finish(ctx, a, "failed", counts{errors: []RowError{{Message: "The file could not be read."}}})
	}
	mapping := map[string]string{}
	_ = json.Unmarshal(imp.Mapping, &mapping)
	colIndex := map[string]int{}
	for i, h := range rows[0] {
		if field, ok := mapping[h]; ok {
			colIndex[field] = i
		}
	}
	var c counts
	ctx = database.WithUser(ctx, a.UserID)
	err = database.InTenantTx(ctx, w.Pool, a.OrganizationID, func(tx pgx.Tx) error {
		companies := newCompanyCache()
		for i, raw := range rows[1:] {
			rowNum := i + 2 // 1-based, after the header
			get := func(field string) string {
				if idx, ok := colIndex[field]; ok && idx < len(raw) {
					return strings.TrimSpace(raw[idx])
				}
				return ""
			}
			if isBlank(raw) {
				c.skipped++
				continue
			}
			sp, err := tx.Begin(ctx) // savepoint
			if err != nil {
				return err
			}
			outcome, rowErr := w.importRow(ctx, sp, p, imp.EntityType, imp.DuplicateStrategy, get, companies)
			if rowErr != nil {
				_ = sp.Rollback(ctx)
				companies.discard() // companies created by this row were rolled back too
				if errors.Is(rowErr, context.Canceled) || errors.Is(rowErr, context.DeadlineExceeded) {
					return rowErr
				}
				c.fail(rowNum, rowErr)
				continue
			}
			if err := sp.Commit(ctx); err != nil {
				return err
			}
			companies.commit()
			switch outcome {
			case "created":
				c.created++
			case "updated":
				c.updated++
			default:
				c.skipped++
			}
		}
		return nil
	})
	if err != nil {
		return err // whole import retried
	}
	status := "completed"
	if c.created+c.updated == 0 && c.failed > 0 {
		status = "failed"
	}
	return w.finish(ctx, a, status, c)
}

func isBlank(row []string) bool {
	for _, v := range row {
		if strings.TrimSpace(v) != "" {
			return false
		}
	}
	return true
}

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func (w *ImportWorker) contactInput(ctx context.Context, tx pgx.Tx, p authorization.Principal, get func(string) string, companies *companyCache) (contact.CreateInput, error) {
	in := contact.CreateInput{FirstName: strPtr(get("first_name")), LastName: strPtr(get("last_name")), DisplayName: strPtr(get("display_name")),
		JobTitle: strPtr(get("job_title")), Address: strPtr(get("address")), City: strPtr(get("city")), CountryCode: strPtr(get("country_code")),
		LifecycleStatus: strings.ToLower(get("lifecycle_status")), SourceType: strPtr("import"), WhatsApp: strPtr(get("whatsapp"))}
	for _, f := range []string{"phone", "phone_2"} {
		if v := get(f); v != "" {
			in.Phones = append(in.Phones, v)
		}
	}
	for _, f := range []string{"email", "email_2"} {
		if v := get(f); v != "" {
			in.Emails = append(in.Emails, v)
		}
	}
	if t := get("tags"); t != "" {
		for _, tag := range strings.Split(t, ",") {
			if tag = strings.TrimSpace(tag); tag != "" {
				in.Tags = append(in.Tags, tag)
			}
		}
	}
	if name := get("company"); name != "" {
		key := strings.ToLower(name)
		id, ok := companies.get(key)
		if !ok {
			err := tx.QueryRow(ctx, "SELECT id FROM companies WHERE organization_id = $1 AND lower(name) = $2 AND deleted_at IS NULL LIMIT 1", p.OrganizationID, key).Scan(&id)
			if errors.Is(err, pgx.ErrNoRows) {
				id = ids.New()
				_, err = tx.Exec(ctx, "INSERT INTO companies (id, organization_id, name, owner_membership_id) VALUES ($1, $2, $3, $4)", id, p.OrganizationID, name, p.MembershipID)
			}
			if err != nil {
				return in, err
			}
			companies.put(key, id)
		}
		in.CompanyID = &id
	}
	if in.DisplayName == nil && in.FirstName == nil && in.LastName == nil {
		switch {
		case len(in.Phones) > 0:
			in.DisplayName = &in.Phones[0]
		case len(in.Emails) > 0:
			in.DisplayName = &in.Emails[0]
		}
	}
	return in, nil
}

func (w *ImportWorker) importRow(ctx context.Context, tx pgx.Tx, p authorization.Principal, entity, strategy string, get func(string) string, companies *companyCache) (string, error) {
	cin, err := w.contactInput(ctx, tx, p, get, companies)
	if err != nil {
		return "", err
	}
	if entity == "contact" {
		var contactID uuid.UUID
		outcome := "created"
		switch strategy {
		case "create":
			cin.AllowDuplicate = true
			c, err := w.Contacts.CreateTx(ctx, tx, p, cin)
			if err != nil {
				return "", err
			}
			contactID = c.ID
		default:
			matches, err := w.Contacts.MatchesTx(ctx, tx, p, cin)
			if err != nil {
				return "", err
			}
			distinct := map[uuid.UUID]bool{}
			for _, m := range matches {
				distinct[m.ContactID] = true
			}
			switch {
			case len(distinct) == 0:
				cin.AllowDuplicate = true
				c, err := w.Contacts.CreateTx(ctx, tx, p, cin)
				if err != nil {
					return "", err
				}
				contactID = c.ID
			case strategy == "skip":
				return "skipped", nil
			case len(distinct) > 1:
				return "", apperr.Conflict("Matches more than one existing contact; resolve manually.")
			default:
				contactID = matches[0].ContactID
				if err := w.Contacts.FillTx(ctx, tx, p, contactID, cin); err != nil {
					return "", err
				}
				outcome = "updated"
			}
		}
		if note := get("note"); note != "" {
			if _, err := activitydb.New(tx).InsertNote(ctx, activitydb.InsertNoteParams{ID: ids.New(), OrganizationID: p.OrganizationID,
				EntityType: "contact", EntityID: contactID, AuthorMembershipID: p.MembershipID, Body: note}); err != nil {
				return "", err
			}
		}
		return outcome, nil
	}

	lin := lead.CreateInput{Title: get("title"), Description: strPtr(get("description")), Contact: &cin, SourceType: orDefault(get("source_type"), "import"),
		Priority: strings.ToLower(get("priority")), Currency: strings.ToUpper(get("currency")), ProductInterest: strPtr(get("product_interest")),
		Requirements: strPtr(get("requirements")), Tags: cin.Tags}
	if tf := strings.ToLower(get("purchase_timeframe")); tf != "" {
		lin.PurchaseTimeframe = &tf
	}
	if lin.Title == "" {
		lin.Title = "Imported lead"
		if lin.ProductInterest != nil {
			lin.Title = *lin.ProductInterest
		}
	}
	if b := get("budget"); b != "" {
		currency := lin.Currency
		if currency == "" {
			if err := tx.QueryRow(ctx, "SELECT currency FROM organizations WHERE id = $1", p.OrganizationID).Scan(&currency); err != nil {
				return "", err
			}
		}
		m, err := money.ParseMajor(b, currency)
		if err != nil {
			return "", fmt.Errorf("budget %q is not an amount in %s", b, currency)
		}
		lin.BudgetMinor = &m
	}
	res, err := w.Leads.CreateTx(ctx, tx, p, lin)
	if err != nil {
		return "", err
	}
	if note := get("note"); note != "" {
		if _, err := activitydb.New(tx).InsertNote(ctx, activitydb.InsertNoteParams{ID: ids.New(), OrganizationID: p.OrganizationID,
			EntityType: "lead", EntityID: res.Lead.ID, AuthorMembershipID: p.MembershipID, Body: note}); err != nil {
			return "", err
		}
	}
	return "created", nil
}

func (w *ImportWorker) finish(ctx context.Context, a ImportArgs, status string, c counts) error {
	if c.errors == nil {
		c.errors = []RowError{}
	}
	errs, _ := json.Marshal(c.errors)
	return database.InTenantTx(ctx, w.Pool, a.OrganizationID, func(tx pgx.Tx) error {
		if err := workdb.New(tx).FinishImport(ctx, workdb.FinishImportParams{OrganizationID: a.OrganizationID, ID: a.ImportID, Status: status,
			CreatedRows: c.created, UpdatedRows: c.updated, SkippedRows: c.skipped, FailedRows: c.failed, Errors: errs}); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{OrganizationID: a.OrganizationID, ActorType: audit.ActorSystem, Action: "data.import_" + status,
			ResourceType: "import", ResourceID: a.ImportID, Changes: map[string]audit.Change{"created": {After: c.created}, "updated": {After: c.updated},
				"skipped": {After: c.skipped}, "failed": {After: c.failed}}})
	})
}

func orDefault(s, d string) string {
	if s == "" {
		return d
	}
	return s
}

// companyCache remembers company IDs by lower-cased name during an import.
// Companies created by a row are pending until that row's savepoint commits,
// so a failed row can't leave later rows pointing at a rolled-back company.
type companyCache struct{ committed, pending map[string]uuid.UUID }

func newCompanyCache() *companyCache {
	return &companyCache{committed: map[string]uuid.UUID{}, pending: map[string]uuid.UUID{}}
}

func (c *companyCache) get(key string) (uuid.UUID, bool) {
	if id, ok := c.pending[key]; ok {
		return id, true
	}
	id, ok := c.committed[key]
	return id, ok
}

func (c *companyCache) put(key string, id uuid.UUID) { c.pending[key] = id }

func (c *companyCache) commit() {
	for k, v := range c.pending {
		c.committed[k] = v
	}
	clear(c.pending)
}

func (c *companyCache) discard() { clear(c.pending) }
