package authorization

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/http/respond"
	"github.com/Okemwag/rominopage/backend/internal/platform/validation"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// OrganizationParam is the chi URL parameter for tenant routes.
const OrganizationParam = "organization_id"

// RequireMembership resolves the principal for /v1/organizations/{organization_id}.
// It must run after authentication. Unknown organizations and non-members
// get the same 404 so existence is never disclosed.
func RequireMembership(svc *Service, log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID, ok := database.UserFromContext(r.Context())
			if !ok {
				respond.Error(w, r, http.StatusUnauthorized, respond.CodeUnauthenticated, "Sign in to continue.")
				return
			}
			orgID, err := uuid.Parse(chi.URLParam(r, OrganizationParam))
			// The nil UUID parses but names no organization (and the tenant
			// transaction rejects it), so it's a plain 404 too.
			if err != nil || orgID == uuid.Nil {
				respond.Error(w, r, http.StatusNotFound, respond.CodeNotFound, "Organization not found.")
				return
			}
			p, err := svc.Resolve(r.Context(), orgID, userID)
			switch {
			case errors.Is(err, ErrNotMember):
				respond.Error(w, r, http.StatusNotFound, respond.CodeNotFound, "Organization not found.")
				return
			case err != nil:
				log.ErrorContext(r.Context(), "resolve membership", "error", err)
				respond.Error(w, r, http.StatusInternalServerError, respond.CodeInternal, "An internal error occurred.")
				return
			}
			next.ServeHTTP(w, r.WithContext(WithPrincipal(r.Context(), p)))
		})
	}
}

// Handler exposes roles and the permission catalogue.
type Handler struct {
	svc *Service
	err func(http.ResponseWriter, *http.Request, error)
}

func NewHandler(svc *Service, errWriter func(http.ResponseWriter, *http.Request, error)) *Handler {
	return &Handler{svc: svc, err: errWriter}
}

func (h *Handler) TenantRoutes(r chi.Router) {
	r.Get("/roles", h.listRoles)
	r.Post("/roles", h.createRole)
	r.Patch("/roles/{role_id}", h.updateRole)
	r.Delete("/roles/{role_id}", h.deleteRole)
	r.Get("/permissions", h.listPermissions)
}

func (h *Handler) createRole(w http.ResponseWriter, r *http.Request) {
	p, _ := PrincipalFrom(r.Context())
	var in RoleInput
	if err := validation.DecodeJSON(r, &in); err != nil {
		h.err(w, r, err)
		return
	}
	role, err := h.svc.CreateRole(r.Context(), p, in)
	if err != nil {
		h.err(w, r, err)
		return
	}
	respond.Data(w, r, http.StatusCreated, role)
}

func (h *Handler) updateRole(w http.ResponseWriter, r *http.Request) {
	p, _ := PrincipalFrom(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "role_id"))
	if err != nil {
		h.err(w, r, apperr.NotFound("Role not found."))
		return
	}
	var in RoleInput
	if err := validation.DecodeJSON(r, &in); err != nil {
		h.err(w, r, err)
		return
	}
	role, err := h.svc.UpdateRole(r.Context(), p, id, in)
	if err != nil {
		h.err(w, r, err)
		return
	}
	respond.Data(w, r, http.StatusOK, role)
}

func (h *Handler) deleteRole(w http.ResponseWriter, r *http.Request) {
	p, _ := PrincipalFrom(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "role_id"))
	if err != nil {
		h.err(w, r, apperr.NotFound("Role not found."))
		return
	}
	if err := h.svc.DeleteRole(r.Context(), p, id); err != nil {
		h.err(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) listRoles(w http.ResponseWriter, r *http.Request) {
	p, _ := PrincipalFrom(r.Context())
	roles, err := h.svc.ListRoles(r.Context(), p)
	if err != nil {
		h.err(w, r, err)
		return
	}
	respond.Data(w, r, http.StatusOK, roles)
}

func (h *Handler) listPermissions(w http.ResponseWriter, r *http.Request) {
	p, _ := PrincipalFrom(r.Context())
	perms, err := h.svc.ListPermissions(r.Context(), p)
	if err != nil {
		h.err(w, r, err)
		return
	}
	respond.Data(w, r, http.StatusOK, perms)
}
