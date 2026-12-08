package meta

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Okemwag/rominopage/backend/db/generated/acquisitiondb"
	"github.com/Okemwag/rominopage/backend/internal/audit"
	"github.com/Okemwag/rominopage/backend/internal/authorization"
	"github.com/Okemwag/rominopage/backend/internal/integration"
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

const (
	provider      = integration.ProviderMetaLeadAds
	stateTTL      = 10 * time.Minute
	userTokenName = "user_token"
)

func pageTokenName(pageID string) string { return "page_token:" + pageID }

var (
	ErrNotConfigured = apperr.Conflict("Meta isn't set up on this server yet. Ask your administrator to add META_APP_ID and META_APP_SECRET.")
	ErrBadState      = apperr.Field("state", "This connection link has expired or was already used. Start again from Settings → Integrations.")
	ErrFormNotFound  = apperr.NotFound("Lead form not found.")
	// ErrPageTaken: connected, but some pages already belong to another
	// workspace and were left out.
	ErrPageTaken = errors.New("meta: page connected to another workspace")
)

type Service struct {
	Pool         *pgxpool.Pool
	Graph        *Graph
	Integrations *integration.Service
	Authz        *authorization.Service
	Leads        *lead.Service
	// WebBaseURL is the web origin; OAuth returns through its API proxy.
	WebBaseURL string
}

func (s *Service) redirectURI() string {
	return strings.TrimRight(s.WebBaseURL, "/") + "/api/v1/integrations/meta/callback"
}

// Connect starts OAuth: it stores a single-use state bound to the user and
// organization and returns the Facebook Login URL.
func (s *Service) Connect(ctx context.Context, p authorization.Principal) (string, error) {
	if err := p.Require(authorization.IntegrationManage); err != nil {
		return "", err
	}
	if !s.Graph.Configured() {
		return "", ErrNotConfigured
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	// The organization prefix lets the callback open the right tenant
	// transaction; the random part is what's verified.
	state := p.OrganizationID.String() + "." + base64.RawURLEncoding.EncodeToString(raw)
	sum := sha256.Sum256([]byte(state))
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		return acquisitiondb.New(tx).InsertOAuthState(ctx, acquisitiondb.InsertOAuthStateParams{ID: ids.New(), OrganizationID: p.OrganizationID,
			UserID: p.UserID, Provider: provider, StateHash: sum[:], ExpiresAt: pgtype.Timestamptz{Time: time.Now().Add(stateTTL), Valid: true}})
	})
	if err != nil {
		return "", err
	}
	return s.Graph.AuthURL(s.redirectURI(), state), nil
}

