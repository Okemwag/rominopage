package whatsapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Okemwag/rominopage/backend/db/generated/acquisitiondb"
	"github.com/Okemwag/rominopage/backend/db/generated/inboxdb"
	"github.com/Okemwag/rominopage/backend/internal/audit"
	"github.com/Okemwag/rominopage/backend/internal/authorization"
	"github.com/Okemwag/rominopage/backend/internal/conversation"
	"github.com/Okemwag/rominopage/backend/internal/integration"
	"github.com/Okemwag/rominopage/backend/internal/integration/meta"
	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/events"
	"github.com/Okemwag/rominopage/backend/internal/platform/ids"
	"github.com/Okemwag/rominopage/backend/internal/platform/validation"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	provider  = integration.ProviderWhatsApp
	tokenName = "access_token"
)

var (
	ErrNumberTaken  = apperr.Conflict("This WhatsApp number is already connected to another SalesFlow organization.")
	ErrNotConnected = apperr.New(409, "INTEGRATION_DISCONNECTED", "Connect a WhatsApp number in Settings first.")
	ErrSignupOff    = apperr.New(409, "INTEGRATION_DISCONNECTED", "Embedded Signup isn't configured on this server. Connect with a system-user token instead.")
)

var numericID = regexp.MustCompile(`^[0-9]{5,25}$`)

type Service struct {
	Pool         *pgxpool.Pool
	Client       *Client
	Integrations *integration.Service
	// ConfigID is the Embedded Signup configuration (META_WHATSAPP_CONFIG_ID).
	ConfigID string
}

// token loads the integration's business token.
func (s *Service) token(ctx context.Context, orgID, integrationID uuid.UUID) (string, error) {
	var tok []byte
	err := database.InTenantTx(ctx, s.Pool, orgID, func(tx pgx.Tx) error {
		in, err := acquisitiondb.New(tx).GetIntegration(ctx, acquisitiondb.GetIntegrationParams{OrganizationID: orgID, ID: integrationID})
		if err != nil {
			return err
		}
		if in.Status == "disconnected" {
			return integration.ErrNoSecret
		}
		tok, err = s.Integrations.SecretTx(ctx, tx, orgID, integrationID, tokenName)
		return err
	})
	if errors.Is(err, integration.ErrNoSecret) || errors.Is(err, pgx.ErrNoRows) {
		return "", &conversation.SendError{Class: conversation.AuthorizationRequired, Detail: "This WhatsApp number is disconnected. Reconnect it in Settings.", Err: err}
	}
	return string(tok), err
}

// Send implements conversation.Channel.
func (s *Service) Send(ctx context.Context, out conversation.Outbound) (string, error) {
	tok, err := s.token(ctx, out.OrganizationID, out.IntegrationID)
	if err != nil {
		var se *conversation.SendError
		if errors.As(err, &se) {
			return "", err
		}
		// Nothing reached WhatsApp yet, so retrying is safe.
		return "", &conversation.SendError{Class: conversation.Transient, Detail: "Couldn't read the WhatsApp credentials.", Err: err}
	}
	payload := map[string]any{"recipient_type": "individual", "to": out.To}
	if out.ReplyToID != "" {
		payload["context"] = map[string]string{"message_id": out.ReplyToID}
	}
	switch out.Type {
	case "text":
		payload["type"] = "text"
		payload["text"] = map[string]any{"body": out.Text, "preview_url": strings.Contains(out.Text, "https://")}
	case "template":
		tmpl := map[string]any{"name": out.TemplateName, "language": map[string]string{"code": out.TemplateLanguage}}
		if len(out.TemplateParams) > 0 {
			params := make([]map[string]string, len(out.TemplateParams))
			for i, v := range out.TemplateParams {
				params[i] = map[string]string{"type": "text", "text": v}
			}
			tmpl["components"] = []map[string]any{{"type": "body", "parameters": params}}
		}
		payload["type"] = "template"
		payload["template"] = tmpl
	case "image", "document":
		// Uploading is safe to retry: nothing reaches the customer yet.
		mediaID, err := s.Client.UploadMedia(ctx, tok, out.PhoneNumberID, out.Media, out.MimeType, out.Filename)
		if err != nil {
			return "", uploadError(err)
		}
		obj := map[string]any{"id": mediaID}
		if out.Text != "" {
			obj["caption"] = out.Text
		}
		if out.Type == "document" && out.Filename != "" {
			obj["filename"] = out.Filename
		}
		payload["type"] = out.Type
		payload[out.Type] = obj
	default:
		return "", &conversation.SendError{Class: conversation.InvalidRequest, Detail: "This message type can't be sent."}
	}
	id, err := s.Client.SendMessage(ctx, tok, out.PhoneNumberID, payload)
	if err != nil {
		return "", classify(err)
	}
	return id, nil
}

