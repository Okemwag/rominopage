package meta

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/http/kit"
	"github.com/go-chi/chi/v5"
)

type Handler struct {
	Svc      *Service
	Log      *slog.Logger
	WriteErr kit.ErrorWriter
}

func (h *Handler) TenantRoutes(r chi.Router) {
	r.Post("/integrations/meta/connect", h.connect)
	r.Get("/integrations/meta", h.overview)
	r.Post("/integrations/meta/sync", h.sync)
	r.Patch("/integrations/meta/forms/{form_id}", h.updateForm)
}

// UserRoutes: the OAuth callback comes back through the browser with the
// session cookie but without an organization in the path.
func (h *Handler) UserRoutes(r chi.Router) {
	r.Get("/integrations/meta/callback", h.callback)
}

type ConnectResult struct {
	AuthorizeURL string `json:"authorize_url"`
}

func (h *Handler) connect(w http.ResponseWriter, r *http.Request) {
	u, err := h.Svc.Connect(r.Context(), kit.Principal(r))
	kit.Reply(w, r, h.WriteErr, http.StatusOK, ConnectResult{AuthorizeURL: u}, err)
}

func (h *Handler) overview(w http.ResponseWriter, r *http.Request) {
	o, err := h.Svc.Overview(r.Context(), kit.Principal(r))
	kit.Reply(w, r, h.WriteErr, http.StatusOK, o, err)
}

func (h *Handler) sync(w http.ResponseWriter, r *http.Request) {
	o, err := h.Svc.SyncForms(r.Context(), kit.Principal(r))
	kit.Reply(w, r, h.WriteErr, http.StatusOK, o, err)
}

func (h *Handler) updateForm(w http.ResponseWriter, r *http.Request) {
	id, ok := kit.PathID(w, r, "form_id", ErrFormNotFound, h.WriteErr)
	if !ok {
		return
	}
	if in, ok := kit.Decode[FormInput](w, r, h.WriteErr); ok {
		f, err := h.Svc.UpdateForm(r.Context(), kit.Principal(r), id, in)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, f, err)
	}
}

// callback always answers with a redirect to the web app, carrying a short
// status the settings page turns into a message. Details go to the log.
func (h *Handler) callback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	userID, _ := database.UserFromContext(r.Context())
	base := strings.TrimRight(h.Svc.WebBaseURL, "/")
	back := func(slug, status, reason string) {
		target := base + "/"
		if slug != "" {
			target = base + "/" + url.PathEscape(slug) + "/settings/integrations"
		}
		v := url.Values{"meta": {status}}
		if reason != "" {
			v.Set("reason", reason)
		}
		http.Redirect(w, r, target+"?"+v.Encode(), http.StatusFound)
	}
	if q.Get("error") != "" {
		// The user cancelled on Facebook; the state is left to expire.
		back("", "error", "cancelled")
		return
	}
	slug, err := h.Svc.Callback(r.Context(), userID, q.Get("code"), q.Get("state"))
	if err == nil {
		back(slug, "connected", "")
		return
	}
	reason := "failed"
	var ae *apperr.Error
	switch {
	case errors.Is(err, ErrPageTaken):
		reason = "page_taken"
	case errors.Is(err, ErrBadState):
		reason = "expired"
	case errors.As(err, &ae) && ae.Status == http.StatusForbidden:
		reason = "forbidden"
	case AuthError(err):
		reason = "permissions"
	}
	h.Log.WarnContext(r.Context(), "meta connect failed", "reason", reason, "error", err.Error())
	back(slug, "error", reason)
}