// Callback finishes OAuth for the signed-in user. It returns the
// organization slug so the browser can go back to its settings page.
func (s *Service) Callback(ctx context.Context, userID uuid.UUID, code, state string) (string, error) {
	orgPart, _, ok := strings.Cut(state, ".")
	orgID, err := uuid.Parse(orgPart)
	if !ok || err != nil || code == "" {
		return "", ErrBadState
	}
	// Membership first: the organization ID comes from the browser.
	p, err := s.Authz.Resolve(ctx, orgID, userID)
	if err != nil {
		return "", ErrBadState
	}
	sum := sha256.Sum256([]byte(state))
	var slug string
	err = database.InTenantTx(ctx, s.Pool, orgID, func(tx pgx.Tx) error {
		if _, err := acquisitiondb.New(tx).ConsumeOAuthState(ctx, acquisitiondb.ConsumeOAuthStateParams{OrganizationID: orgID,
			StateHash: sum[:], UserID: userID, Provider: provider}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrBadState
			}
			return err
		}
		return tx.QueryRow(ctx, "SELECT slug FROM organizations WHERE id = $1", orgID).Scan(&slug)
	})
	if err != nil {
		return "", err
	}
	// Still allowed? Roles can change in the minutes spent on Facebook.
	if err := p.Require(authorization.IntegrationManage); err != nil {
		return slug, err
	}
	token, expires, err := s.Graph.ExchangeCode(ctx, code, s.redirectURI())
	if err != nil {
		return slug, fmt.Errorf("meta token exchange: %w", err)
	}
	fbID, fbName, err := s.Graph.Me(ctx, token)
	if err != nil {
		return slug, err
	}
	pages, err := s.Graph.Pages(ctx, token)
	if err != nil {
		return slug, err
	}
	type pageForms struct {
		page       Page
		forms      []Form
		subscribed bool
	}
	var collected []pageForms
	for _, pg := range pages {
		pf := pageForms{page: pg, subscribed: s.Graph.SubscribePage(ctx, pg.ID, pg.AccessToken) == nil}
		if forms, err := s.Graph.Forms(ctx, pg.ID, pg.AccessToken); err == nil {
			pf.forms = forms
		}
		collected = append(collected, pf)
	}
	taken := 0
	err = database.InTenantTx(ctx, s.Pool, orgID, func(tx pgx.Tx) error {
		q := acquisitiondb.New(tx)
		name := "Meta Lead Ads (" + fbName + ")"
		in, err := q.IntegrationByAccount(ctx, acquisitiondb.IntegrationByAccountParams{OrganizationID: orgID, Provider: provider,
			ExternalAccountID: pgtype.Text{String: fbID, Valid: true}})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			in, err = q.InsertIntegration(ctx, acquisitiondb.InsertIntegrationParams{ID: ids.New(), OrganizationID: orgID, Provider: provider,
				Status: "connected", DisplayName: name, ExternalAccountID: pgtype.Text{String: fbID, Valid: true}, ConnectedBy: p.Actor()})
		case err == nil:
			in, err = q.ReconnectIntegration(ctx, acquisitiondb.ReconnectIntegrationParams{OrganizationID: orgID, ID: in.ID, DisplayName: name, ConnectedBy: p.Actor()})
		}
		if err != nil {
			return err
		}
		var exp *time.Time
		if !expires.IsZero() {
			exp = &expires
		}
		if err := s.Integrations.PutSecretTx(ctx, tx, orgID, in.ID, userTokenName, []byte(token), exp); err != nil {
			return err
		}
		for _, pf := range collected {
			owners, err := integration.RouteOrgs(ctx, tx, provider, pf.page.ID)
			if err != nil {
				return err
			}
			if slices.ContainsFunc(owners, func(r integration.Route) bool { return r.OrganizationID != orgID }) {
				taken++
				continue
			}
			if err := s.Integrations.PutSecretTx(ctx, tx, orgID, in.ID, pageTokenName(pf.page.ID), []byte(pf.page.AccessToken), nil); err != nil {
				return err
			}
			row, err := q.UpsertMetaPage(ctx, acquisitiondb.UpsertMetaPageParams{ID: ids.New(), OrganizationID: orgID, IntegrationID: in.ID,
				PageID: pf.page.ID, Name: pf.page.Name})
			if err != nil {
				return err
			}
			if err := q.SetMetaPageSubscribed(ctx, acquisitiondb.SetMetaPageSubscribedParams{OrganizationID: orgID, ID: row.ID, Subscribed: pf.subscribed}); err != nil {
				return err
			}
			if err := q.UpsertRoute(ctx, acquisitiondb.UpsertRouteParams{OrganizationID: orgID, Provider: provider, ExternalID: pf.page.ID, TargetID: in.ID}); err != nil {
				return err
			}
			if err := upsertForms(ctx, q, orgID, row.ID, pf.forms); err != nil {
				return err
			}
		}
		if err := audit.Record(ctx, tx, audit.Entry{OrganizationID: orgID, ActorType: audit.ActorUser, ActorID: userID,
			Action: "integration.connected", ResourceType: "integration", ResourceID: in.ID}); err != nil {
			return err
		}
		_, err = events.Append(ctx, tx, events.Event{OrganizationID: orgID, Type: "integration.connected", AggregateType: "integration",
			AggregateID: in.ID, AggregateVersion: in.Version, Data: []byte(fmt.Sprintf(`{"provider":%q,"pages":%d}`, provider, len(collected)-taken))})
		return err
	})
	if err == nil && taken > 0 {
		err = ErrPageTaken
	}
	return slug, err
}

func upsertForms(ctx context.Context, q *acquisitiondb.Queries, orgID, pageRowID uuid.UUID, forms []Form) error {
	for _, f := range forms {
		questions, _ := json.Marshal(f.Questions)
		mapping, _ := json.Marshal(defaultMapping(f.Questions))
		status := f.Status
		if status == "" {
			status = "ACTIVE"
		}
		if _, err := q.UpsertMetaForm(ctx, acquisitiondb.UpsertMetaFormParams{ID: ids.New(), OrganizationID: orgID, PageRowID: pageRowID,
			FormID: f.ID, Name: f.Name, FormStatus: status, Questions: questions, Mapping: mapping}); err != nil {
			return err
		}
	}
	return nil
}