// uploadError: an upload that never completed sent nothing, so an
// uncertain upload is still safe to retry.
func uploadError(err error) error {
	se := classify(err)
	if se.Class == conversation.UnknownOutcome {
		se.Class = conversation.Transient
	}
	return se
}

// FetchMedia implements conversation.Channel.
func (s *Service) FetchMedia(ctx context.Context, orgID, integrationID uuid.UUID, mediaID string) ([]byte, string, error) {
	tok, err := s.token(ctx, orgID, integrationID)
	if err != nil {
		return nil, "", err
	}
	return s.Client.DownloadMedia(ctx, tok, mediaID, conversation.MaxInboundMediaBytes)
}

// Connecting ---------------------------------------------------------------------

type ConnectInput struct {
	// AccessToken is a system-user token with whatsapp_business_messaging
	// and whatsapp_business_management (manual connect).
	AccessToken   string `json:"access_token" validate:"required,min=20,max=1024"`
	WabaID        string `json:"waba_id" validate:"required,max=25"`
	PhoneNumberID string `json:"phone_number_id" validate:"required,max=25"`
}

type SignupInput struct {
	Code          string `json:"code" validate:"required,max=2048"`
	WabaID        string `json:"waba_id" validate:"required,max=25"`
	PhoneNumberID string `json:"phone_number_id" validate:"required,max=25"`
}

// Connect verifies a manually supplied token and number.
func (s *Service) Connect(ctx context.Context, p authorization.Principal, in ConnectInput) (Overview, error) {
	if err := p.Require(authorization.IntegrationManage); err != nil {
		return Overview{}, err
	}
	return s.connect(ctx, p, strings.TrimSpace(in.AccessToken), in.WabaID, in.PhoneNumberID)
}

// CompleteSignup finishes Embedded Signup: the browser hands over the code
// and the WABA and number the user picked in Meta's dialog.
func (s *Service) CompleteSignup(ctx context.Context, p authorization.Principal, in SignupInput) (Overview, error) {
	if err := p.Require(authorization.IntegrationManage); err != nil {
		return Overview{}, err
	}
	if !s.Client.Configured() || s.ConfigID == "" {
		return Overview{}, ErrSignupOff
	}
	tok, err := s.Client.ExchangeCode(ctx, in.Code)
	if err != nil {
		return Overview{}, apperr.Field("code", "Meta didn't accept this signup. Start again.")
	}
	return s.connect(ctx, p, tok, in.WabaID, in.PhoneNumberID)
}

