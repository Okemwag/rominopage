package whatsapp

import (
	"net/http"

	"github.com/Okemwag/rominopage/backend/internal/platform/http/kit"
	"github.com/go-chi/chi/v5"
)

type Handler struct {
	Svc      *Service
	WriteErr kit.ErrorWriter
}

func (h *Handler) TenantRoutes(r chi.Router) {
	r.Get("/integrations/whatsapp", h.overview)
	r.Post("/integrations/whatsapp/connect", h.connect)
	r.Post("/integrations/whatsapp/signup", h.signup)
	r.Post("/integrations/whatsapp/templates/sync", h.sync)
}

func (h *Handler) overview(w http.ResponseWriter, r *http.Request) {
	o, err := h.Svc.Overview(r.Context(), kit.Principal(r))
	kit.Reply(w, r, h.WriteErr, http.StatusOK, o, err)
}

func (h *Handler) connect(w http.ResponseWriter, r *http.Request) {
	if in, ok := kit.Decode[ConnectInput](w, r, h.WriteErr); ok {
		o, err := h.Svc.Connect(r.Context(), kit.Principal(r), in)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, o, err)
	}
}

func (h *Handler) signup(w http.ResponseWriter, r *http.Request) {
	if in, ok := kit.Decode[SignupInput](w, r, h.WriteErr); ok {
		o, err := h.Svc.CompleteSignup(r.Context(), kit.Principal(r), in)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, o, err)
	}
}

func (h *Handler) sync(w http.ResponseWriter, r *http.Request) {
	o, err := h.Svc.SyncTemplates(r.Context(), kit.Principal(r))
	kit.Reply(w, r, h.WriteErr, http.StatusOK, o, err)
}
