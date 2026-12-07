package organization

import (
	"net/http"

	"github.com/Okemwag/rominopage/backend/internal/authorization"
	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/http/respond"
	"github.com/Okemwag/rominopage/backend/internal/platform/pagination"
	"github.com/Okemwag/rominopage/backend/internal/platform/validation"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type Handler struct {
	svc      *Service
	writeErr func(http.ResponseWriter, *http.Request, error)
}

func NewHandler(svc *Service, writeErr func(http.ResponseWriter, *http.Request, error)) *Handler {
	return &Handler{svc: svc, writeErr: writeErr}
}

// PublicRoutes need no session.
func (h *Handler) PublicRoutes(r chi.Router) {
	r.Get("/invitations/{token}", h.previewInvitation)
}

// UserRoutes are mounted for any signed-in user.
func (h *Handler) UserRoutes(r chi.Router) {
	r.Post("/organizations", h.create)
	r.Get("/me/organizations", h.listMine)
	r.Post("/invitations/{token}/accept", h.acceptInvitation)
}

// TenantRoutes are mounted under /organizations/{organization_id}.
func (h *Handler) TenantRoutes(r chi.Router) {
	r.Get("/", h.get)
	r.Patch("/", h.update)
	r.Get("/settings", h.getSettings)
	r.Patch("/settings", h.updateSettings)
	r.Get("/members", h.listMembers)
	r.Get("/members/{member_id}", h.getMember)
	r.Patch("/members/{member_id}", h.updateMember)
	r.Delete("/members/{member_id}", h.removeMember)
	r.Get("/invitations", h.listInvitations)
	r.Post("/invitations", h.invite)
	r.Delete("/invitations/{invitation_id}", h.revokeInvitation)
	r.Post("/invitations/{invitation_id}/resend", h.resendInvitation)
	r.Get("/teams", h.listTeams)
	r.Post("/teams", h.createTeam)
	r.Get("/teams/{team_id}", h.getTeam)
	r.Patch("/teams/{team_id}", h.updateTeam)
	r.Delete("/teams/{team_id}", h.deleteTeam)
	r.Post("/teams/{team_id}/members", h.addTeamMember)
	r.Delete("/teams/{team_id}/members/{member_id}", h.removeTeamMember)
}

func principal(r *http.Request) authorization.Principal {
	p, _ := authorization.PrincipalFrom(r.Context())
	return p
}

func pathID(r *http.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, name))
	return id, err == nil
}

func decode[T any](h *Handler, w http.ResponseWriter, r *http.Request) (T, bool) {
	var in T
	if err := validation.DecodeJSON(r, &in); err != nil {
		h.writeErr(w, r, err)
		return in, false
	}
	return in, true
}

func (h *Handler) reply(w http.ResponseWriter, r *http.Request, status int, data any, err error) {
	if err != nil {
		h.writeErr(w, r, err)
		return
	}
	if data == nil {
		w.WriteHeader(status)
		return
	}
	respond.Data(w, r, status, data)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	userID, _ := database.UserFromContext(r.Context())
	if in, ok := decode[CreateInput](h, w, r); ok {
		org, err := h.svc.Create(r.Context(), userID, in)
		h.reply(w, r, http.StatusCreated, org, err)
	}
}

func (h *Handler) listMine(w http.ResponseWriter, r *http.Request) {
	userID, _ := database.UserFromContext(r.Context())
	orgs, err := h.svc.ListForUser(r.Context(), userID)
	if err != nil {
		h.writeErr(w, r, err)
		return
	}
	respond.List(w, r, orgs, respond.Page{Limit: len(orgs)})
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	p := principal(r)
	org, err := h.svc.Get(r.Context(), p)
	h.reply(w, r, http.StatusOK, struct {
		Organization
		Role         string                         `json:"role"`
		MembershipID uuid.UUID                      `json:"membership_id"`
		Permissions  map[string]authorization.Scope `json:"permissions"`
	}{org, p.RoleKey, p.MembershipID, p.Permissions()}, err)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	if in, ok := decode[UpdateInput](h, w, r); ok {
		org, err := h.svc.Update(r.Context(), principal(r), in)
		h.reply(w, r, http.StatusOK, org, err)
	}
}

type settingsResponse struct {
	Settings
	Version int32 `json:"version"`
}

func (h *Handler) getSettings(w http.ResponseWriter, r *http.Request) {
	s, v, err := h.svc.GetSettings(r.Context(), principal(r))
	h.reply(w, r, http.StatusOK, settingsResponse{s, v}, err)
}

func (h *Handler) updateSettings(w http.ResponseWriter, r *http.Request) {
	if in, ok := decode[UpdateSettingsInput](h, w, r); ok {
		s, err := h.svc.UpdateSettings(r.Context(), principal(r), in)
		h.reply(w, r, http.StatusOK, settingsResponse{s, in.ExpectedVersion + 1}, err)
	}
}

func (h *Handler) listMembers(w http.ResponseWriter, r *http.Request) {
	page, err := pagination.Parse(r.URL.Query(), membersCursor)
	if err != nil {
		h.writeErr(w, r, apperr.Field("cursor", err.Error()))
		return
	}
	members, next, err := h.svc.ListMembers(r.Context(), principal(r), page)
	if err != nil {
		h.writeErr(w, r, err)
		return
	}
	respond.List(w, r, members, respond.Page{NextCursor: next, HasMore: next != "", Limit: page.Limit})
}

