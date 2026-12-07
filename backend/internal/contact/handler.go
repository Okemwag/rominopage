package contact

import (
	"net/http"
	"strings"

	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/Okemwag/rominopage/backend/internal/platform/http/kit"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type Handler struct {
	Svc      *Service
	WriteErr kit.ErrorWriter
}

func (h *Handler) TenantRoutes(r chi.Router) {
	r.Get("/contacts", h.list)
	r.Post("/contacts", h.create)
	r.Post("/contacts/match", h.match)
	r.Post("/contacts/merge", h.merge)
	r.Post("/contacts/bulk-update", h.bulk)
	r.Get("/contacts/{contact_id}", h.get)
	r.Patch("/contacts/{contact_id}", h.update)
	r.Delete("/contacts/{contact_id}", h.delete)
	r.Post("/contacts/{contact_id}/restore", h.restore)
	r.Get("/contacts/{contact_id}/duplicates", h.duplicates)
	r.Post("/contacts/{contact_id}/identities", h.addIdentity)
	r.Delete("/contacts/{contact_id}/identities/{identity_id}", h.removeIdentity)
	r.Post("/contacts/{contact_id}/identities/{identity_id}/verification", h.sendVerification)
	r.Post("/contacts/{contact_id}/identities/{identity_id}/verification/confirm", h.confirmVerification)
	r.Get("/contacts/{contact_id}/consents", h.listConsents)
	r.Post("/contacts/{contact_id}/consents", h.recordConsent)
	r.Post("/contacts/{contact_id}/tags", h.addTag)
	r.Delete("/contacts/{contact_id}/tags/{tag_id}", h.removeTag)
	r.Get("/contacts/{contact_id}/data-export", h.export)
	r.Post("/contacts/{contact_id}/erase", h.erase)
}

func (h *Handler) id(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	return kit.PathID(w, r, "contact_id", ErrNotFound, h.WriteErr)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	page, err := kit.Page(r, "contacts")
	if err != nil {
		h.WriteErr(w, r, err)
		return
	}
	q := r.URL.Query()
	f := ListFilter{Query: q.Get("q"), LifecycleStatus: q.Get("lifecycle_status"), Deleted: q.Get("deleted") == "true"}
	if f.OwnerID, err = kit.QueryID(r, "owner_membership_id"); err == nil {
		if f.CompanyID, err = kit.QueryID(r, "company_id"); err == nil {
			if f.TagID, err = kit.QueryID(r, "tag_id"); err == nil {
				f.StaleDays, err = kit.QueryInt(r, "stale_days")
			}
		}
	}
	if err != nil {
		h.WriteErr(w, r, err)
		return
	}
	items, next, err := h.Svc.List(r.Context(), kit.Principal(r), f, page)
	kit.List(w, r, h.WriteErr, items, next, page.Limit, err)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	if in, ok := kit.Decode[CreateInput](w, r, h.WriteErr); ok {
		c, err := h.Svc.Create(r.Context(), kit.Principal(r), in)
		kit.Reply(w, r, h.WriteErr, http.StatusCreated, c, err)
	}
}

func (h *Handler) match(w http.ResponseWriter, r *http.Request) {
	in, ok := kit.Decode[struct {
		Phones []string `json:"phones" validate:"max=10"`
		Emails []string `json:"emails" validate:"max=10"`
	}](w, r, h.WriteErr)
	if ok {
		m, err := h.Svc.FindMatches(r.Context(), kit.Principal(r), in.Phones, in.Emails)
		kit.List(w, r, h.WriteErr, m, "", len(m), err)
	}
}

func (h *Handler) merge(w http.ResponseWriter, r *http.Request) {
	if in, ok := kit.Decode[MergeInput](w, r, h.WriteErr); ok {
		c, err := h.Svc.Merge(r.Context(), kit.Principal(r), in)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, c, err)
	}
}

func (h *Handler) bulk(w http.ResponseWriter, r *http.Request) {
	if in, ok := kit.Decode[BulkInput](w, r, h.WriteErr); ok {
		res, err := h.Svc.BulkUpdate(r.Context(), kit.Principal(r), in)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, res, err)
	}
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	if id, ok := h.id(w, r); ok {
		c, err := h.Svc.Get(r.Context(), kit.Principal(r), id)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, c, err)
	}
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	if in, ok := kit.Decode[UpdateInput](w, r, h.WriteErr); ok {
		c, err := h.Svc.Update(r.Context(), kit.Principal(r), id, in)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, c, err)
	}
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	if id, ok := h.id(w, r); ok {
		c, err := h.Svc.SetDeleted(r.Context(), kit.Principal(r), id, true)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, c, err)
	}
}

