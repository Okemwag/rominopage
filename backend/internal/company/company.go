// Package company owns businesses associated with contacts (M03; B§7.2; A§9).
// Companies are a shared directory: any member with contact.read sees them.
package company

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Okemwag/rominopage/backend/db/generated/crmdb"
	"github.com/Okemwag/rominopage/backend/internal/activity"
	"github.com/Okemwag/rominopage/backend/internal/audit"
	"github.com/Okemwag/rominopage/backend/internal/authorization"
	"github.com/Okemwag/rominopage/backend/internal/contact"
	"github.com/Okemwag/rominopage/backend/internal/customfield"
	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/http/kit"
	"github.com/Okemwag/rominopage/backend/internal/platform/ids"
	"github.com/Okemwag/rominopage/backend/internal/platform/pagination"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Company struct {
	ID                 uuid.UUID      `json:"id"`
	Name               string         `json:"name"`
	LegalName          *string        `json:"legal_name"`
	Industry           *string        `json:"industry"`
	Website            *string        `json:"website"`
	Email              *string        `json:"email"`
	Phone              *string        `json:"phone"`
	RegistrationNumber *string        `json:"registration_number"`
	Address            *string        `json:"address"`
	City               *string        `json:"city"`
	CountryCode        *string        `json:"country_code"`
	SizeRange          *string        `json:"size_range"`
	OwnerMembershipID  *uuid.UUID     `json:"owner_membership_id"`
	CustomFields       map[string]any `json:"custom_fields"`
	ContactCount       int32          `json:"contact_count"`
	Version            int32          `json:"version"`
	CreatedAt          time.Time      `json:"created_at"`
	UpdatedAt          time.Time      `json:"updated_at"`
	DeletedAt          *time.Time     `json:"deleted_at"`
}

var ErrNotFound = apperr.NotFound("Company not found.")

var sizes = map[string]bool{"1-10": true, "11-50": true, "51-200": true, "201-500": true, "501-1000": true, "1000+": true}

type Input struct {
	ExpectedVersion    int32          `json:"expected_version"`
	Name               string         `json:"name" validate:"required,max=200"`
	LegalName          *string        `json:"legal_name" validate:"omitempty,max=200"`
	Industry           *string        `json:"industry" validate:"omitempty,max=100"`
	Website            *string        `json:"website" validate:"omitempty,max=300"`
	Email              *string        `json:"email" validate:"omitempty,max=254"`
	Phone              *string        `json:"phone" validate:"omitempty,max=32"`
	RegistrationNumber *string        `json:"registration_number" validate:"omitempty,max=100"`
	Address            *string        `json:"address" validate:"omitempty,max=500"`
	City               *string        `json:"city" validate:"omitempty,max=100"`
	CountryCode        *string        `json:"country_code" validate:"omitempty,len=2"`
	SizeRange          *string        `json:"size_range"`
	OwnerMembershipID  *uuid.UUID     `json:"owner_membership_id"`
	CustomFields       map[string]any `json:"custom_fields"`
}

type Service struct{ Pool *pgxpool.Pool }

func (in *Input) normalize(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return apperr.Field("name", "Enter the company name.")
	}
	if in.SizeRange != nil && *in.SizeRange != "" && !sizes[*in.SizeRange] {
		return apperr.Field("size_range", "Use 1-10, 11-50, 51-200, 201-500, 501-1000 or 1000+.")
	}
	if in.Website != nil && *in.Website != "" {
		w := strings.TrimSpace(*in.Website)
		if !strings.Contains(w, "://") {
			w = "https://" + w
		}
		if u, err := url.Parse(w); err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			return apperr.Field("website", "Enter a valid website address.")
		}
		in.Website = &w
	}
	if in.Email != nil && *in.Email != "" {
		e, err := contact.NormalizeEmail(*in.Email)
		if err != nil {
			return apperr.Field("email", "Enter a valid email address.")
		}
		in.Email = &e
	}
	if in.Phone != nil && *in.Phone != "" {
		var region string
		if err := tx.QueryRow(ctx, "SELECT country_code FROM organizations WHERE id = $1", orgID).Scan(&region); err != nil {
			return err
		}
		ph, err := contact.NormalizePhone(*in.Phone, region)
		if err != nil {
			return err
		}
		in.Phone = &ph
	}
	if in.CountryCode != nil {
		c := strings.ToUpper(*in.CountryCode)
		in.CountryCode = &c
	}
	return nil
}

