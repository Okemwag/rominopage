package task

import (
	"net/http"
	"strconv"
	"time"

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
	r.Get("/tasks", h.list)
	r.Post("/tasks", h.create)
	r.Get("/tasks/{task_id}", h.get)
	r.Patch("/tasks/{task_id}", h.update)
	r.Delete("/tasks/{task_id}", h.delete)
	r.Post("/tasks/{task_id}/complete", h.status("completed"))
	r.Post("/tasks/{task_id}/cancel", h.status("cancelled"))
	r.Post("/tasks/{task_id}/start", h.status("in_progress"))
	r.Post("/tasks/{task_id}/reopen", h.status("pending"))
	r.Post("/appointments", h.createAppointment)
	r.Get("/appointments/{appointment_id}", h.getAppointment)
	r.Patch("/appointments/{appointment_id}", h.updateAppointment)
	r.Get("/calendar", h.calendar)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := ListFilter{Status: q.Get("status"), OpenOnly: q.Get("open") == "true", OverdueOnly: q.Get("overdue") == "true", Limit: 100}
	var err error
	for name, dst := range map[string]**uuid.UUID{"owner_membership_id": &f.OwnerID, "contact_id": &f.ContactID, "lead_id": &f.LeadID, "deal_id": &f.DealID} {
		if *dst, err = kit.QueryID(r, name); err != nil {
			h.WriteErr(w, r, err)
			return
		}
	}
	if f.Offset, err = kit.QueryInt(r, "offset"); err != nil {
		h.WriteErr(w, r, err)
		return
	}
	if f.Offset < 0 || f.Offset > 10000 {
		h.WriteErr(w, r, apperr.Field("offset", "Offset must be between 0 and 10000."))
		return
	}
	if raw := q.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 100 {
			h.WriteErr(w, r, apperr.Field("limit", "Limit must be between 1 and 100."))
			return
		}
		f.Limit = n
	}
	if q.Get("mine") == "true" {
		p := kit.Principal(r)
		f.OwnerID = &p.MembershipID
	}
	// Fetch one extra row to tell whether another page exists; next_cursor
	// then carries the next offset.
	limit := f.Limit
	f.Limit++
	items, err := h.Svc.List(r.Context(), kit.Principal(r), f)
	next := ""
	if len(items) > limit {
		items, next = items[:limit], strconv.Itoa(f.Offset+limit)
	}
	kit.List(w, r, h.WriteErr, items, next, limit, err)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	if in, ok := kit.Decode[Input](w, r, h.WriteErr); ok {
		t, err := h.Svc.Create(r.Context(), kit.Principal(r), in)
		kit.Reply(w, r, h.WriteErr, http.StatusCreated, t, err)
	}
}

func (h *Handler) id(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	return kit.PathID(w, r, "task_id", ErrNotFound, h.WriteErr)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	if id, ok := h.id(w, r); ok {
		t, err := h.Svc.Get(r.Context(), kit.Principal(r), id)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, t, err)
	}
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	if in, ok := kit.Decode[Input](w, r, h.WriteErr); ok {
		if in.ExpectedVersion < 1 {
			h.WriteErr(w, r, apperr.Field("expected_version", "Required."))
			return
		}
		t, err := h.Svc.Update(r.Context(), kit.Principal(r), id, in)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, t, err)
	}
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	if id, ok := h.id(w, r); ok {
		kit.Reply(w, r, h.WriteErr, http.StatusNoContent, nil, h.Svc.Delete(r.Context(), kit.Principal(r), id))
	}
}

func (h *Handler) status(status string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if id, ok := h.id(w, r); ok {
			t, err := h.Svc.SetStatus(r.Context(), kit.Principal(r), id, status)
			kit.Reply(w, r, h.WriteErr, http.StatusOK, t, err)
		}
	}
}

func (h *Handler) createAppointment(w http.ResponseWriter, r *http.Request) {
	if in, ok := kit.Decode[AppointmentInput](w, r, h.WriteErr); ok {
		a, err := h.Svc.CreateAppointment(r.Context(), kit.Principal(r), in)
		kit.Reply(w, r, h.WriteErr, http.StatusCreated, a, err)
	}
}

func (h *Handler) getAppointment(w http.ResponseWriter, r *http.Request) {
	if id, ok := kit.PathID(w, r, "appointment_id", ErrAppointmentNotFound, h.WriteErr); ok {
		a, err := h.Svc.GetAppointment(r.Context(), kit.Principal(r), id)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, a, err)
	}
}

func (h *Handler) updateAppointment(w http.ResponseWriter, r *http.Request) {
	id, ok := kit.PathID(w, r, "appointment_id", ErrAppointmentNotFound, h.WriteErr)
	if !ok {
		return
	}
	if in, ok := kit.Decode[AppointmentInput](w, r, h.WriteErr); ok {
		if in.ExpectedVersion < 1 {
			h.WriteErr(w, r, apperr.Field("expected_version", "Required."))
			return
		}
		a, err := h.Svc.UpdateAppointment(r.Context(), kit.Principal(r), id, in)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, a, err)
	}
}

func (h *Handler) calendar(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	from, err1 := time.Parse(time.RFC3339, q.Get("from"))
	to, err2 := time.Parse(time.RFC3339, q.Get("to"))
	if err1 != nil || err2 != nil {
		h.WriteErr(w, r, apperr.Field("from", "Give from and to as RFC 3339 timestamps."))
		return
	}
	owner, err := kit.QueryID(r, "owner_membership_id")
	if err != nil {
		h.WriteErr(w, r, err)
		return
	}
	c, err := h.Svc.Calendar(r.Context(), kit.Principal(r), from, to, owner)
	kit.Reply(w, r, h.WriteErr, http.StatusOK, c, err)
}