func (h *Handler) restore(w http.ResponseWriter, r *http.Request) {
	if id, ok := h.id(w, r); ok {
		c, err := h.Svc.SetDeleted(r.Context(), kit.Principal(r), id, false)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, c, err)
	}
}

func (h *Handler) duplicates(w http.ResponseWriter, r *http.Request) {
	if id, ok := h.id(w, r); ok {
		m, err := h.Svc.Duplicates(r.Context(), kit.Principal(r), id)
		kit.List(w, r, h.WriteErr, m, "", len(m), err)
	}
}

func (h *Handler) addIdentity(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	if in, ok := kit.Decode[IdentityInput](w, r, h.WriteErr); ok {
		c, err := h.Svc.AddIdentity(r.Context(), kit.Principal(r), id, in)
		kit.Reply(w, r, h.WriteErr, http.StatusCreated, c, err)
	}
}

func (h *Handler) identityIDs(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, bool) {
	id, ok := h.id(w, r)
	if !ok {
		return uuid.Nil, uuid.Nil, false
	}
	iid, ok := kit.PathID(w, r, "identity_id", apperr.NotFound("Identity not found."), h.WriteErr)
	return id, iid, ok
}

func (h *Handler) removeIdentity(w http.ResponseWriter, r *http.Request) {
	if id, iid, ok := h.identityIDs(w, r); ok {
		kit.Reply(w, r, h.WriteErr, http.StatusNoContent, nil, h.Svc.RemoveIdentity(r.Context(), kit.Principal(r), id, iid))
	}
}

func (h *Handler) sendVerification(w http.ResponseWriter, r *http.Request) {
	if id, iid, ok := h.identityIDs(w, r); ok {
		kit.Reply(w, r, h.WriteErr, http.StatusAccepted, nil, h.Svc.SendVerification(r.Context(), kit.Principal(r), id, iid))
	}
}

func (h *Handler) confirmVerification(w http.ResponseWriter, r *http.Request) {
	id, iid, ok := h.identityIDs(w, r)
	if !ok {
		return
	}
	in, ok := kit.Decode[struct {
		Code string `json:"code" validate:"required,max=12"`
	}](w, r, h.WriteErr)
	if ok {
		c, err := h.Svc.ConfirmVerification(r.Context(), kit.Principal(r), id, iid, strings.TrimSpace(in.Code))
		kit.Reply(w, r, h.WriteErr, http.StatusOK, c, err)
	}
}

func (h *Handler) listConsents(w http.ResponseWriter, r *http.Request) {
	if id, ok := h.id(w, r); ok {
		c, err := h.Svc.ListConsents(r.Context(), kit.Principal(r), id)
		kit.List(w, r, h.WriteErr, c, "", len(c), err)
	}
}

func (h *Handler) recordConsent(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	if in, ok := kit.Decode[ConsentInput](w, r, h.WriteErr); ok {
		c, err := h.Svc.RecordConsent(r.Context(), kit.Principal(r), id, in)
		kit.Reply(w, r, h.WriteErr, http.StatusCreated, c, err)
	}
}

func (h *Handler) addTag(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	if in, ok := kit.Decode[struct {
		Name string `json:"name" validate:"required,max=50"`
	}](w, r, h.WriteErr); ok {
		t, err := h.Svc.AddTag(r.Context(), kit.Principal(r), id, in.Name)
		kit.Reply(w, r, h.WriteErr, http.StatusCreated, t, err)
	}
}

func (h *Handler) removeTag(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	if tid, ok := kit.PathID(w, r, "tag_id", apperr.NotFound("Tag not found."), h.WriteErr); ok {
		kit.Reply(w, r, h.WriteErr, http.StatusNoContent, nil, h.Svc.RemoveTag(r.Context(), kit.Principal(r), id, tid))
	}
}

func (h *Handler) export(w http.ResponseWriter, r *http.Request) {
	if id, ok := h.id(w, r); ok {
		data, err := h.Svc.ExportData(r.Context(), kit.Principal(r), id)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, data, err)
	}
}

func (h *Handler) erase(w http.ResponseWriter, r *http.Request) {
	if id, ok := h.id(w, r); ok {
		kit.Reply(w, r, h.WriteErr, http.StatusNoContent, nil, h.Svc.Erase(r.Context(), kit.Principal(r), id))
	}
}