func (s *Service) Create(ctx context.Context, p authorization.Principal, in Input) (Company, error) {
	if err := p.Require(authorization.ContactCreate); err != nil {
		return Company{}, err
	}
	var out Company
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		if err := in.normalize(ctx, tx, p.OrganizationID); err != nil {
			return err
		}
		fields, err := customfield.Validate(ctx, tx, p.OrganizationID, "company", in.CustomFields, false)
		if err != nil {
			return err
		}
		owner := in.OwnerMembershipID
		if owner == nil {
			owner = &p.MembershipID
		}
		fj, _ := json.Marshal(fields)
		row, err := crmdb.New(tx).InsertCompany(ctx, crmdb.InsertCompanyParams{ID: ids.New(), OrganizationID: p.OrganizationID, Name: in.Name,
			LegalName: text(in.LegalName), Industry: text(in.Industry), Website: text(in.Website), Email: text(in.Email), Phone: text(in.Phone),
			RegistrationNumber: text(in.RegistrationNumber), Address: text(in.Address), City: text(in.City), CountryCode: text(in.CountryCode),
			SizeRange: text(in.SizeRange), OwnerMembershipID: uuid.NullUUID{UUID: *owner, Valid: true}, CustomFields: fj})
		if err := contact.FKError(err); err != nil {
			return err
		}
		out = fromRow(row, 0)
		return activity.Record(ctx, tx, activity.Entry{OrganizationID: p.OrganizationID, ActorID: p.MembershipID, CompanyID: row.ID,
			Type: "company.created", Description: "Company created"})
	})
	return out, err
}

func (s *Service) Get(ctx context.Context, p authorization.Principal, id uuid.UUID) (Company, error) {
	if err := p.Require(authorization.ContactRead); err != nil {
		return Company{}, err
	}
	var out Company
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		row, err := crmdb.New(tx).GetCompany(ctx, crmdb.GetCompanyParams{OrganizationID: p.OrganizationID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		var n int32
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM contacts WHERE organization_id = $1 AND company_id = $2 AND deleted_at IS NULL", p.OrganizationID, id).Scan(&n); err != nil {
			return err
		}
		out = fromRow(row, n)
		return nil
	})
	return out, err
}

func canEdit(p authorization.Principal, row crmdb.Company) error {
	scope, ok := p.ScopeOf(authorization.ContactUpdate)
	if !ok {
		return authorization.ErrForbidden
	}
	if scope == authorization.ScopeAll || (row.OwnerMembershipID.Valid && row.OwnerMembershipID.UUID == p.MembershipID) {
		return nil
	}
	return authorization.ErrForbidden
}

func (s *Service) Update(ctx context.Context, p authorization.Principal, id uuid.UUID, in Input) (Company, error) {
	var out Company
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		q := crmdb.New(tx)
		row, err := q.GetCompany(ctx, crmdb.GetCompanyParams{OrganizationID: p.OrganizationID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if err := canEdit(p, row); err != nil {
			return err
		}
		if err := in.normalize(ctx, tx, p.OrganizationID); err != nil {
			return err
		}
		fields := customfield.Merge(row.CustomFields, nil)
		if in.CustomFields != nil {
			clean, err := customfield.Validate(ctx, tx, p.OrganizationID, "company", in.CustomFields, true)
			if err != nil {
				return err
			}
			fields = customfield.Merge(row.CustomFields, clean)
		}
		fj, _ := json.Marshal(fields)
		owner := row.OwnerMembershipID
		if in.OwnerMembershipID != nil {
			owner = uuid.NullUUID{UUID: *in.OwnerMembershipID, Valid: true}
		}
		updated, err := q.UpdateCompany(ctx, crmdb.UpdateCompanyParams{OrganizationID: p.OrganizationID, ID: id, ExpectedVersion: in.ExpectedVersion,
			Name: in.Name, LegalName: text(in.LegalName), Industry: text(in.Industry), Website: text(in.Website), Email: text(in.Email),
			Phone: text(in.Phone), RegistrationNumber: text(in.RegistrationNumber), Address: text(in.Address), City: text(in.City),
			CountryCode: text(in.CountryCode), SizeRange: text(in.SizeRange), OwnerMembershipID: owner, CustomFields: fj})
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.VersionConflict
		}
		if err := contact.FKError(err); err != nil {
			return err
		}
		out = fromRow(updated, 0)
		return activity.Record(ctx, tx, activity.Entry{OrganizationID: p.OrganizationID, ActorID: p.MembershipID, CompanyID: id,
			Type: "company.updated", Description: "Company updated"})
	})
	return out, err
}

func (s *Service) SetDeleted(ctx context.Context, p authorization.Principal, id uuid.UUID, deleted bool) (Company, error) {
	if err := p.Require(authorization.ContactDelete); err != nil {
		return Company{}, err
	}
	var out Company
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		at := pgtype.Timestamptz{}
		action := "company.restored"
		if deleted {
			at, action = pgtype.Timestamptz{Time: time.Now(), Valid: true}, "company.deleted"
		}
		row, err := crmdb.New(tx).SetCompanyDeleted(ctx, crmdb.SetCompanyDeletedParams{OrganizationID: p.OrganizationID, ID: id, DeletedAt: at})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		out = fromRow(row, 0)
		return audit.Record(ctx, tx, audit.Entry{OrganizationID: p.OrganizationID, ActorType: audit.ActorUser, ActorID: p.UserID,
			Action: action, ResourceType: "company", ResourceID: id})
	})
	return out, err
}

