package identity

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/http/respond"
	"github.com/Okemwag/rominopage/backend/internal/platform/middleware"
	"github.com/Okemwag/rominopage/backend/internal/platform/validation"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type authKey struct{}

// AuthFrom returns the authenticated session for the request, if any.
func AuthFrom(r *http.Request) (Authenticated, bool) {
	a, ok := r.Context().Value(authKey{}).(Authenticated)
	return a, ok
}

type CookieConfig struct {
	Secure bool
	TTL    time.Duration
}

type Handler struct {
	svc            *Service
	cookie         CookieConfig
	accountLimiter *middleware.RateLimiter
	loginLimiter   *middleware.RateLimiter
	writeErr       func(http.ResponseWriter, *http.Request, error)
}

func NewHandler(svc *Service, cookie CookieConfig, writeErr func(http.ResponseWriter, *http.Request, error)) *Handler {
	return &Handler{
		svc:    svc,
		cookie: cookie,
		// Per account and client: a burst of 5, then one attempt every 3 minutes.
		// Keyed with the IP so a stranger can't lock a user out by guessing
		// their password from elsewhere.
		loginLimiter: middleware.NewRateLimiter(1.0/180, 5),
		// Per account across all clients: a looser ceiling against
		// distributed guessing.
		accountLimiter: middleware.NewRateLimiter(1.0/60, 30),
		writeErr:       writeErr,
	}
}

// Authenticate attaches the session from the cookie or Bearer header when
// valid. It never rejects; RequireAuth does.
func (h *Handler) Authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, viaCookie := "", false
		if v := r.Header.Get("Authorization"); strings.HasPrefix(v, "Bearer ") {
			token = strings.TrimPrefix(v, "Bearer ")
		} else if c, err := r.Cookie(SessionCookieName); err == nil {
			token, viaCookie = c.Value, true
		}
		if token == "" {
			next.ServeHTTP(w, r)
			return
		}
		a, err := h.svc.Authenticate(r.Context(), token)
		if err != nil {
			if !errors.Is(err, ErrUnauthenticated) {
				h.writeErr(w, r, err)
				return
			}
			if viaCookie {
				h.clearCookie(w)
			}
			next.ServeHTTP(w, r)
			return
		}
		a.ViaCookie = viaCookie
		ctx := database.WithUser(r.Context(), a.UserID)
		next.ServeHTTP(w, r.WithContext(contextWithAuth(ctx, a)))
	})
}