func (s *Service) connect(ctx context.Context, p authorization.Principal, token, wabaID, phoneNumberID string) (Overview, error) {
	if !numericID.MatchString(wabaID) {
		return Overview{}, apperr.Field("waba_id", "Enter the numeric WhatsApp Business Account ID.")
	}
	if !numericID.MatchString(phoneNumberID) {
		return Overview{}, apperr.Field("phone_number_id", "Enter the numeric phone number ID (not the phone number).")
	}
	num, err := s.Client.PhoneNumber(ctx, token, phoneNumberID)
	if err != nil {
		if me := (*meta.Error)(nil); errors.As(err, &me) && me.Status < 500 {
			return Overview{}, apperr.Field("access_token", "Meta rejected this token or number: check the token's permissions and the phone number ID.")
		}
		return Overview{}, fmt.Errorf("whatsapp phone number: %w", err)
	}
	numbers, err := s.Client.PhoneNumbers(ctx, token, wabaID)
	if err != nil {
		return Overview{}, apperr.Field("waba_id", "Meta didn't recognise this WhatsApp Business Account for the token.")
	}
	if !slices.ContainsFunc(numbers, func(n PhoneNumber) bool { return n.ID == phoneNumberID }) {
		return Overview{}, apperr.Field("phone_number_id", "This number doesn't belong to that WhatsApp Business Account.")
	}
	if err := s.Client.SubscribeApp(ctx, token, wabaID); err != nil {
		return Overview{}, apperr.Field("access_token", "Meta wouldn't subscribe SalesFlow to this account's messages. Check the token's permissions.")
	}
	templates, tmplErr := s.Client.Templates(ctx, token, wabaID)
	err = database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		owners, err := integration.RouteOrgs(ctx, tx, provider, phoneNumberID)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(owners, func(r integration.Route) bool { return r.OrganizationID != p.OrganizationID }) {
			return ErrNumberTaken
		}
		q := acquisitiondb.New(tx)
		name := "WhatsApp (" + validation.Clip(firstNonEmpty(num.VerifiedName, num.DisplayPhoneNumber), 80) + ")"
		in, err := q.IntegrationByAccount(ctx, acquisitiondb.IntegrationByAccountParams{OrganizationID: p.OrganizationID, Provider: provider,
			ExternalAccountID: pgtype.Text{String: wabaID, Valid: true}})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			in, err = q.InsertIntegration(ctx, acquisitiondb.InsertIntegrationParams{ID: ids.New(), OrganizationID: p.OrganizationID, Provider: provider,
				Status: "connected", DisplayName: name, ExternalAccountID: pgtype.Text{String: wabaID, Valid: true}, ConnectedBy: p.Actor()})
		case err == nil:
			in, err = q.ReconnectIntegration(ctx, acquisitiondb.ReconnectIntegrationParams{OrganizationID: p.OrganizationID, ID: in.ID, DisplayName: name, ConnectedBy: p.Actor()})
		}
		if err != nil {
			return err
		}
		if err := s.Integrations.PutSecretTx(ctx, tx, p.OrganizationID, in.ID, tokenName, []byte(token), nil); err != nil {
			return err
		}
		if _, err := inboxdb.New(tx).UpsertNumber(ctx, inboxdb.UpsertNumberParams{ID: ids.New(), OrganizationID: p.OrganizationID, IntegrationID: in.ID,
			WabaID: wabaID, PhoneNumberID: phoneNumberID, DisplayPhoneNumber: validation.Clip(num.DisplayPhoneNumber, 40),
			VerifiedName: validation.Clip(num.VerifiedName, 200), QualityRating: lowerText(num.QualityRating)}); err != nil {
			return err
		}
		// The number routes messages; the account routes template updates.
		for _, ext := range []string{phoneNumberID, wabaRoute(wabaID)} {
			if err := q.UpsertRoute(ctx, acquisitiondb.UpsertRouteParams{OrganizationID: p.OrganizationID, Provider: provider, ExternalID: ext, TargetID: in.ID}); err != nil {
				return err
			}
		}
		if tmplErr == nil {
			if err := storeTemplates(ctx, tx, p.OrganizationID, in.ID, templates); err != nil {
				return err
			}
		}
		if err := audit.Record(ctx, tx, audit.Entry{OrganizationID: p.OrganizationID, ActorType: audit.ActorUser, ActorID: p.UserID,
			Action: "integration.connected", ResourceType: "integration", ResourceID: in.ID}); err != nil {
			return err
		}
		_, err = events.Append(ctx, tx, events.Event{OrganizationID: p.OrganizationID, Type: "integration.connected", AggregateType: "integration",
			AggregateID: in.ID, AggregateVersion: in.Version, Data: []byte(fmt.Sprintf(`{"provider":%q}`, provider))})
		return err
	})
	// Another workspace connected the same number at the same moment; the
	// global route key let only one of them in.
	if pe := (*pgconn.PgError)(nil); errors.As(err, &pe) && pe.Code == "23505" && strings.Contains(pe.ConstraintName, "integration_routes") {
		return Overview{}, ErrNumberTaken
	}
	if err != nil {
		return Overview{}, err
	}
	return s.Overview(ctx, p)
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}

