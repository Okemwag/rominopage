// Package customfield manages organization-defined fields on contacts,
// companies, leads and deals (CON-011; SPEC §4) and validates values
// server-side.
package customfield

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/Okemwag/rominopage/backend/db/generated/crmdb"
	"github.com/Okemwag/rominopage/backend/internal/audit"
	"github.com/Okemwag/rominopage/backend/internal/authorization"
	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/http/respond"
	"github.com/Okemwag/rominopage/backend/internal/platform/ids"
	"github.com/Okemwag/rominopage/backend/internal/platform/validation"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Definition struct {
	ID         uuid.UUID `json:"id"`
	EntityType string    `json:"entity_type"`
	Key        string    `json:"key"`
	Label      string    `json:"label"`
	DataType   string    `json:"data_type"`
	Options    []string  `json:"options"`
	Required   bool      `json:"required"`
	Position   int32     `json:"position"`
}

var keyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,49}$`)

var entityTypes = map[string]bool{"contact": true, "company": true, "lead": true, "deal": true}
var dataTypes = map[string]bool{"text": true, "number": true, "boolean": true, "date": true, "select": true, "multi_select": true}

// Validate checks values against the organization's definitions for an
// entity type and returns the cleaned map. Unknown keys are rejected so
// typos do not silently accumulate. partial skips required checks (PATCH).
func Validate(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, entityType string, values map[string]any, partial bool) (map[string]any, error) {
	rows, err := crmdb.New(tx).ListCustomFields(ctx, crmdb.ListCustomFieldsParams{OrganizationID: orgID, EntityType: pgtype.Text{String: entityType, Valid: true}})
	if err != nil {
		return nil, err
	}
	defs := map[string]crmdb.CustomFieldDefinition{}
	for _, d := range rows {
		defs[d.Key] = d
	}
	out := map[string]any{}
	for key, v := range values {
		d, ok := defs[key]
		if !ok {
			return nil, apperr.Field("custom_fields."+key, "Unknown field. Define it in Settings → Custom fields first.")
		}
		if v == nil {
			continue
		}
		clean, err := coerce(d, v)
		if err != nil {
			return nil, apperr.Field("custom_fields."+key, err.Error())
		}
		out[key] = clean
	}
	if !partial {
		for key, d := range defs {
			if _, ok := out[key]; d.Required && !ok {
				return nil, apperr.Field("custom_fields."+key, d.Label+" is required.")
			}
		}
	}
	return out, nil
}

func coerce(d crmdb.CustomFieldDefinition, v any) (any, error) {
	var options []string
	_ = json.Unmarshal(d.Options, &options)
	in := func(s string) bool {
		for _, o := range options {
			if o == s {
				return true
			}
		}
		return false
	}
	switch d.DataType {
	case "text":
		s, ok := v.(string)
		if !ok || len(s) > 2000 {
			return nil, errors.New("must be text up to 2000 characters")
		}
		return strings.TrimSpace(s), nil
	case "number":
		f, ok := v.(float64)
		if !ok || math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, errors.New("must be a number")
		}
		return f, nil
	case "boolean":
		b, ok := v.(bool)
		if !ok {
			return nil, errors.New("must be true or false")
		}
		return b, nil
	case "date":
		s, ok := v.(string)
		if _, err := time.Parse("2006-01-02", s); !ok || err != nil {
			return nil, errors.New("must be a date like 2026-12-31")
		}
		return s, nil
	case "select":
		s, ok := v.(string)
		if !ok || !in(s) {
			return nil, fmt.Errorf("must be one of: %s", strings.Join(options, ", "))
		}
		return s, nil
	case "multi_select":
		list, ok := v.([]any)
		if !ok {
			return nil, errors.New("must be a list")
		}
		out := make([]string, 0, len(list))
		for _, item := range list {
			s, ok := item.(string)
			if !ok || !in(s) {
				return nil, fmt.Errorf("each value must be one of: %s", strings.Join(options, ", "))
			}
			out = append(out, s)
		}
		return out, nil
	}
	return nil, errors.New("unsupported field type")
}

// Merge applies a partial update to existing values; nil deletes a key.
func Merge(existing []byte, patch map[string]any) map[string]any {
	out := map[string]any{}
	_ = json.Unmarshal(existing, &out)
	for k, v := range patch {
		if v == nil {
			delete(out, k)
		} else {
			out[k] = v
		}
	}
	return out
}

// Service and handler ------------------------------------------------------------

type Service struct{ Pool *pgxpool.Pool }

type Input struct {
	EntityType string   `json:"entity_type" validate:"required"`
	Key        string   `json:"key" validate:"required,max=50"`
	Label      string   `json:"label" validate:"required,max=100"`
	DataType   string   `json:"data_type" validate:"required"`
	Options    []string `json:"options" validate:"max=100,dive,max=100"`
	Required   bool     `json:"required"`
	Position   int32    `json:"position"`
}

func (s *Service) List(ctx context.Context, p authorization.Principal, entityType string) ([]Definition, error) {
	var out []Definition
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		et := pgtype.Text{String: entityType, Valid: entityType != ""}
		rows, err := crmdb.New(tx).ListCustomFields(ctx, crmdb.ListCustomFieldsParams{OrganizationID: p.OrganizationID, EntityType: et})
		for _, r := range rows {
			out = append(out, toDefinition(r))
		}
		return err
	})
	return out, err
}

func (s *Service) Create(ctx context.Context, p authorization.Principal, in Input) (Definition, error) {
	if err := p.Require(authorization.OrganizationManage); err != nil {
		return Definition{}, err
	}
	if !entityTypes[in.EntityType] {
		return Definition{}, apperr.Field("entity_type", "Use contact, company, lead or deal.")
	}
	if !keyPattern.MatchString(in.Key) {
		return Definition{}, apperr.Field("key", "Use lowercase letters, numbers and underscores, starting with a letter.")
	}
	if !dataTypes[in.DataType] {
		return Definition{}, apperr.Field("data_type", "Use text, number, boolean, date, select or multi_select.")
	}
	if (in.DataType == "select" || in.DataType == "multi_select") && len(in.Options) == 0 {
		return Definition{}, apperr.Field("options", "List the choices for this field.")
	}
	opts, _ := json.Marshal(nonNil(in.Options))
	var out Definition
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		row, err := crmdb.New(tx).InsertCustomField(ctx, crmdb.InsertCustomFieldParams{
			ID: ids.New(), OrganizationID: p.OrganizationID, EntityType: in.EntityType, Key: in.Key, Label: strings.TrimSpace(in.Label),
			DataType: in.DataType, Options: opts, Required: in.Required, Position: in.Position,
		})
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return apperr.Field("key", "A field with this key already exists.")
		}
		if err != nil {
			return err
		}
		out = toDefinition(row)
		return audit.Record(ctx, tx, audit.Entry{OrganizationID: p.OrganizationID, ActorType: audit.ActorUser, ActorID: p.UserID,
			Action: "custom_field.created", ResourceType: "custom_field", ResourceID: row.ID})
	})
	return out, err
}

func (s *Service) Update(ctx context.Context, p authorization.Principal, id uuid.UUID, in Input) (Definition, error) {
	if err := p.Require(authorization.OrganizationManage); err != nil {
		return Definition{}, err
	}
	opts, _ := json.Marshal(nonNil(in.Options))
	var out Definition
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		row, err := crmdb.New(tx).UpdateCustomField(ctx, crmdb.UpdateCustomFieldParams{OrganizationID: p.OrganizationID, ID: id,
			Label: strings.TrimSpace(in.Label), Options: opts, Required: in.Required, Position: in.Position})
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("Custom field not found.")
		}
		out = toDefinition(row)
		return err
	})
	return out, err
}

func (s *Service) Delete(ctx context.Context, p authorization.Principal, id uuid.UUID) error {
	if err := p.Require(authorization.OrganizationManage); err != nil {
		return err
	}
	return database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		n, err := crmdb.New(tx).DeleteCustomField(ctx, crmdb.DeleteCustomFieldParams{OrganizationID: p.OrganizationID, ID: id})
		if err == nil && n == 0 {
			return apperr.NotFound("Custom field not found.")
		}
		return err
	})
}

func toDefinition(r crmdb.CustomFieldDefinition) Definition {
	d := Definition{ID: r.ID, EntityType: r.EntityType, Key: r.Key, Label: r.Label, DataType: r.DataType, Required: r.Required, Position: r.Position}
	_ = json.Unmarshal(r.Options, &d.Options)
	if d.Options == nil {
		d.Options = []string{}
	}
	return d
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

type Handler struct {
	Svc      *Service
	WriteErr func(http.ResponseWriter, *http.Request, error)
}

func (h *Handler) TenantRoutes(r chi.Router) {
	r.Get("/custom-fields", h.list)
	r.Post("/custom-fields", h.create)
	r.Patch("/custom-fields/{field_id}", h.update)
	r.Delete("/custom-fields/{field_id}", h.delete)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	p, _ := authorization.PrincipalFrom(r.Context())
	defs, err := h.Svc.List(r.Context(), p, r.URL.Query().Get("entity_type"))
	if err != nil {
		h.WriteErr(w, r, err)
		return
	}
	respond.List(w, r, defs, respond.Page{Limit: len(defs)})
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	p, _ := authorization.PrincipalFrom(r.Context())
	var in Input
	if err := validation.DecodeJSON(r, &in); err != nil {
		h.WriteErr(w, r, err)
		return
	}
	d, err := h.Svc.Create(r.Context(), p, in)
	if err != nil {
		h.WriteErr(w, r, err)
		return
	}
	respond.Data(w, r, http.StatusCreated, d)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	p, _ := authorization.PrincipalFrom(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "field_id"))
	if err != nil {
		h.WriteErr(w, r, apperr.NotFound("Custom field not found."))
		return
	}
	var in Input
	if err := validation.DecodeJSON(r, &in); err != nil {
		h.WriteErr(w, r, err)
		return
	}
	d, err := h.Svc.Update(r.Context(), p, id, in)
	if err != nil {
		h.WriteErr(w, r, err)
		return
	}
	respond.Data(w, r, http.StatusOK, d)
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	p, _ := authorization.PrincipalFrom(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "field_id"))
	if err != nil {
		h.WriteErr(w, r, apperr.NotFound("Custom field not found."))
		return
	}
	if err := h.Svc.Delete(r.Context(), p, id); err != nil {
		h.WriteErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
