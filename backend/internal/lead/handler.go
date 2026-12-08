package lead

import (
	"net/http"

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
	r.Get("/lead-sources", h.listSources)
	r.Post("/lead-sources", h.createSource)
	r.Patch("/lead-sources/{source_id}", h.updateSource)
	r.Get("/lead-qualification", h.getQualification)
	r.Put("/lead-qualification", h.setQualification)
	r.Get("/leads", h.list)
	r.Post("/leads", h.create)
	r.Post("/leads/bulk-assign", h.bulkAssign)
	r.Get("/leads/{lead_id}", h.get)
	r.Patch("/leads/{lead_id}", h.update)
	r.Delete("/leads/{lead_id}", h.delete)
	r.Post("/leads/{lead_id}/restore", h.restore)
	r.Post("/leads/{lead_id}/assign", h.assign)
	r.Post("/leads/{lead_id}/status", h.status)
	r.Post("/leads/{lead_id}/qualify", h.qualify)
	r.Post("/leads/{lead_id}/disqualify", h.disqualify)
	r.Post("/leads/{lead_id}/archive", h.archive)
	r.Post("/leads/{lead_id}/unarchive", h.unarchive)
	r.Post("/leads/{lead_id}/convert", h.convert)
	r.Get("/leads/{lead_id}/status-history", h.statusHistory)
	r.Get("/leads/{lead_id}/assignment-history", h.assignmentHistory)
	r.Post("/leads/{lead_id}/tags", h.addTag)
	r.Delete("/leads/{lead_id}/tags/{tag_id}", h.removeTag)
}

func (h *Handler) id(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	return kit.PathID(w, r, "lead_id", ErrNotFound, h.WriteErr)
}

func (h *Handler) listSources(w http.ResponseWriter, r *http.Request) {
	items, err := h.Svc.ListSources(r.Context(), kit.Principal(r))
	kit.List(w, r, h.WriteErr, items, "", len(items), err)
}

func (h *Handler) createSource(w http.ResponseWriter, r *http.Request) {
	if in, ok := kit.Decode[SourceInput](w, r, h.WriteErr); ok {
		s, err := h.Svc.CreateSource(r.Context(), kit.Principal(r), in)
		kit.Reply(w, r, h.WriteErr, http.StatusCreated, s, err)
	}
}

func (h *Handler) updateSource(w http.ResponseWriter, r *http.Request) {
	id, ok := kit.PathID(w, r, "source_id", apperr.NotFound("Lead source not found."), h.WriteErr)
	if !ok {
		return
	}
	if in, ok := kit.Decode[SourceInput](w, r, h.WriteErr); ok {
		s, err := h.Svc.UpdateSource(r.Context(), kit.Principal(r), id, in)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, s, err)
	}
}

func (h *Handler) getQualification(w http.ResponseWriter, r *http.Request) {
	q, err := h.Svc.GetQualification(r.Context(), kit.Principal(r))
	kit.Reply(w, r, h.WriteErr, http.StatusOK, q, err)
}

func (h *Handler) setQualification(w http.ResponseWriter, r *http.Request) {
	if in, ok := kit.Decode[QualificationInput](w, r, h.WriteErr); ok {
		q, err := h.Svc.SetQualification(r.Context(), kit.Principal(r), in)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, q, err)
	}
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	page, err := kit.Page(r, "leads")
	if err != nil {
		h.WriteErr(w, r, err)
		return
	}
	q := r.URL.Query()
	f := ListFilter{Status: q.Get("status"), Temperature: q.Get("temperature"), Priority: q.Get("priority"), Query: q.Get("q"),
		Unassigned: q.Get("unassigned") == "true", Deleted: q.Get("deleted") == "true", FollowUpDue: q.Get("follow_up_due") == "true",
		SourceType: q.Get("source_type"), SLABreached: q.Get("sla_breached") == "true"}
	for name, dst := range map[string]**uuid.UUID{"source_id": &f.SourceID, "owner_membership_id": &f.OwnerID, "contact_id": &f.ContactID, "tag_id": &f.TagID} {
		if *dst, err = kit.QueryID(r, name); err != nil {
			h.WriteErr(w, r, err)
			return
		}
	}
	items, next, err := h.Svc.List(r.Context(), kit.Principal(r), f, page)
	kit.List(w, r, h.WriteErr, items, next, page.Limit, err)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	if in, ok := kit.Decode[CreateInput](w, r, h.WriteErr); ok {
		res, err := h.Svc.Create(r.Context(), kit.Principal(r), in)
		kit.Reply(w, r, h.WriteErr, http.StatusCreated, res, err)
	}
}