func lowerText(v string) pgtype.Text {
	v = strings.ToLower(strings.TrimSpace(v))
	return pgtype.Text{String: validation.Clip(v, 20), Valid: v != ""}
}

var templateStatuses = map[string]bool{"draft": true, "pending": true, "approved": true, "rejected": true, "paused": true, "disabled": true}

// storeTemplates upserts the synced templates and disables those removed
// on Meta's side.
func storeTemplates(ctx context.Context, tx pgx.Tx, orgID, integrationID uuid.UUID, templates []Template) error {
	q := inboxdb.New(tx)
	var start time.Time
	if err := tx.QueryRow(ctx, "SELECT now()").Scan(&start); err != nil {
		return err
	}
	for _, t := range templates {
		status := strings.ToLower(t.Status)
		switch status {
		case "in_appeal", "limit_exceeded":
			status = "pending"
		case "pending_deletion", "deleted":
			status = "disabled"
		}
		if !templateStatuses[status] {
			status = "disabled"
		}
		comps, err := json.Marshal(t.Components)
		if err != nil || t.Components == nil {
			comps = []byte("[]")
		}
		if t.Name == "" || t.Language == "" {
			continue
		}
		if err := q.UpsertTemplate(ctx, inboxdb.UpsertTemplateParams{ID: ids.New(), OrganizationID: orgID, IntegrationID: integrationID,
			ProviderTemplateID: t.ID, Name: validation.Clip(t.Name, 512), Language: validation.Clip(t.Language, 20),
			Category: strings.ToLower(validation.Clip(t.Category, 40)), Status: status, Components: comps}); err != nil {
			return err
		}
	}
	// The upserts ran at now() of this transaction, which equals start.
	return q.DisableMissingTemplates(ctx, inboxdb.DisableMissingTemplatesParams{OrganizationID: orgID, IntegrationID: integrationID,
		SyncedAt: pgtype.Timestamptz{Time: start, Valid: true}})
}

// SyncTemplates refreshes templates for every connected number.
func (s *Service) SyncTemplates(ctx context.Context, p authorization.Principal) (Overview, error) {
	if err := p.Require(authorization.IntegrationManage); err != nil {
		return Overview{}, err
	}
	type account struct {
		integrationID uuid.UUID
		waba          string
	}
	var accounts []account
	if err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		nums, err := inboxdb.New(tx).ListNumbers(ctx, p.OrganizationID)
		for _, n := range nums {
			a := account{n.IntegrationID, n.WabaID}
			if n.Active && !slices.Contains(accounts, a) {
				accounts = append(accounts, a)
			}
		}
		return err
	}); err != nil {
		return Overview{}, err
	}
	if len(accounts) == 0 {
		return Overview{}, ErrNotConnected
	}
	for _, a := range accounts {
		tok, err := s.token(ctx, p.OrganizationID, a.integrationID)
		if err != nil {
			return Overview{}, ErrNotConnected
		}
		templates, err := s.Client.Templates(ctx, tok, a.waba)
		if err != nil {
			se := classify(err)
			if se.Class == conversation.AuthorizationRequired {
				if err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
					return integration.MarkTx(ctx, tx, p.OrganizationID, a.integrationID, "reauthorization_required", "WhatsApp access was revoked or expired.")
				}); err != nil {
					slog.ErrorContext(ctx, "whatsapp: marking integration for reauthorization", "organization_id", p.OrganizationID, "error", err)
				}
				return Overview{}, apperr.New(409, "INTEGRATION_DISCONNECTED", "WhatsApp access was revoked or expired. Reconnect the number.")
			}
			return Overview{}, fmt.Errorf("whatsapp templates: %w", err)
		}
		if err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
			if err := storeTemplates(ctx, tx, p.OrganizationID, a.integrationID, templates); err != nil {
				return err
			}
			return acquisitiondb.New(tx).TouchIntegrationSynced(ctx, acquisitiondb.TouchIntegrationSyncedParams{OrganizationID: p.OrganizationID, ID: a.integrationID})
		}); err != nil {
			return Overview{}, err
		}
	}
	return s.Overview(ctx, p)
}

