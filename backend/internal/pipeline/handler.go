package pipeline

import (
	"net/http"

	"github.com/Okemwag/rominopage/backend/internal/platform/http/kit"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type Handler struct {
	Svc      *Service
	WriteErr kit.ErrorWriter
}

func (h *Handler) TenantRoutes(r chi.Router) {
	r.Get("/pipelines", h.list)
	r.Post("/pipelines", h.create)
	r.Get("/pipelines/{pipeline_id}", h.get)
	r.Patch("/pipelines/{pipeline_id}", h.update)
	r.Delete("/pipelines/{pipeline_id}", h.delete)
	r.Post("/pipelines/{pipeline_id}/stages", h.addStage)
	r.Patch("/pipelines/{pipeline_id}/stages/{stage_id}", h.updateStage)
	r.Delete("/pipelines/{pipeline_id}/stages/{stage_id}", h.deleteStage)
	r.Post("/pipelines/{pipeline_id}/stages/reorder", h.reorder)
}

func (h *Handler) id(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	return kit.PathID(w, r, "pipeline_id", ErrNotFound, h.WriteErr)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	items, err := h.Svc.List(r.Context(), kit.Principal(r))
	kit.List(w, r, h.WriteErr, items, "", len(items), err)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	if in, ok := kit.Decode[CreateInput](w, r, h.WriteErr); ok {
		p, err := h.Svc.Create(r.Context(), kit.Principal(r), in)
		kit.Reply(w, r, h.WriteErr, http.StatusCreated, p, err)
	}
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	if id, ok := h.id(w, r); ok {
		p, err := h.Svc.Get(r.Context(), kit.Principal(r), id)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, p, err)
	}
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	if in, ok := kit.Decode[UpdateInput](w, r, h.WriteErr); ok {
		p, err := h.Svc.Update(r.Context(), kit.Principal(r), id, in)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, p, err)
	}
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	if id, ok := h.id(w, r); ok {
		kit.Reply(w, r, h.WriteErr, http.StatusNoContent, nil, h.Svc.Delete(r.Context(), kit.Principal(r), id))
	}
}

func (h *Handler) addStage(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	if in, ok := kit.Decode[StageInput](w, r, h.WriteErr); ok {
		p, err := h.Svc.AddStage(r.Context(), kit.Principal(r), id, in)
		kit.Reply(w, r, h.WriteErr, http.StatusCreated, p, err)
	}
}

func (h *Handler) updateStage(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	sid, ok := kit.PathID(w, r, "stage_id", ErrStageNotFound, h.WriteErr)
	if !ok {
		return
	}
	if in, ok := kit.Decode[StageInput](w, r, h.WriteErr); ok {
		p, err := h.Svc.UpdateStage(r.Context(), kit.Principal(r), id, sid, in)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, p, err)
	}
}

func (h *Handler) deleteStage(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	if sid, ok := kit.PathID(w, r, "stage_id", ErrStageNotFound, h.WriteErr); ok {
		p, err := h.Svc.DeleteStage(r.Context(), kit.Principal(r), id, sid)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, p, err)
	}
}

func (h *Handler) reorder(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	if in, ok := kit.Decode[struct {
		StageIDs []uuid.UUID `json:"stage_ids" validate:"required,min=1,max=50"`
	}](w, r, h.WriteErr); ok {
		p, err := h.Svc.Reorder(r.Context(), kit.Principal(r), id, in.StageIDs)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, p, err)
	}
}
