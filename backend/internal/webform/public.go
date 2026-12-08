package webform

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Okemwag/rominopage/backend/internal/platform/pagination"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Okemwag/rominopage/backend/db/generated/acquisitiondb"
	"github.com/Okemwag/rominopage/backend/internal/contact"
	"github.com/Okemwag/rominopage/backend/internal/integration"
	"github.com/Okemwag/rominopage/backend/internal/lead"
	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/http/kit"
	"github.com/Okemwag/rominopage/backend/internal/platform/http/respond"
	"github.com/Okemwag/rominopage/backend/internal/platform/ids"
	mw "github.com/Okemwag/rominopage/backend/internal/platform/middleware"
	"github.com/Okemwag/rominopage/backend/internal/platform/validation"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// PublicForm is what a visitor's browser sees: no mapping, tags or origins.
type PublicForm struct {
	// BusinessName says who receives the answers (visitors should know).
	BusinessName   string        `json:"business_name"`
	Title          string        `json:"title"`
	Description    string        `json:"description"`
	Fields         []PublicField `json:"fields"`
	SubmitLabel    string        `json:"submit_label"`
	SuccessMessage string        `json:"success_message"`
	ConsentText    *string       `json:"consent_text"`
}

type PublicField struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Type        string   `json:"type"`
	Required    bool     `json:"required"`
	Placeholder string   `json:"placeholder,omitempty"`
	Options     []string `json:"options,omitempty"`
}

type SubmitInput struct {
	Fields       map[string]string `json:"fields" validate:"max=50"`
	SubmissionID string            `json:"submission_id" validate:"omitempty,min=8,max=100"`
	PageURL      string            `json:"page_url" validate:"max=1000"`
	Referrer     string            `json:"referrer" validate:"max=1000"`
	UTM          map[string]string `json:"utm" validate:"max=10"`
	Consent      bool              `json:"consent"`
	// Honeypot: a hidden input real visitors leave empty.
	Website string `json:"website"`
	// FillMS is how long the visitor spent on the form, measured by the
	// browser (no clock skew); bots submit instantly. 0 or less means unknown.
	FillMS int64 `json:"fill_ms"`
}

type SubmitResult struct {
	Message     string  `json:"message"`
	RedirectURL *string `json:"redirect_url"`
}

