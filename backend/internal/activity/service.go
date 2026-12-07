package activity

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/Okemwag/rominopage/backend/db/generated/activitydb"
	"github.com/Okemwag/rominopage/backend/internal/authorization"
	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/http/respond"
	"github.com/Okemwag/rominopage/backend/internal/platform/ids"
	"github.com/Okemwag/rominopage/backend/internal/platform/pagination"
	"github.com/Okemwag/rominopage/backend/internal/platform/validation"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Service struct{ Pool *pgxpool.Pool }

type NoteInput struct {
	EntityType string    `json:"entity_type" validate:"required"`
	EntityID   uuid.UUID `json:"entity_id" validate:"required"`
	Body       string    `json:"body" validate:"required"`
}

var ErrNoteNotFound = apperr.NotFound("Note not found.")

func (s *Service) AddNote(ctx context.Context, p authorization.Principal, in NoteInput) (TimelineItem, error) {
	body, err := normalizeBody(in.Body)
	if err != nil {
		return TimelineItem{}, err
	}
	var out TimelineItem
	err = database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		if err := CheckAccess(ctx, tx, p, in.EntityType, in.EntityID, true); err != nil {
			return err
		}
		n, err := activitydb.New(tx).InsertNote(ctx, activitydb.InsertNoteParams{ID: ids.New(), OrganizationID: p.OrganizationID,
			EntityType: in.EntityType, EntityID: in.EntityID, AuthorMembershipID: p.MembershipID, Body: body})
		if err != nil {
			return err
		}
		out = TimelineItem{ID: n.ID, Kind: "note", Type: "note", Body: n.Body, ActorID: &p.MembershipID, OccurredAt: n.CreatedAt.Time, Version: n.Version, Metadata: map[string]any{}}
		return nil
	})
	return out, err
}

// EditNote: authors edit their own notes; organization admins may edit any.
func (s *Service) EditNote(ctx context.Context, p authorization.Principal, id uuid.UUID, body string, version int32) (TimelineItem, error) {
	body, err := normalizeBody(body)
	if err != nil {
		return TimelineItem{}, err
	}
	var out TimelineItem
	err = database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		q := activitydb.New(tx)
		n, err := q.GetNote(ctx, activitydb.GetNoteParams{OrganizationID: p.OrganizationID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoteNotFound
		}
		if err != nil {
			return err
		}
		if n.AuthorMembershipID != p.MembershipID && !p.Can(authorization.OrganizationManage) {
			return apperr.Forbidden("Only the author can edit this note.")
		}
		updated, err := q.UpdateNote(ctx, activitydb.UpdateNoteParams{OrganizationID: p.OrganizationID, ID: id, Body: body, ExpectedVersion: version})
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.VersionConflict
		}
		if err != nil {
			return err
		}
		out = TimelineItem{ID: id, Kind: "note", Type: "note", Body: updated.Body, ActorID: &updated.AuthorMembershipID, OccurredAt: updated.CreatedAt.Time, Version: updated.Version, Metadata: map[string]any{}}
		return nil
	})
	return out, err
}

func (s *Service) DeleteNote(ctx context.Context, p authorization.Principal, id uuid.UUID) error {
	return database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		q := activitydb.New(tx)
		n, err := q.GetNote(ctx, activitydb.GetNoteParams{OrganizationID: p.OrganizationID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoteNotFound
		}
		if err != nil {
			return err
		}
		if n.AuthorMembershipID != p.MembershipID && !p.Can(authorization.OrganizationManage) {
			return apperr.Forbidden("Only the author can delete this note.")
		}
		_, err = q.DeleteNote(ctx, activitydb.DeleteNoteParams{OrganizationID: p.OrganizationID, ID: id})
		return err
	})
}