func (h *Handler) getMember(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "member_id")
	if !ok {
		h.writeErr(w, r, ErrMemberNotFound)
		return
	}
	m, err := h.svc.GetMember(r.Context(), principal(r), id)
	h.reply(w, r, http.StatusOK, m, err)
}

func (h *Handler) updateMember(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "member_id")
	if !ok {
		h.writeErr(w, r, ErrMemberNotFound)
		return
	}
	if in, ok := decode[UpdateMemberInput](h, w, r); ok {
		m, err := h.svc.UpdateMember(r.Context(), principal(r), id, in)
		h.reply(w, r, http.StatusOK, m, err)
	}
}

func (h *Handler) removeMember(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "member_id")
	if !ok {
		h.writeErr(w, r, ErrMemberNotFound)
		return
	}
	in, ok := decode[struct {
		ExpectedVersion int32 `json:"expected_version" validate:"required,min=1"`
	}](h, w, r)
	if ok {
		h.reply(w, r, http.StatusNoContent, nil, h.svc.RemoveMember(r.Context(), principal(r), id, in.ExpectedVersion))
	}
}

func (h *Handler) listInvitations(w http.ResponseWriter, r *http.Request) {
	invs, err := h.svc.ListInvitations(r.Context(), principal(r))
	if err != nil {
		h.writeErr(w, r, err)
		return
	}
	respond.List(w, r, invs, respond.Page{Limit: len(invs)})
}

func (h *Handler) invite(w http.ResponseWriter, r *http.Request) {
	if in, ok := decode[InviteInput](h, w, r); ok {
		inv, err := h.svc.Invite(r.Context(), principal(r), in)
		h.reply(w, r, http.StatusCreated, inv, err)
	}
}

func (h *Handler) revokeInvitation(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "invitation_id")
	if !ok {
		h.writeErr(w, r, ErrInvitationNotFound)
		return
	}
	h.reply(w, r, http.StatusNoContent, nil, h.svc.RevokeInvitation(r.Context(), principal(r), id))
}

func (h *Handler) resendInvitation(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "invitation_id")
	if !ok {
		h.writeErr(w, r, ErrInvitationNotFound)
		return
	}
	h.reply(w, r, http.StatusAccepted, nil, h.svc.ResendInvitation(r.Context(), principal(r), id))
}

func (h *Handler) previewInvitation(w http.ResponseWriter, r *http.Request) {
	preview, err := h.svc.PreviewInvitation(r.Context(), chi.URLParam(r, "token"))
	h.reply(w, r, http.StatusOK, preview, err)
}

func (h *Handler) acceptInvitation(w http.ResponseWriter, r *http.Request) {
	userID, _ := database.UserFromContext(r.Context())
	org, err := h.svc.AcceptInvitation(r.Context(), userID, chi.URLParam(r, "token"))
	h.reply(w, r, http.StatusOK, org, err)
}

func (h *Handler) listTeams(w http.ResponseWriter, r *http.Request) {
	teams, err := h.svc.ListTeams(r.Context(), principal(r))
	if err != nil {
		h.writeErr(w, r, err)
		return
	}
	respond.List(w, r, teams, respond.Page{Limit: len(teams)})
}

func (h *Handler) createTeam(w http.ResponseWriter, r *http.Request) {
	if in, ok := decode[TeamInput](h, w, r); ok {
		t, err := h.svc.CreateTeam(r.Context(), principal(r), in)
		h.reply(w, r, http.StatusCreated, t, err)
	}
}

func (h *Handler) getTeam(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "team_id")
	if !ok {
		h.writeErr(w, r, ErrTeamNotFound)
		return
	}
	t, err := h.svc.GetTeam(r.Context(), principal(r), id)
	h.reply(w, r, http.StatusOK, t, err)
}

func (h *Handler) updateTeam(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "team_id")
	if !ok {
		h.writeErr(w, r, ErrTeamNotFound)
		return
	}
	if in, ok := decode[UpdateTeamInput](h, w, r); ok {
		t, err := h.svc.UpdateTeam(r.Context(), principal(r), id, in)
		h.reply(w, r, http.StatusOK, t, err)
	}
}

func (h *Handler) deleteTeam(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "team_id")
	if !ok {
		h.writeErr(w, r, ErrTeamNotFound)
		return
	}
	h.reply(w, r, http.StatusNoContent, nil, h.svc.DeleteTeam(r.Context(), principal(r), id))
}

func (h *Handler) addTeamMember(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "team_id")
	if !ok {
		h.writeErr(w, r, ErrTeamNotFound)
		return
	}
	if in, ok := decode[struct {
		MembershipID uuid.UUID `json:"membership_id" validate:"required"`
	}](h, w, r); ok {
		h.reply(w, r, http.StatusNoContent, nil, h.svc.SetTeamMembership(r.Context(), principal(r), id, in.MembershipID, true))
	}
}

func (h *Handler) removeTeamMember(w http.ResponseWriter, r *http.Request) {
	teamID, ok1 := pathID(r, "team_id")
	memberID, ok2 := pathID(r, "member_id")
	if !ok1 || !ok2 {
		h.writeErr(w, r, ErrTeamNotFound)
		return
	}
	h.reply(w, r, http.StatusNoContent, nil, h.svc.SetTeamMembership(r.Context(), principal(r), teamID, memberID, false))
}