var (
	errClosed        = apperr.NotFound("This form isn't accepting responses.")
	publicKeyPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{16,64}$`)
	emailPattern     = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)
	phonePattern     = regexp.MustCompile(`^[+0-9 ()\-.]{6,25}$`)
	utmKeys          = []string{"utm_source", "utm_medium", "utm_campaign", "utm_term", "utm_content", "gclid", "fbclid"}
	minFillTime      = 2 * time.Second
	maxValueChars    = 2000
)

// resolve finds a form by its public key across tenants (definer function).
func (s *Service) resolve(ctx context.Context, key string) (uuid.UUID, acquisitiondb.WebForm, error) {
	if !publicKeyPattern.MatchString(key) {
		return uuid.Nil, acquisitiondb.WebForm{}, errClosed
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return uuid.Nil, acquisitiondb.WebForm{}, err
	}
	routes, err := integration.RouteOrgs(ctx, tx, RouteProvider, key)
	_ = tx.Rollback(ctx)
	if err != nil {
		return uuid.Nil, acquisitiondb.WebForm{}, err
	}
	if len(routes) != 1 {
		return uuid.Nil, acquisitiondb.WebForm{}, errClosed
	}
	orgID := routes[0].OrganizationID
	var form acquisitiondb.WebForm
	err = database.InTenantTx(ctx, s.Pool, orgID, func(tx pgx.Tx) error {
		form, err = acquisitiondb.New(tx).GetWebForm(ctx, acquisitiondb.GetWebFormParams{OrganizationID: orgID, ID: routes[0].TargetID})
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && !form.Active) {
			return errClosed
		}
		return err
	})
	return orgID, form, err
}

func (s *Service) Public(ctx context.Context, key string) (PublicForm, acquisitiondb.WebForm, error) {
	orgID, row, err := s.resolve(ctx, key)
	if err != nil {
		return PublicForm{}, row, err
	}
	var business string
	if err := database.InTenantTx(ctx, s.Pool, orgID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT name FROM organizations WHERE id = $1", orgID).Scan(&business)
	}); err != nil {
		return PublicForm{}, row, err
	}
	f := s.view(row)
	out := PublicForm{BusinessName: business, Title: f.Title, Description: f.Description, SubmitLabel: f.SubmitLabel, SuccessMessage: f.SuccessMessage,
		ConsentText: f.ConsentText, Fields: []PublicField{}}
	if out.Title == "" {
		out.Title = f.Name
	}
	for _, fl := range f.Fields {
		out.Fields = append(out.Fields, PublicField{Key: fl.Key, Label: fl.Label, Type: fl.Type, Required: fl.Required,
			Placeholder: fl.Placeholder, Options: fl.Options})
	}
	return out, row, nil
}

// Submit validates and stores a submission and creates the lead in one
// transaction. Spam (honeypot, instant submits) gets the same success reply
// but stores nothing, so bots learn nothing.
func (s *Service) Submit(ctx context.Context, key, clientIP string, in SubmitInput) (SubmitResult, error) {
	orgID, row, err := s.resolve(ctx, key)
	if err != nil {
		return SubmitResult{}, err
	}
	form := s.view(row)
	res := SubmitResult{Message: form.SuccessMessage, RedirectURL: form.RedirectURL}
	if in.Website != "" || (in.FillMS > 0 && time.Duration(in.FillMS)*time.Millisecond < minFillTime) {
		return res, nil
	}
	values := map[string]string{}
	var intake []lead.IntakeField
	var errs []respond.FieldError
	for _, f := range form.Fields {
		v := strings.TrimSpace(in.Fields[f.Key])
		if len(v) > maxValueChars {
			errs = append(errs, respond.FieldError{Field: f.Key, Message: "Keep this under 2,000 characters."})
			continue
		}
		switch {
		case v == "" && f.Required:
			errs = append(errs, respond.FieldError{Field: f.Key, Message: "Fill in " + f.Label + "."})
		case v == "":
		case f.Type == "email" && !emailPattern.MatchString(v):
			errs = append(errs, respond.FieldError{Field: f.Key, Message: "Enter a valid email address."})
		case f.Type == "phone" && !phonePattern.MatchString(v):
			errs = append(errs, respond.FieldError{Field: f.Key, Message: "Enter a valid phone number."})
		case f.Type == "select" && !slices.Contains(f.Options, v):
			errs = append(errs, respond.FieldError{Field: f.Key, Message: "Choose one of the options."})
		default:
			values[f.Key] = v
			intake = append(intake, lead.IntakeField{Key: f.Key, Label: f.Label, Value: v, Target: f.MapsTo})
		}
	}
	if form.ConsentText != nil && !in.Consent {
		errs = append(errs, respond.FieldError{Field: "consent", Message: "Tick the box to agree before sending."})
	}
	if len(errs) > 0 {
		return SubmitResult{}, apperr.Validation(errs...)
	}
	if len(values) == 0 {
		return SubmitResult{}, apperr.Field("fields", "Fill in the form before sending.")
	}
	attr := map[string]string{"provider": RouteProvider, "form_id": form.ID.String(), "form_name": form.Name}
	if u := cleanURL(in.PageURL); u != "" {
		attr["page_url"] = u
	}
	if u := cleanURL(in.Referrer); u != "" {
		attr["referrer"] = u
	}
	for _, k := range utmKeys {
		if v := strings.TrimSpace(in.UTM[k]); v != "" && len(v) <= 200 {
			attr[k] = v
		}
	}
	if form.ConsentText != nil {
		attr["consent"] = "given"
		values["consent"] = "yes"
	}
	var consent *contact.ConsentInput
	if form.ConsentText != nil {
		consent = &contact.ConsentInput{Purpose: "service", LawfulBasis: "consent", Status: "granted", Source: "web_form",
			Evidence: map[string]any{"form_id": form.ID, "consent_text": *form.ConsentText, "page_url": attr["page_url"], "submission_id": in.SubmissionID}}
	}
	data, _ := json.Marshal(values)
	ipHash := s.Vault.Digest("web_form_ip", key, clientIP)
	err = database.InTenantTx(ctx, s.Pool, orgID, func(tx pgx.Tx) error {
		q := acquisitiondb.New(tx)
		subID, err := q.InsertSubmission(ctx, acquisitiondb.InsertSubmissionParams{ID: ids.New(), OrganizationID: orgID, FormID: form.ID,
			ClientSubmissionID: pgtype.Text{String: in.SubmissionID, Valid: in.SubmissionID != ""}, Data: data,
			PageUrl: pgtype.Text{String: attr["page_url"], Valid: attr["page_url"] != ""}, Referrer: pgtype.Text{String: attr["referrer"], Valid: attr["referrer"] != ""},
			IpHash: ipHash})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // a retry of a submission we already have
		}
		if err != nil {
			return err
		}
		title := form.Title
		if title == "" {
			title = form.Name
		}
		r, err := s.Leads.IngestTx(ctx, tx, orgID, lead.IngestInput{Title: "Website: " + title, SourceType: "website",
			Fields: intake, Attribution: attr, Tags: form.Tags, Consent: consent})
		var ae *apperr.Error
		if errors.As(err, &ae) && ae.Status == http.StatusUnprocessableEntity {
			// Internal field names (custom fields, contact rules) mean nothing
			// to a visitor.
			return apperr.Field("fields", "We couldn't save these details. Check them and try again.")
		}
		if err != nil {
			return err
		}
		if err := q.LinkSubmission(ctx, acquisitiondb.LinkSubmissionParams{OrganizationID: orgID, ID: subID,
			LeadID: uuid.NullUUID{UUID: r.LeadID, Valid: true}, ContactID: uuid.NullUUID{UUID: r.ContactID, Valid: true}}); err != nil {
			return err
		}
		return q.CountWebFormSubmission(ctx, acquisitiondb.CountWebFormSubmissionParams{OrganizationID: orgID, ID: form.ID})
	})
	if err != nil {
		return SubmitResult{}, err
	}
	return res, nil
}

// cleanURL keeps http(s) URLs without credentials or fragments.
func cleanURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	u.User, u.Fragment = nil, ""
	s := u.String()
	if len(s) > 1000 {
		return ""
	}
	return s
}

// Handlers -----------------------------------------------------------------------

type Handler struct {
	Svc      *Service
	WriteErr kit.ErrorWriter
	// perForm caps a form's total intake; perVisitor caps one IP on one
	// form, and only runs when client IPs are real (TRUST_PROXY_HEADERS):
	// otherwise every visitor shares the proxy's address.
	perForm, perVisitor *mw.RateLimiter
}

func NewHandler(svc *Service, writeErr kit.ErrorWriter, trustProxyHeaders bool) *Handler {
	h := &Handler{Svc: svc, WriteErr: writeErr, perForm: mw.NewRateLimiter(1, 120)}
	if trustProxyHeaders {
		h.perVisitor = mw.NewRateLimiter(1.0/60, 10)
	}
	return h
}

func (h *Handler) TenantRoutes(r chi.Router) {
	r.Get("/web-forms", h.list)
	r.Post("/web-forms", h.create)
	r.Get("/web-forms/{form_id}", h.get)
	r.Patch("/web-forms/{form_id}", h.update)
	r.Delete("/web-forms/{form_id}", h.delete)
	r.Get("/web-forms/{form_id}/submissions", h.submissions)
}

func (h *Handler) ExternalRoutes(r chi.Router) {
	r.Get("/public/forms/{key}", h.publicForm)
	r.Options("/public/forms/{key}/submissions", h.preflight)
	r.Post("/public/forms/{key}/submissions", h.submit)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	items, err := h.Svc.List(r.Context(), kit.Principal(r))
	kit.List(w, r, h.WriteErr, items, "", len(items), err)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	if in, ok := kit.Decode[Input](w, r, h.WriteErr); ok {
		f, err := h.Svc.Create(r.Context(), kit.Principal(r), in)
		kit.Reply(w, r, h.WriteErr, http.StatusCreated, f, err)
	}
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	if id, ok := kit.PathID(w, r, "form_id", ErrNotFound, h.WriteErr); ok {
		f, err := h.Svc.Get(r.Context(), kit.Principal(r), id)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, f, err)
	}
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, ok := kit.PathID(w, r, "form_id", ErrNotFound, h.WriteErr)
	if !ok {
		return
	}
	if in, ok := kit.Decode[Input](w, r, h.WriteErr); ok {
		f, err := h.Svc.Update(r.Context(), kit.Principal(r), id, in)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, f, err)
	}
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	id, ok := kit.PathID(w, r, "form_id", ErrNotFound, h.WriteErr)
	if !ok {
		return
	}
	if err := h.Svc.Delete(r.Context(), kit.Principal(r), id); err != nil {
		h.WriteErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) submissions(w http.ResponseWriter, r *http.Request) {
	id, ok := kit.PathID(w, r, "form_id", ErrNotFound, h.WriteErr)
	if !ok {
		return
	}
	page, err := pagination.Parse(r.URL.Query(), SubmissionsCursor)
	if err != nil {
		h.WriteErr(w, r, apperr.Field("cursor", err.Error()))
		return
	}
	items, next, err := h.Svc.Submissions(r.Context(), kit.Principal(r), id, page)
	kit.List(w, r, h.WriteErr, items, next, page.Limit, err)
}

// allowOrigin answers CORS for a form: the web app itself (hosted page,
// through its proxy) and the websites listed on the form. No credentials.
func (h *Handler) allowOrigin(w http.ResponseWriter, r *http.Request, form acquisitiondb.WebForm) bool {
	origin := r.Header.Get("Origin")
	w.Header().Add("Vary", "Origin")
	if origin == "" {
		return true // server-to-server posts
	}
	if origin != strings.TrimRight(h.Svc.WebBaseURL, "/") && !slices.Contains(form.AllowedOrigins, origin) {
		return false
	}
	w.Header().Set("Access-Control-Allow-Origin", origin)
	return true
}

func (h *Handler) publicForm(w http.ResponseWriter, r *http.Request) {
	f, row, err := h.Svc.Public(r.Context(), chi.URLParam(r, "key"))
	if err != nil {
		h.WriteErr(w, r, err)
		return
	}
	h.allowOrigin(w, r, row)
	w.Header().Set("Cache-Control", "no-store")
	respond.Data(w, r, http.StatusOK, f)
}

func (h *Handler) preflight(w http.ResponseWriter, r *http.Request) {
	_, row, err := h.Svc.resolve(r.Context(), chi.URLParam(r, "key"))
	if err != nil || !h.allowOrigin(w, r, row) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	w.Header().Set("Access-Control-Max-Age", "600")
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) submit(w http.ResponseWriter, r *http.Request) {
	key := chi.URLParam(r, "key")
	ip := mw.ClientIP(r)
	if !h.allow(key, ip) {
		respond.Error(w, r, http.StatusTooManyRequests, respond.CodeRateLimited, "Too many submissions. Try again in a few minutes.")
		return
	}
	_, row, err := h.Svc.resolve(r.Context(), key)
	if err != nil {
		h.WriteErr(w, r, err)
		return
	}
	if !h.allowOrigin(w, r, row) {
		respond.Error(w, r, http.StatusForbidden, respond.CodeForbidden, "This website isn't allowed to send to this form.")
		return
	}
	var in SubmitInput
	if err := validation.DecodeJSON(r, &in); err != nil {
		h.WriteErr(w, r, err)
		return
	}
	res, err := h.Svc.Submit(r.Context(), key, ip, in)
	kit.Reply(w, r, h.WriteErr, http.StatusCreated, res, err)
}

func (h *Handler) allow(key, ip string) bool {
	if ok, _ := h.perForm.Allow(key); !ok {
		return false
	}
	if h.perVisitor != nil {
		if ok, _ := h.perVisitor.Allow(key + "|" + ip); !ok {
			return false
		}
	}
	return true
}