// defaultMapping maps Meta's standard question types and common keys.
func defaultMapping(questions []Question) map[string]string {
	byType := map[string]string{"EMAIL": lead.FieldEmail, "PHONE": lead.FieldPhone, "FULL_NAME": lead.FieldFullName,
		"FIRST_NAME": lead.FieldFirstName, "LAST_NAME": lead.FieldLastName, "CITY": lead.FieldCity,
		"COMPANY_NAME": lead.FieldCompany, "JOB_TITLE": lead.FieldJobTitle}
	out := map[string]string{}
	for _, q := range questions {
		if t, ok := byType[strings.ToUpper(q.Type)]; ok {
			out[q.Key] = t
		} else if t := lead.GuessTarget(q.Key); t != "" {
			out[q.Key] = t
		}
	}
	return out
}

// Settings view ------------------------------------------------------------------

type FormView struct {
	ID               uuid.UUID         `json:"id"`
	FormID           string            `json:"form_id"`
	Name             string            `json:"name"`
	Status           string            `json:"status"`
	Questions        []Question        `json:"questions"`
	Mapping          map[string]string `json:"mapping"`
	Enabled          bool              `json:"enabled"`
	LeadsReceived    int32             `json:"leads_received"`
	LastReconciledAt *time.Time        `json:"last_reconciled_at"`
	Version          int32             `json:"version"`
}

type PageView struct {
	ID         uuid.UUID  `json:"id"`
	PageID     string     `json:"page_id"`
	Name       string     `json:"name"`
	Subscribed bool       `json:"subscribed"`
	Forms      []FormView `json:"forms"`
}

type Overview struct {
	Configured bool       `json:"configured"`
	Pages      []PageView `json:"pages"`
	Targets    []string   `json:"targets"`
}

func formView(f acquisitiondb.MetaForm) FormView {
	v := FormView{ID: f.ID, FormID: f.FormID, Name: f.Name, Status: f.FormStatus, Enabled: f.Enabled, LeadsReceived: f.LeadsReceived,
		Version: f.Version, Questions: []Question{}, Mapping: map[string]string{}}
	_ = json.Unmarshal(f.Questions, &v.Questions)
	_ = json.Unmarshal(f.Mapping, &v.Mapping)
	if f.LastReconciledAt.Valid {
		t := f.LastReconciledAt.Time
		v.LastReconciledAt = &t
	}
	return v
}

func (s *Service) Overview(ctx context.Context, p authorization.Principal) (Overview, error) {
	if err := p.Require(authorization.IntegrationManage); err != nil {
		return Overview{}, err
	}
	out := Overview{Configured: s.Graph.Configured(), Pages: []PageView{}, Targets: lead.IntakeTargets}
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		q := acquisitiondb.New(tx)
		pages, err := q.ListMetaPages(ctx, p.OrganizationID)
		if err != nil {
			return err
		}
		forms, err := q.ListMetaForms(ctx, p.OrganizationID)
		if err != nil {
			return err
		}
		for _, pg := range pages {
			v := PageView{ID: pg.ID, PageID: pg.PageID, Name: pg.Name, Subscribed: pg.Subscribed, Forms: []FormView{}}
			for _, f := range forms {
				if f.PageRowID == pg.ID {
					v.Forms = append(v.Forms, formView(f))
				}
			}
			out.Pages = append(out.Pages, v)
		}
		return nil
	})
	return out, err
}

type FormInput struct {
	ExpectedVersion int32 `json:"expected_version" validate:"required,min=1"`
	// Enabled and Mapping are optional; an omitted field is left unchanged.
	Enabled *bool             `json:"enabled"`
	Mapping map[string]string `json:"mapping" validate:"max=100"`
}

func (s *Service) UpdateForm(ctx context.Context, p authorization.Principal, id uuid.UUID, in FormInput) (FormView, error) {
	if err := p.Require(authorization.IntegrationManage); err != nil {
		return FormView{}, err
	}
	for k, t := range in.Mapping {
		if t == "" {
			delete(in.Mapping, k)
			continue
		}
		if !lead.ValidTarget(t) {
			return FormView{}, apperr.Field("mapping", "Unknown field "+t+".")
		}
	}
	var out FormView
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		var mapping []byte
		if in.Mapping != nil {
			mapping, _ = json.Marshal(in.Mapping)
		}
		enabled := pgtype.Bool{}
		if in.Enabled != nil {
			enabled = pgtype.Bool{Bool: *in.Enabled, Valid: true}
		}
		row, err := acquisitiondb.New(tx).UpdateMetaForm(ctx, acquisitiondb.UpdateMetaFormParams{OrganizationID: p.OrganizationID, ID: id,
			Enabled: enabled, Mapping: mapping, ExpectedVersion: in.ExpectedVersion})
		if errors.Is(err, pgx.ErrNoRows) {
			if _, gerr := acquisitiondb.New(tx).GetMetaForm(ctx, acquisitiondb.GetMetaFormParams{OrganizationID: p.OrganizationID, ID: id}); errors.Is(gerr, pgx.ErrNoRows) {
				return ErrFormNotFound
			}
			return apperr.VersionConflict
		}
		if err != nil {
			return err
		}
		out = formView(row)
		if _, err := events.Append(ctx, tx, events.Event{OrganizationID: p.OrganizationID, Type: "integration.form_updated", AggregateType: "meta_form",
			AggregateID: id, AggregateVersion: row.Version}); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{OrganizationID: p.OrganizationID, ActorType: audit.ActorUser, ActorID: p.UserID,
			Action: "integration.form_updated", ResourceType: "meta_form", ResourceID: id})
	})
	return out, err
}