func (s *Service) List(ctx context.Context, p authorization.Principal, query string, deleted bool, page pagination.Params) ([]Company, string, error) {
	if err := p.Require(authorization.ContactRead); err != nil {
		return nil, "", err
	}
	params := crmdb.ListCompaniesParams{OrganizationID: p.OrganizationID, Deleted: deleted, RowLimit: int32(page.Limit + 1)}
	if q := strings.TrimSpace(query); q != "" {
		params.Q = pgtype.Text{String: q, Valid: true}
	}
	if page.Cursor != nil {
		params.AfterCreatedAt = pgtype.Timestamptz{Time: page.Cursor.At, Valid: true}
		params.AfterID = uuid.NullUUID{UUID: page.Cursor.ID, Valid: true}
	}
	var out []Company
	var next string
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		rows, err := crmdb.New(tx).ListCompanies(ctx, params)
		if err != nil {
			return err
		}
		if len(rows) > page.Limit {
			last := rows[page.Limit-1]
			next = pagination.Encode(pagination.Cursor{Kind: "companies", At: last.CreatedAt.Time, ID: last.ID})
			rows = rows[:page.Limit]
		}
		for _, r := range rows {
			out = append(out, fromRow(crmdb.Company{ID: r.ID, OrganizationID: r.OrganizationID, Name: r.Name, LegalName: r.LegalName,
				Industry: r.Industry, Website: r.Website, Email: r.Email, Phone: r.Phone, RegistrationNumber: r.RegistrationNumber,
				Address: r.Address, City: r.City, CountryCode: r.CountryCode, SizeRange: r.SizeRange, OwnerMembershipID: r.OwnerMembershipID,
				CustomFields: r.CustomFields, Version: r.Version, DeletedAt: r.DeletedAt, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}, r.ContactCount))
		}
		return nil
	})
	return out, next, err
}

func fromRow(r crmdb.Company, contacts int32) Company {
	c := Company{ID: r.ID, Name: r.Name, LegalName: ptr(r.LegalName), Industry: ptr(r.Industry), Website: ptr(r.Website), Email: ptr(r.Email),
		Phone: ptr(r.Phone), RegistrationNumber: ptr(r.RegistrationNumber), Address: ptr(r.Address), City: ptr(r.City),
		CountryCode: ptr(r.CountryCode), SizeRange: ptr(r.SizeRange), ContactCount: contacts, Version: r.Version,
		CreatedAt: r.CreatedAt.Time, UpdatedAt: r.UpdatedAt.Time, CustomFields: map[string]any{}}
	if r.OwnerMembershipID.Valid {
		c.OwnerMembershipID = &r.OwnerMembershipID.UUID
	}
	if r.DeletedAt.Valid {
		t := r.DeletedAt.Time
		c.DeletedAt = &t
	}
	_ = json.Unmarshal(r.CustomFields, &c.CustomFields)
	return c
}

func text(s *string) pgtype.Text {
	if s == nil || strings.TrimSpace(*s) == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: strings.TrimSpace(*s), Valid: true}
}

func ptr(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	s := t.String
	return &s
}

type Handler struct {
	Svc      *Service
	WriteErr kit.ErrorWriter
}

func (h *Handler) TenantRoutes(r chi.Router) {
	r.Get("/companies", h.list)
	r.Post("/companies", h.create)
	r.Get("/companies/{company_id}", h.get)
	r.Patch("/companies/{company_id}", h.update)
	r.Delete("/companies/{company_id}", h.delete)
	r.Post("/companies/{company_id}/restore", h.restore)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	page, err := kit.Page(r, "companies")
	if err != nil {
		h.WriteErr(w, r, err)
		return
	}
	items, next, err := h.Svc.List(r.Context(), kit.Principal(r), r.URL.Query().Get("q"), r.URL.Query().Get("deleted") == "true", page)
	kit.List(w, r, h.WriteErr, items, next, page.Limit, err)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	if in, ok := kit.Decode[Input](w, r, h.WriteErr); ok {
		c, err := h.Svc.Create(r.Context(), kit.Principal(r), in)
		kit.Reply(w, r, h.WriteErr, http.StatusCreated, c, err)
	}
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	if id, ok := kit.PathID(w, r, "company_id", ErrNotFound, h.WriteErr); ok {
		c, err := h.Svc.Get(r.Context(), kit.Principal(r), id)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, c, err)
	}
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, ok := kit.PathID(w, r, "company_id", ErrNotFound, h.WriteErr)
	if !ok {
		return
	}
	if in, ok := kit.Decode[Input](w, r, h.WriteErr); ok {
		if in.ExpectedVersion < 1 {
			h.WriteErr(w, r, apperr.Field("expected_version", "Required."))
			return
		}
		c, err := h.Svc.Update(r.Context(), kit.Principal(r), id, in)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, c, err)
	}
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	if id, ok := kit.PathID(w, r, "company_id", ErrNotFound, h.WriteErr); ok {
		c, err := h.Svc.SetDeleted(r.Context(), kit.Principal(r), id, true)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, c, err)
	}
}

func (h *Handler) restore(w http.ResponseWriter, r *http.Request) {
	if id, ok := kit.PathID(w, r, "company_id", ErrNotFound, h.WriteErr); ok {
		c, err := h.Svc.SetDeleted(r.Context(), kit.Principal(r), id, false)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, c, err)
	}
}