func (h *Handler) bulkAssign(w http.ResponseWriter, r *http.Request) {
	if in, ok := kit.Decode[BulkAssignInput](w, r, h.WriteErr); ok {
		res, err := h.Svc.BulkAssign(r.Context(), kit.Principal(r), in)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, res, err)
	}
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	if id, ok := h.id(w, r); ok {
		l, err := h.Svc.Get(r.Context(), kit.Principal(r), id)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, l, err)
	}
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	if in, ok := kit.Decode[UpdateInput](w, r, h.WriteErr); ok {
		l, err := h.Svc.Update(r.Context(), kit.Principal(r), id, in)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, l, err)
	}
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	if id, ok := h.id(w, r); ok {
		l, err := h.Svc.SetDeleted(r.Context(), kit.Principal(r), id, true)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, l, err)
	}
}

func (h *Handler) restore(w http.ResponseWriter, r *http.Request) {
	if id, ok := h.id(w, r); ok {
		l, err := h.Svc.SetDeleted(r.Context(), kit.Principal(r), id, false)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, l, err)
	}
}

func (h *Handler) assign(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	if in, ok := kit.Decode[AssignInput](w, r, h.WriteErr); ok {
		l, err := h.Svc.Assign(r.Context(), kit.Principal(r), id, in)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, l, err)
	}
}

type statusInput struct {
	Status string `json:"status" validate:"required"`
	Reason string `json:"reason" validate:"max=500"`
}

func (h *Handler) status(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	if in, ok := kit.Decode[statusInput](w, r, h.WriteErr); ok {
		l, err := h.Svc.ChangeStatus(r.Context(), kit.Principal(r), id, in.Status, in.Reason)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, l, err)
	}
}

func (h *Handler) qualify(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	if in, ok := kit.Decode[QualifyInput](w, r, h.WriteErr); ok {
		l, err := h.Svc.Qualify(r.Context(), kit.Principal(r), id, in)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, l, err)
	}
}

func (h *Handler) disqualify(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	if in, ok := kit.Decode[struct {
		Reason string `json:"reason" validate:"required,max=500"`
	}](w, r, h.WriteErr); ok {
		l, err := h.Svc.ChangeStatus(r.Context(), kit.Principal(r), id, "unqualified", in.Reason)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, l, err)
	}
}

func (h *Handler) archive(w http.ResponseWriter, r *http.Request) {
	if id, ok := h.id(w, r); ok {
		l, err := h.Svc.SetArchived(r.Context(), kit.Principal(r), id, true)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, l, err)
	}
}

func (h *Handler) unarchive(w http.ResponseWriter, r *http.Request) {
	if id, ok := h.id(w, r); ok {
		l, err := h.Svc.SetArchived(r.Context(), kit.Principal(r), id, false)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, l, err)
	}
}

func (h *Handler) convert(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	if in, ok := kit.Decode[ConvertInput](w, r, h.WriteErr); ok {
		res, err := h.Svc.Convert(r.Context(), kit.Principal(r), id, in)
		if err == nil && res.Created {
			kit.Reply(w, r, h.WriteErr, http.StatusCreated, res, nil) // first conversion
			return
		}
		kit.Reply(w, r, h.WriteErr, http.StatusOK, res, err) // replay of an earlier conversion
	}
}

func (h *Handler) statusHistory(w http.ResponseWriter, r *http.Request) {
	if id, ok := h.id(w, r); ok {
		items, err := h.Svc.StatusHistory(r.Context(), kit.Principal(r), id)
		kit.List(w, r, h.WriteErr, items, "", len(items), err)
	}
}

func (h *Handler) assignmentHistory(w http.ResponseWriter, r *http.Request) {
	if id, ok := h.id(w, r); ok {
		items, err := h.Svc.AssignmentHistory(r.Context(), kit.Principal(r), id)
		kit.List(w, r, h.WriteErr, items, "", len(items), err)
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