// SyncForms refreshes every page's forms from Meta.
func (s *Service) SyncForms(ctx context.Context, p authorization.Principal) (Overview, error) {
	if err := p.Require(authorization.IntegrationManage); err != nil {
		return Overview{}, err
	}
	type pageToken struct {
		row   acquisitiondb.MetaPage
		token string
	}
	var pages []pageToken
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		rows, err := acquisitiondb.New(tx).ListMetaPages(ctx, p.OrganizationID)
		if err != nil {
			return err
		}
		for _, r := range rows {
			tok, err := s.Integrations.SecretTx(ctx, tx, p.OrganizationID, r.IntegrationID, pageTokenName(r.PageID))
			if errors.Is(err, integration.ErrNoSecret) {
				continue // disconnected
			}
			if err != nil {
				return err
			}
			pages = append(pages, pageToken{row: r, token: string(tok)})
		}
		return nil
	})
	if err != nil {
		return Overview{}, err
	}
	for _, pg := range pages {
		forms, err := s.Graph.Forms(ctx, pg.row.PageID, pg.token)
		if err != nil {
			if AuthError(err) {
				_ = database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
					return integration.MarkTx(ctx, tx, p.OrganizationID, pg.row.IntegrationID, "reauthorization_required", "Meta access was revoked or expired.")
				})
				return Overview{}, apperr.Conflict("Meta access for " + pg.row.Name + " has expired. Reconnect Meta and try again.")
			}
			return Overview{}, err
		}
		if err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
			return upsertForms(ctx, acquisitiondb.New(tx), p.OrganizationID, pg.row.ID, forms)
		}); err != nil {
			return Overview{}, err
		}
	}
	return s.Overview(ctx, p)
}

// Ingestion ------------------------------------------------------------------------

// ingestTx turns one Meta lead into a SalesFlow lead (idempotent on the
// leadgen ID, T003).
func (s *Service) ingestTx(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, page acquisitiondb.MetaPage, form acquisitiondb.MetaForm, l Lead) (lead.IngestResult, error) {
	fv := formView(form)
	labels := map[string]string{}
	for _, q := range fv.Questions {
		labels[q.Key] = q.Label
	}
	var fields []lead.IntakeField
	for _, a := range l.Fields {
		target, ok := fv.Mapping[a.Name]
		if !ok {
			target = lead.GuessTarget(a.Name)
		}
		fields = append(fields, lead.IntakeField{Key: a.Name, Label: labels[a.Name], Value: a.Value, Target: target})
	}
	source, channel := "meta_lead_ads", "Facebook"
	if l.Platform == "ig" || l.Platform == "instagram" {
		source, channel = "instagram_lead_ads", "Instagram"
	}
	attr := map[string]string{"provider": provider, "page_id": page.PageID, "page_name": page.Name, "form_id": form.FormID,
		"form_name": form.Name, "leadgen_id": l.ID}
	for k, v := range map[string]string{"ad_id": l.AdID, "ad_name": l.AdName, "adset_id": l.AdsetID, "campaign_id": l.CampaignID,
		"campaign_name": l.CampaignName, "platform": l.Platform} {
		if v != "" {
			attr[k] = v
		}
	}
	if !l.CreatedTime.IsZero() {
		attr["submitted_at"] = l.CreatedTime.UTC().Format(time.RFC3339)
	}
	res, err := s.Leads.IngestTx(ctx, tx, orgID, lead.IngestInput{Provider: provider, ExternalID: l.ID,
		Title: channel + " lead: " + form.Name, SourceType: source, Fields: fields, Attribution: attr})
	if err != nil || res.Duplicate {
		return res, err
	}
	q := acquisitiondb.New(tx)
	if err := q.MetaFormReceived(ctx, acquisitiondb.MetaFormReceivedParams{OrganizationID: orgID, ID: form.ID}); err != nil {
		return res, err
	}
	return res, q.TouchIntegrationSynced(ctx, acquisitiondb.TouchIntegrationSyncedParams{OrganizationID: orgID, ID: page.IntegrationID})
}