// RequireAuth rejects anonymous requests with 401.
func RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := AuthFrom(r); !ok {
			respond.Error(w, r, http.StatusUnauthorized, respond.CodeUnauthenticated, "Sign in to continue.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) PublicRoutes(r chi.Router) {
	r.Post("/auth/register", h.register)
	r.Post("/auth/login", h.login)
	r.Post("/auth/verify-email", h.verifyEmail)
	r.Post("/auth/forgot-password", h.forgotPassword)
	r.Post("/auth/reset-password", h.resetPassword)
	r.Post("/auth/mfa/verify", h.verifyMFA)
	r.Post("/auth/mfa/resend", h.resendMFA)
}

func (h *Handler) UserRoutes(r chi.Router) {
	r.Post("/auth/logout", h.logout)
	r.Get("/me", h.me)
	r.Patch("/me", h.updateProfile)
	r.Get("/auth/sessions", h.listSessions)
	r.Delete("/auth/sessions/{session_id}", h.revokeSession)
	r.Post("/auth/sessions/revoke-others", h.revokeOthers)
	r.Post("/auth/resend-verification", h.resendVerification)
	r.Post("/auth/change-password", h.changePassword)
	r.Post("/auth/mfa/setup", h.startMFASetup)
	r.Post("/auth/mfa/setup/confirm", h.confirmMFASetup)
	r.Post("/auth/mfa/disable", h.disableMFA)
	r.Post("/auth/mfa/recovery-codes", h.regenerateRecoveryCodes)
}

type authResponse struct {
	User User `json:"user"`
	// Token is returned only to clients that ask for bearer tokens
	// (X-Auth-Mode: token); browsers get the HttpOnly cookie instead.
	Token string `json:"token,omitempty"`
}

func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	var in RegisterInput
	if err := validation.DecodeJSON(r, &in); err != nil {
		h.writeErr(w, r, err)
		return
	}
	user, token, err := h.svc.Register(r.Context(), in)
	if err != nil {
		h.writeErr(w, r, err)
		return
	}
	respond.Data(w, r, http.StatusCreated, h.issue(w, r, user, token))
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var in LoginInput
	if err := validation.DecodeJSON(r, &in); err != nil {
		h.writeErr(w, r, err)
		return
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if ok, _ := h.loginLimiter.Allow(email + "|" + middleware.ClientIP(r)); !ok {
		h.writeErr(w, r, ErrTooManyAttempts)
		return
	}
	if ok, _ := h.accountLimiter.Allow(email); !ok {
		h.writeErr(w, r, ErrTooManyAttempts)
		return
	}
	res, err := h.svc.Login(r.Context(), in)
	if err != nil {
		h.writeErr(w, r, err)
		return
	}
	h.respondLogin(w, r, res)
}

type mfaChallenge struct {
	MFARequired    bool   `json:"mfa_required"`
	ChallengeToken string `json:"challenge_token"`
}

func (h *Handler) respondLogin(w http.ResponseWriter, r *http.Request, res LoginResult) {
	if res.MFAChallenge != "" {
		respond.Data(w, r, http.StatusOK, mfaChallenge{MFARequired: true, ChallengeToken: res.MFAChallenge})
		return
	}
	respond.Data(w, r, http.StatusOK, h.issue(w, r, res.User, res.Token))
}

func decode[T any](h *Handler, w http.ResponseWriter, r *http.Request) (T, bool) {
	var in T
	if err := validation.DecodeJSON(r, &in); err != nil {
		h.writeErr(w, r, err)
		return in, false
	}
	return in, true
}

func (h *Handler) done(w http.ResponseWriter, r *http.Request, err error, status int) {
	if err != nil {
		h.writeErr(w, r, err)
		return
	}
	w.WriteHeader(status)
}

type tokenInput struct {
	Token string `json:"token" validate:"required,max=128"`
}

func (h *Handler) verifyEmail(w http.ResponseWriter, r *http.Request) {
	if in, ok := decode[tokenInput](h, w, r); ok {
		h.done(w, r, h.svc.VerifyEmail(r.Context(), in.Token), http.StatusNoContent)
	}
}

func (h *Handler) resendVerification(w http.ResponseWriter, r *http.Request) {
	a, _ := AuthFrom(r)
	h.done(w, r, h.svc.ResendVerification(r.Context(), a.UserID), http.StatusAccepted)
}

func (h *Handler) forgotPassword(w http.ResponseWriter, r *http.Request) {
	in, ok := decode[struct {
		Email string `json:"email" validate:"required,max=254"`
	}](h, w, r)
	if !ok {
		return
	}
	if allowed, _ := h.loginLimiter.Allow("reset:" + strings.ToLower(strings.TrimSpace(in.Email))); !allowed {
		w.WriteHeader(http.StatusAccepted) // same response either way
		return
	}
	h.done(w, r, h.svc.ForgotPassword(r.Context(), in.Email), http.StatusAccepted)
}

func (h *Handler) resetPassword(w http.ResponseWriter, r *http.Request) {
	in, ok := decode[struct {
		Token    string `json:"token" validate:"required,max=128"`
		Password string `json:"password" validate:"required"`
	}](h, w, r)
	if ok {
		h.done(w, r, h.svc.ResetPassword(r.Context(), in.Token, in.Password), http.StatusNoContent)
	}
}

func (h *Handler) verifyMFA(w http.ResponseWriter, r *http.Request) {
	in, ok := decode[struct {
		ChallengeToken string `json:"challenge_token" validate:"required,max=128"`
		Code           string `json:"code" validate:"omitempty,max=12"`
		RecoveryCode   string `json:"recovery_code" validate:"omitempty,max=32"`
	}](h, w, r)
	if !ok {
		return
	}
	if in.Code == "" && in.RecoveryCode == "" {
		h.writeErr(w, r, ErrInvalidCode)
		return
	}
	res, err := h.svc.VerifyMFA(r.Context(), in.ChallengeToken, in.Code, in.RecoveryCode)
	if err != nil {
		h.writeErr(w, r, err)
		return
	}
	h.respondLogin(w, r, res)
}

func (h *Handler) resendMFA(w http.ResponseWriter, r *http.Request) {
	in, ok := decode[struct {
		ChallengeToken string `json:"challenge_token" validate:"required,max=128"`
	}](h, w, r)
	if ok {
		h.done(w, r, h.svc.ResendMFACode(r.Context(), in.ChallengeToken), http.StatusAccepted)
	}
}

func (h *Handler) updateProfile(w http.ResponseWriter, r *http.Request) {
	a, _ := AuthFrom(r)
	in, ok := decode[UpdateProfileInput](h, w, r)
	if !ok {
		return
	}
	user, err := h.svc.UpdateProfile(r.Context(), a.UserID, in)
	if err != nil {
		h.writeErr(w, r, err)
		return
	}
	respond.Data(w, r, http.StatusOK, user)
}

func (h *Handler) changePassword(w http.ResponseWriter, r *http.Request) {
	a, _ := AuthFrom(r)
	if in, ok := decode[ChangePasswordInput](h, w, r); ok {
		h.done(w, r, h.svc.ChangePassword(r.Context(), a, in), http.StatusNoContent)
	}
}

func (h *Handler) startMFASetup(w http.ResponseWriter, r *http.Request) {
	a, _ := AuthFrom(r)
	h.done(w, r, h.svc.StartMFASetup(r.Context(), a.UserID), http.StatusAccepted)
}

type recoveryCodes struct {
	RecoveryCodes []string `json:"recovery_codes"`
}

func (h *Handler) confirmMFASetup(w http.ResponseWriter, r *http.Request) {
	a, _ := AuthFrom(r)
	in, ok := decode[struct {
		Code string `json:"code" validate:"required,max=12"`
	}](h, w, r)
	if !ok {
		return
	}
	codes, err := h.svc.ConfirmMFASetup(r.Context(), a.UserID, in.Code)
	if err != nil {
		h.writeErr(w, r, err)
		return
	}
	respond.Data(w, r, http.StatusOK, recoveryCodes{codes})
}

type passwordInput struct {
	Password string `json:"password" validate:"required,max=1024"`
}

func (h *Handler) disableMFA(w http.ResponseWriter, r *http.Request) {
	a, _ := AuthFrom(r)
	if in, ok := decode[passwordInput](h, w, r); ok {
		h.done(w, r, h.svc.DisableMFA(r.Context(), a.UserID, in.Password), http.StatusNoContent)
	}
}

func (h *Handler) regenerateRecoveryCodes(w http.ResponseWriter, r *http.Request) {
	a, _ := AuthFrom(r)
	in, ok := decode[passwordInput](h, w, r)
	if !ok {
		return
	}
	codes, err := h.svc.RegenerateRecoveryCodes(r.Context(), a.UserID, in.Password)
	if err != nil {
		h.writeErr(w, r, err)
		return
	}
	respond.Data(w, r, http.StatusOK, recoveryCodes{codes})
}

func (h *Handler) issue(w http.ResponseWriter, r *http.Request, user User, token string) authResponse {
	if r.Header.Get("X-Auth-Mode") == "token" {
		return authResponse{User: user, Token: token}
	}
	http.SetCookie(w, &http.Cookie{
		Name: SessionCookieName, Value: token, Path: "/", HttpOnly: true, Secure: h.cookie.Secure,
		SameSite: http.SameSiteLaxMode, MaxAge: int(h.cookie.TTL.Seconds()),
	})
	return authResponse{User: user}
}

func (h *Handler) clearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: SessionCookieName, Value: "", Path: "/", HttpOnly: true, Secure: h.cookie.Secure,
		SameSite: http.SameSiteLaxMode, MaxAge: -1,
	})
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	a, _ := AuthFrom(r)
	if err := h.svc.Logout(r.Context(), a); err != nil {
		h.writeErr(w, r, err)
		return
	}
	h.clearCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	a, _ := AuthFrom(r)
	user, err := h.svc.Me(r.Context(), a.UserID)
	if err != nil {
		h.writeErr(w, r, err)
		return
	}
	respond.Data(w, r, http.StatusOK, user)
}

func (h *Handler) listSessions(w http.ResponseWriter, r *http.Request) {
	a, _ := AuthFrom(r)
	sessions, err := h.svc.ListSessions(r.Context(), a)
	if err != nil {
		h.writeErr(w, r, err)
		return
	}
	respond.Data(w, r, http.StatusOK, sessions)
}

func (h *Handler) revokeSession(w http.ResponseWriter, r *http.Request) {
	a, _ := AuthFrom(r)
	id, err := uuid.Parse(chi.URLParam(r, "session_id"))
	if err != nil {
		h.writeErr(w, r, ErrSessionNotFound)
		return
	}
	if err := h.svc.RevokeSession(r.Context(), a, id); err != nil {
		h.writeErr(w, r, err)
		return
	}
	if id == a.SessionID {
		h.clearCookie(w)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) revokeOthers(w http.ResponseWriter, r *http.Request) {
	a, _ := AuthFrom(r)
	n, err := h.svc.RevokeOtherSessions(r.Context(), a)
	if err != nil {
		h.writeErr(w, r, err)
		return
	}
	respond.Data(w, r, http.StatusOK, map[string]int64{"revoked": n})
}
