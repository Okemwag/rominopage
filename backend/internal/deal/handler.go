package deal

import (
	"net/http"
	"strconv"

	"github.com/Okemwag/rominopage/backend/internal/pipeline"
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
	r.Get("/deals", h.list)
	r.Post("/deals", h.create)
	r.Get("/deals/forecast", h.forecast)
	r.Get("/deals/{deal_id}", h.get)
	r.Patch("/deals/{deal_id}", h.update)
	r.Delete("/deals/{deal_id}", h.delete)
	r.Post("/deals/{deal_id}/restore", h.restore)
	r.Post("/deals/{deal_id}/move", h.move)
	r.Post("/deals/{deal_id}/won", h.won)
	r.Post("/deals/{deal_id}/lost", h.lost)
	r.Post("/deals/{deal_id}/reopen", h.reopen)
	r.Get("/deals/{deal_id}/history", h.history)
	r.Get("/pipelines/{pipeline_id}/board", h.board)
}

func (h *Handler) id(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	return kit.PathID(w, r, "deal_id", ErrNotFound, h.WriteErr)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	page, err := kit.Page(r, "deals")
	if err != nil {
		h.WriteErr(w, r, err)
		return
	}
	q := r.URL.Query()
	f := ListFilter{Status: q.Get("status"), Query: q.Get("q"), Deleted: q.Get("deleted") == "true"}
	for name, dst := range map[string]**uuid.UUID{"pipeline_id": &f.PipelineID, "stage_id": &f.StageID, "owner_membership_id": &f.OwnerID,
		"contact_id": &f.ContactID, "company_id": &f.CompanyID} {
		if *dst, err = kit.QueryID(r, name); err != nil {
			h.WriteErr(w, r, err)
			return
		}
	}
	if v := q.Get("min_value"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			h.WriteErr(w, r, apperr.Field("min_value", "Must be a whole number of minor units."))
			return
		}
		f.MinValue = &n
	}
	items, next, err := h.Svc.List(r.Context(), kit.Principal(r), f, page)
	kit.List(w, r, h.WriteErr, items, next, page.Limit, err)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	if in, ok := kit.Decode[CreateInput](w, r, h.WriteErr); ok {
		d, err := h.Svc.Create(r.Context(), kit.Principal(r), in)
		kit.Reply(w, r, h.WriteErr, http.StatusCreated, d, err)
	}
}

func (h *Handler) forecast(w http.ResponseWriter, r *http.Request) {
	pid, err := kit.QueryID(r, "pipeline_id")
	if err != nil {
		h.WriteErr(w, r, err)
		return
	}
	t, err := h.Svc.Forecast(r.Context(), kit.Principal(r), pid)
	kit.List(w, r, h.WriteErr, t, "", len(t), err)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	if id, ok := h.id(w, r); ok {
		d, err := h.Svc.Get(r.Context(), kit.Principal(r), id)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, d, err)
	}
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	if in, ok := kit.Decode[UpdateInput](w, r, h.WriteErr); ok {
		d, err := h.Svc.Update(r.Context(), kit.Principal(r), id, in)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, d, err)
	}
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	if id, ok := h.id(w, r); ok {
		d, err := h.Svc.SetDeleted(r.Context(), kit.Principal(r), id, true)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, d, err)
	}
}

func (h *Handler) restore(w http.ResponseWriter, r *http.Request) {
	if id, ok := h.id(w, r); ok {
		d, err := h.Svc.SetDeleted(r.Context(), kit.Principal(r), id, false)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, d, err)
	}
}

func (h *Handler) move(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	if in, ok := kit.Decode[MoveInput](w, r, h.WriteErr); ok {
		d, err := h.Svc.Move(r.Context(), kit.Principal(r), id, in)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, d, err)
	}
}

type closeInput struct {
	ExpectedVersion int32  `json:"expected_version" validate:"required,min=1"`
	Reason          string `json:"reason" validate:"max=200"`
}

func (h *Handler) won(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	if in, ok := kit.Decode[closeInput](w, r, h.WriteErr); ok {
		d, err := h.Svc.Close(r.Context(), kit.Principal(r), id, "won", in.ExpectedVersion, in.Reason)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, d, err)
	}
}

func (h *Handler) lost(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	if in, ok := kit.Decode[closeInput](w, r, h.WriteErr); ok {
		d, err := h.Svc.Close(r.Context(), kit.Principal(r), id, "lost", in.ExpectedVersion, in.Reason)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, d, err)
	}
}

func (h *Handler) reopen(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	if in, ok := kit.Decode[closeInput](w, r, h.WriteErr); ok {
		d, err := h.Svc.Reopen(r.Context(), kit.Principal(r), id, in.ExpectedVersion)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, d, err)
	}
}

func (h *Handler) history(w http.ResponseWriter, r *http.Request) {
	if id, ok := h.id(w, r); ok {
		items, err := h.Svc.History(r.Context(), kit.Principal(r), id)
		kit.List(w, r, h.WriteErr, items, "", len(items), err)
	}
}

func (h *Handler) board(w http.ResponseWriter, r *http.Request) {
	id, ok := kit.PathID(w, r, "pipeline_id", pipeline.ErrNotFound, h.WriteErr)
	if !ok {
		return
	}
	owner, err := kit.QueryID(r, "owner_membership_id")
	if err != nil {
		h.WriteErr(w, r, err)
		return
	}
	b, err := h.Svc.Board(r.Context(), kit.Principal(r), id, owner)
	kit.Reply(w, r, h.WriteErr, http.StatusOK, b, err)
}
