// Package webform owns website lead forms: the builder, the hosted and
// embeddable public form, and submissions (E14b; ADR 0007 §9).
package webform

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"github.com/Okemwag/rominopage/backend/internal/platform/pagination"
	"github.com/Okemwag/rominopage/backend/internal/platform/secrets"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Okemwag/rominopage/backend/db/generated/acquisitiondb"
	"github.com/Okemwag/rominopage/backend/internal/audit"
	"github.com/Okemwag/rominopage/backend/internal/authorization"
	"github.com/Okemwag/rominopage/backend/internal/lead"
	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/events"
	"github.com/Okemwag/rominopage/backend/internal/platform/ids"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// RouteProvider is the integration_routes provider for form keys.
const RouteProvider = "web_form"

var ErrNotFound = apperr.NotFound("Form not found.")

// Field is one input on a form.
type Field struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Type        string   `json:"type"`
	Required    bool     `json:"required"`
	Placeholder string   `json:"placeholder,omitempty"`
	Options     []string `json:"options,omitempty"`
	// MapsTo is the intake target (first_name, email, phone, message …).
	MapsTo string `json:"maps_to,omitempty"`
}

var fieldTypes = []string{"text", "email", "phone", "textarea", "select"}

type Form struct {
	ID               uuid.UUID `json:"id"`
	PublicKey        string    `json:"public_key"`
	HostedURL        string    `json:"hosted_url"`
	Name             string    `json:"name"`
	Title            string    `json:"title"`
	Description      string    `json:"description"`
	Fields           []Field   `json:"fields"`
	SubmitLabel      string    `json:"submit_label"`
	SuccessMessage   string    `json:"success_message"`
	RedirectURL      *string   `json:"redirect_url"`
	AllowedOrigins   []string  `json:"allowed_origins"`
	ConsentText      *string   `json:"consent_text"`
	Tags             []string  `json:"tags"`
	Active           bool      `json:"active"`
	SubmissionsCount int32     `json:"submissions_count"`
	Version          int32     `json:"version"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

type Input struct {
	ExpectedVersion int32    `json:"expected_version"`
	Name            string   `json:"name" validate:"required,max=100"`
	Title           string   `json:"title" validate:"max=200"`
	Description     string   `json:"description" validate:"max=1000"`
	Fields          []Field  `json:"fields" validate:"required,min=1,max=30"`
	SubmitLabel     string   `json:"submit_label" validate:"max=40"`
	SuccessMessage  string   `json:"success_message" validate:"max=500"`
	RedirectURL     *string  `json:"redirect_url" validate:"omitempty,max=500"`
	AllowedOrigins  []string `json:"allowed_origins" validate:"max=20"`
	ConsentText     *string  `json:"consent_text" validate:"omitempty,max=500"`
	Tags            []string `json:"tags" validate:"max=10"`
	Active          *bool    `json:"active"`
}

var keyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)

func (in *Input) normalize() error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return apperr.Field("name", "Give the form a name.")
	}
	if strings.TrimSpace(in.SubmitLabel) == "" {
		in.SubmitLabel = "Send"
	}
	if strings.TrimSpace(in.SuccessMessage) == "" {
		in.SuccessMessage = "Thank you. We'll be in touch shortly."
	}
	seen := map[string]bool{}
	reachable := false
	for i := range in.Fields {
		f := &in.Fields[i]
		f.Key, f.Label = strings.TrimSpace(f.Key), strings.TrimSpace(f.Label)
		if !keyPattern.MatchString(f.Key) || seen[f.Key] {
			return apperr.Field("fields", "Field keys must be unique, lowercase and start with a letter ("+f.Key+").")
		}
		seen[f.Key] = true
		if f.Label == "" || len(f.Label) > 100 {
			return apperr.Field("fields", "Every field needs a label of up to 100 characters.")
		}
		if sensitiveLabel(f.Key + " " + f.Label) {
			// Hosted forms carry our domain: they must not become a way to
			// phish for secrets.
			return apperr.Field("fields", "Forms can't ask for passwords, PINs or card details ("+f.Label+").")
		}
		if !slices.Contains(fieldTypes, f.Type) {
			return apperr.Field("fields", "Field type must be text, email, phone, textarea or select.")
		}
		if f.Type == "select" && (len(f.Options) == 0 || len(f.Options) > 50) {
			return apperr.Field("fields", "A choice field needs 1 to 50 options.")
		}
		if f.Type != "select" {
			f.Options = nil
		}
		if len(f.Placeholder) > 100 {
			return apperr.Field("fields", "Placeholders can be up to 100 characters.")
		}
		if f.MapsTo == "" {
			// Sensible defaults: the type, then the key.
			switch f.Type {
			case "email":
				f.MapsTo = lead.FieldEmail
			case "phone":
				f.MapsTo = lead.FieldPhone
			default:
				f.MapsTo = lead.GuessTarget(f.Key)
			}
		}
		if f.MapsTo != "" && !lead.ValidTarget(f.MapsTo) {
			return apperr.Field("fields", "Unknown destination "+f.MapsTo+".")
		}
		if f.MapsTo == lead.FieldEmail || f.MapsTo == lead.FieldPhone {
			reachable = true
		}
	}
	if !reachable {
		return apperr.Field("fields", "Add an email or phone field so you can reach the people who fill in the form.")
	}
	origins := []string{}
	for _, o := range in.AllowedOrigins {
		o = strings.TrimRight(strings.TrimSpace(o), "/")
		if o == "" {
			continue
		}
		u, err := url.Parse(o)
		if err != nil || u.Host == "" || u.Path != "" || u.RawQuery != "" ||
			!(u.Scheme == "https" || (u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1"))) {
			return apperr.Field("allowed_origins", "Websites look like https://example.co.ke (no path).")
		}
		origins = append(origins, u.Scheme+"://"+u.Host)
	}
	in.AllowedOrigins = origins
	if in.RedirectURL != nil {
		if *in.RedirectURL = strings.TrimSpace(*in.RedirectURL); *in.RedirectURL == "" {
			in.RedirectURL = nil
		} else if u, err := url.Parse(*in.RedirectURL); err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
			return apperr.Field("redirect_url", "Use a full https:// address.")
		} else if !slices.Contains(origins, "https://"+u.Host) {
			// Only to the business's own site, never an arbitrary page.
			return apperr.Field("redirect_url", "The thank-you page must be on one of the form's websites.")
		}
	}
	if in.ConsentText != nil && strings.TrimSpace(*in.ConsentText) == "" {
		in.ConsentText = nil
	}
	tags := []string{}
	for _, t := range in.Tags {
		if t = strings.TrimSpace(t); t != "" && len(t) <= 50 {
			tags = append(tags, t)
		}
	}
	in.Tags = tags
	return nil
}

type Service struct {
	Pool       *pgxpool.Pool
	Leads      *lead.Service
	Vault      *secrets.Vault
	WebBaseURL string
}

// Marketing manages forms too (campaign.manage); admins via integration.manage.
func canManage(p authorization.Principal) error {
	if p.Can(authorization.IntegrationManage) || p.Can(authorization.CampaignManage) {
		return nil
	}
	return authorization.ErrForbidden
}

func (s *Service) view(r acquisitiondb.WebForm) Form {
	f := Form{ID: r.ID, PublicKey: r.PublicKey, HostedURL: strings.TrimRight(s.WebBaseURL, "/") + "/f/" + r.PublicKey, Name: r.Name,
		Title: r.Title, Description: r.Description, SubmitLabel: r.SubmitLabel, SuccessMessage: r.SuccessMessage,
		AllowedOrigins: r.AllowedOrigins, Tags: r.Tags, Active: r.Active, SubmissionsCount: r.SubmissionsCount, Version: r.Version,
		CreatedAt: r.CreatedAt.Time, UpdatedAt: r.UpdatedAt.Time, Fields: []Field{}}
	_ = json.Unmarshal(r.Fields, &f.Fields)
	if r.RedirectUrl.Valid {
		f.RedirectURL = &r.RedirectUrl.String
	}
	if r.ConsentText.Valid {
		f.ConsentText = &r.ConsentText.String
	}
	if f.AllowedOrigins == nil {
		f.AllowedOrigins = []string{}
	}
	if f.Tags == nil {
		f.Tags = []string{}
	}
	return f
}

func text(s *string) pgtype.Text {
	if s == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *s, Valid: true}
}

func (s *Service) List(ctx context.Context, p authorization.Principal) ([]Form, error) {
	if err := canManage(p); err != nil {
		return nil, err
	}
	out := []Form{}
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		rows, err := acquisitiondb.New(tx).ListWebForms(ctx, p.OrganizationID)
		for _, r := range rows {
			out = append(out, s.view(r))
		}
		return err
	})
	return out, err
}

func (s *Service) Get(ctx context.Context, p authorization.Principal, id uuid.UUID) (Form, error) {
	if err := canManage(p); err != nil {
		return Form{}, err
	}
	var out Form
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		r, err := acquisitiondb.New(tx).GetWebForm(ctx, acquisitiondb.GetWebFormParams{OrganizationID: p.OrganizationID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		out = s.view(r)
		return err
	})
	return out, err
}

func newKey() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func (s *Service) Create(ctx context.Context, p authorization.Principal, in Input) (Form, error) {
	if err := canManage(p); err != nil {
		return Form{}, err
	}
	if err := in.normalize(); err != nil {
		return Form{}, err
	}
	key, err := newKey()
	if err != nil {
		return Form{}, err
	}
	var out Form
	err = database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		q := acquisitiondb.New(tx)
		fields, _ := json.Marshal(in.Fields)
		active := in.Active == nil || *in.Active
		r, err := q.InsertWebForm(ctx, acquisitiondb.InsertWebFormParams{ID: ids.New(), OrganizationID: p.OrganizationID, PublicKey: key,
			Name: in.Name, Title: in.Title, Description: in.Description, Fields: fields, SubmitLabel: in.SubmitLabel,
			SuccessMessage: in.SuccessMessage, RedirectUrl: text(in.RedirectURL), AllowedOrigins: in.AllowedOrigins,
			ConsentText: text(in.ConsentText), Tags: in.Tags, Active: active, CreatedBy: p.MembershipID})
		if err != nil {
			return err
		}
		if err := q.UpsertRoute(ctx, acquisitiondb.UpsertRouteParams{OrganizationID: p.OrganizationID, Provider: RouteProvider,
			ExternalID: key, TargetID: r.ID}); err != nil {
			return err
		}
		if err := s.record(ctx, tx, p, "web_form.created", r.ID, r.Version); err != nil {
			return err
		}
		out = s.view(r)
		return nil
	})
	return out, err
}

func (s *Service) Update(ctx context.Context, p authorization.Principal, id uuid.UUID, in Input) (Form, error) {
	if err := canManage(p); err != nil {
		return Form{}, err
	}
	if in.ExpectedVersion < 1 {
		return Form{}, apperr.Field("expected_version", "Send the version you last saw.")
	}
	if err := in.normalize(); err != nil {
		return Form{}, err
	}
	var out Form
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		q := acquisitiondb.New(tx)
		cur, err := q.GetWebForm(ctx, acquisitiondb.GetWebFormParams{OrganizationID: p.OrganizationID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		active := cur.Active
		if in.Active != nil {
			active = *in.Active
		}
		fields, _ := json.Marshal(in.Fields)
		r, err := q.UpdateWebForm(ctx, acquisitiondb.UpdateWebFormParams{OrganizationID: p.OrganizationID, ID: id, Name: in.Name,
			Title: in.Title, Description: in.Description, Fields: fields, SubmitLabel: in.SubmitLabel, SuccessMessage: in.SuccessMessage,
			RedirectUrl: text(in.RedirectURL), AllowedOrigins: in.AllowedOrigins, ConsentText: text(in.ConsentText), Tags: in.Tags,
			Active: active, ExpectedVersion: in.ExpectedVersion})
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.VersionConflict
		}
		if err != nil {
			return err
		}
		if err := s.record(ctx, tx, p, "web_form.updated", id, r.Version); err != nil {
			return err
		}
		out = s.view(r)
		return nil
	})
	return out, err
}

func (s *Service) Delete(ctx context.Context, p authorization.Principal, id uuid.UUID) error {
	if err := canManage(p); err != nil {
		return err
	}
	return database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		q := acquisitiondb.New(tx)
		cur, err := q.GetWebForm(ctx, acquisitiondb.GetWebFormParams{OrganizationID: p.OrganizationID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if err := q.DeleteWebForm(ctx, acquisitiondb.DeleteWebFormParams{OrganizationID: p.OrganizationID, ID: id}); err != nil {
			return err
		}
		if err := q.DeleteRoutesFor(ctx, acquisitiondb.DeleteRoutesForParams{OrganizationID: p.OrganizationID, Provider: RouteProvider, TargetID: id}); err != nil {
			return err
		}
		return s.record(ctx, tx, p, "web_form.deleted", id, cur.Version+1)
	})
}

func (s *Service) record(ctx context.Context, tx pgx.Tx, p authorization.Principal, action string, id uuid.UUID, version int32) error {
	if err := audit.Record(ctx, tx, audit.Entry{OrganizationID: p.OrganizationID, ActorType: audit.ActorUser, ActorID: p.UserID,
		Action: action, ResourceType: "web_form", ResourceID: id}); err != nil {
		return err
	}
	_, err := events.Append(ctx, tx, events.Event{OrganizationID: p.OrganizationID, Type: action, AggregateType: "web_form",
		AggregateID: id, AggregateVersion: version})
	return err
}

// Submission is one stored submission, for the settings page.
type Submission struct {
	ID          uuid.UUID         `json:"id"`
	LeadID      *uuid.UUID        `json:"lead_id"`
	LeadTitle   *string           `json:"lead_title"`
	ContactID   *uuid.UUID        `json:"contact_id"`
	ContactName *string           `json:"contact_name"`
	Data        map[string]string `json:"data"`
	PageURL     *string           `json:"page_url"`
	CreatedAt   time.Time         `json:"created_at"`
}

// SubmissionsCursor binds submission cursors to this listing.
const SubmissionsCursor = "form_submissions"

// Submissions lists a form's submissions, newest first. They name people
// who may be on other reps' leads, so reading needs lead.read on all leads.
func (s *Service) Submissions(ctx context.Context, p authorization.Principal, formID uuid.UUID, page pagination.Params) ([]Submission, string, error) {
	if err := canManage(p); err != nil {
		return nil, "", err
	}
	if scope, ok := p.ScopeOf(authorization.LeadRead); !ok || scope != authorization.ScopeAll {
		return nil, "", apperr.Forbidden("Viewing submissions needs access to all leads.")
	}
	out := []Submission{}
	next := ""
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		q := acquisitiondb.New(tx)
		if _, err := q.GetWebForm(ctx, acquisitiondb.GetWebFormParams{OrganizationID: p.OrganizationID, ID: formID}); errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		params := acquisitiondb.ListSubmissionsParams{OrganizationID: p.OrganizationID, FormID: formID, RowLimit: int32(page.Limit + 1)}
		if page.Cursor != nil {
			params.AfterCreatedAt = pgtype.Timestamptz{Time: page.Cursor.At, Valid: true}
			params.AfterID = uuid.NullUUID{UUID: page.Cursor.ID, Valid: true}
		}
		rows, err := q.ListSubmissions(ctx, params)
		if len(rows) > page.Limit {
			rows = rows[:page.Limit]
			last := rows[len(rows)-1]
			next = pagination.Encode(pagination.Cursor{Kind: SubmissionsCursor, At: last.CreatedAt.Time, ID: last.ID})
		}
		for _, r := range rows {
			sub := Submission{ID: r.ID, Data: map[string]string{}, CreatedAt: r.CreatedAt.Time}
			_ = json.Unmarshal(r.Data, &sub.Data)
			if r.LeadID.Valid {
				sub.LeadID = &r.LeadID.UUID
			}
			if r.ContactID.Valid {
				sub.ContactID = &r.ContactID.UUID
			}
			if r.LeadTitle.Valid {
				sub.LeadTitle = &r.LeadTitle.String
			}
			if r.ContactName.Valid {
				sub.ContactName = &r.ContactName.String
			}
			if r.PageUrl.Valid {
				sub.PageURL = &r.PageUrl.String
			}
			out = append(out, sub)
		}
		return err
	})
	return out, next, err
}

var sensitiveWords = regexp.MustCompile(`(?i)\b(password|passcode|pin|cvv|cvc|card number|credit card|debit card|otp|one[- ]time code|m-?pesa pin|secret)\b`)

func sensitiveLabel(s string) bool {
	return sensitiveWords.MatchString(strings.ReplaceAll(s, "_", " "))
}