func (s *Service) Timeline(ctx context.Context, p authorization.Principal, entityType string, id uuid.UUID, page pagination.Params) ([]TimelineItem, string, error) {
	params := activitydb.TimelineParams{OrganizationID: p.OrganizationID, EntityType: entityType, EntityID: uuid.NullUUID{UUID: id, Valid: true}, RowLimit: int32(page.Limit + 1)}
	if page.Cursor != nil {
		params.BeforeAt = pgtype.Timestamptz{Time: page.Cursor.At, Valid: true}
		params.BeforeID = uuid.NullUUID{UUID: page.Cursor.ID, Valid: true}
	}
	var out []TimelineItem
	var next string
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		if err := CheckAccess(ctx, tx, p, entityType, id, false); err != nil {
			return err
		}
		rows, err := activitydb.New(tx).Timeline(ctx, params)
		if err != nil {
			return err
		}
		if len(rows) > page.Limit {
			last := rows[page.Limit-1]
			next = pagination.Encode(pagination.Cursor{Kind: "timeline", At: last.OccurredAt.Time, ID: last.ID})
			rows = rows[:page.Limit]
		}
		for _, r := range rows {
			item := TimelineItem{ID: r.ID, Kind: r.Kind, Type: r.Type, Body: r.Body, OccurredAt: r.OccurredAt.Time, Version: r.Version, Metadata: map[string]any{}}
			_ = json.Unmarshal(r.Metadata, &item.Metadata)
			if r.ActorID.Valid {
				item.ActorID = &r.ActorID.UUID
			}
			if r.ActorName.Valid {
				item.ActorName = &r.ActorName.String
			}
			out = append(out, item)
		}
		return nil
	})
	return out, next, err
}

type Handler struct {
	Svc      *Service
	WriteErr func(http.ResponseWriter, *http.Request, error)
}

func (h *Handler) TenantRoutes(r chi.Router) {
	r.Get("/timeline", h.timeline)
	r.Post("/notes", h.addNote)
	r.Patch("/notes/{note_id}", h.editNote)
	r.Delete("/notes/{note_id}", h.deleteNote)
}

func (h *Handler) timeline(w http.ResponseWriter, r *http.Request) {
	p, _ := authorization.PrincipalFrom(r.Context())
	q := r.URL.Query()
	id, err := uuid.Parse(q.Get("entity_id"))
	if err != nil {
		h.WriteErr(w, r, apperr.Field("entity_id", "Must be a UUID."))
		return
	}
	page, err := pagination.Parse(q, "timeline")
	if err != nil {
		h.WriteErr(w, r, apperr.Field("cursor", err.Error()))
		return
	}
	items, next, err := h.Svc.Timeline(r.Context(), p, q.Get("entity_type"), id, page)
	if err != nil {
		h.WriteErr(w, r, err)
		return
	}
	respond.List(w, r, items, respond.Page{NextCursor: next, HasMore: next != "", Limit: page.Limit})
}

func (h *Handler) addNote(w http.ResponseWriter, r *http.Request) {
	p, _ := authorization.PrincipalFrom(r.Context())
	var in NoteInput
	if err := validation.DecodeJSON(r, &in); err != nil {
		h.WriteErr(w, r, err)
		return
	}
	n, err := h.Svc.AddNote(r.Context(), p, in)
	if err != nil {
		h.WriteErr(w, r, err)
		return
	}
	respond.Data(w, r, http.StatusCreated, n)
}

func (h *Handler) editNote(w http.ResponseWriter, r *http.Request) {
	p, _ := authorization.PrincipalFrom(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "note_id"))
	if err != nil {
		h.WriteErr(w, r, ErrNoteNotFound)
		return
	}
	var in struct {
		Body            string `json:"body" validate:"required"`
		ExpectedVersion int32  `json:"expected_version" validate:"required,min=1"`
	}
	if err := validation.DecodeJSON(r, &in); err != nil {
		h.WriteErr(w, r, err)
		return
	}
	n, err := h.Svc.EditNote(r.Context(), p, id, in.Body, in.ExpectedVersion)
	if err != nil {
		h.WriteErr(w, r, err)
		return
	}
	respond.Data(w, r, http.StatusOK, n)
}

func (h *Handler) deleteNote(w http.ResponseWriter, r *http.Request) {
	p, _ := authorization.PrincipalFrom(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "note_id"))
	if err != nil {
		h.WriteErr(w, r, ErrNoteNotFound)
		return
	}
	if err := h.Svc.DeleteNote(r.Context(), p, id); err != nil {
		h.WriteErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