// Overview -----------------------------------------------------------------------

type NumberView struct {
	ID                 uuid.UUID `json:"id"`
	IntegrationID      uuid.UUID `json:"integration_id"`
	DisplayPhoneNumber string    `json:"display_phone_number"`
	VerifiedName       string    `json:"verified_name"`
	QualityRating      *string   `json:"quality_rating"`
	Active             bool      `json:"active"`
	IntegrationStatus  string    `json:"integration_status"`
}

type Overview struct {
	Numbers   []NumberView            `json:"numbers"`
	Templates []conversation.Template `json:"templates"`
	// Signup carries what the browser needs to open Embedded Signup; nil
	// when it isn't configured.
	Signup *SignupConfig `json:"signup"`
	// WebhookPath is where Meta must send webhooks (configured on the app).
	WebhookPath string `json:"webhook_path"`
}

type SignupConfig struct {
	AppID    string `json:"app_id"`
	ConfigID string `json:"config_id"`
}

func (s *Service) Overview(ctx context.Context, p authorization.Principal) (Overview, error) {
	if err := p.Require(authorization.IntegrationManage); err != nil {
		return Overview{}, err
	}
	out := Overview{Numbers: []NumberView{}, Templates: []conversation.Template{}, WebhookPath: "/v1/webhooks/whatsapp"}
	if s.Client.Configured() && s.ConfigID != "" {
		out.Signup = &SignupConfig{AppID: s.Client.AppID, ConfigID: s.ConfigID}
	}
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		q := inboxdb.New(tx)
		nums, err := q.ListNumbers(ctx, p.OrganizationID)
		if err != nil {
			return err
		}
		statuses := map[uuid.UUID]string{}
		for _, n := range nums {
			if _, ok := statuses[n.IntegrationID]; !ok {
				in, err := acquisitiondb.New(tx).GetIntegration(ctx, acquisitiondb.GetIntegrationParams{OrganizationID: p.OrganizationID, ID: n.IntegrationID})
				if err != nil {
					return err
				}
				statuses[n.IntegrationID] = in.Status
				tmpls, err := q.ListTemplates(ctx, inboxdb.ListTemplatesParams{OrganizationID: p.OrganizationID, IntegrationID: n.IntegrationID})
				if err != nil {
					return err
				}
				for _, t := range tmpls {
					out.Templates = append(out.Templates, conversation.TemplateOf(t))
				}
			}
			var quality *string
			if n.QualityRating.Valid {
				quality = &n.QualityRating.String
			}
			out.Numbers = append(out.Numbers, NumberView{ID: n.ID, IntegrationID: n.IntegrationID, DisplayPhoneNumber: n.DisplayPhoneNumber,
				VerifiedName: n.VerifiedName, QualityRating: quality, Active: n.Active, IntegrationStatus: statuses[n.IntegrationID]})
		}
		return nil
	})
	return out, err
}
