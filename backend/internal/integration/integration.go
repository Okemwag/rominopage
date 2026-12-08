// Package integration owns the integration registry, encrypted credentials
// and the webhook inbox (E12; SPEC §10; ADR 0007).
package integration

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/Okemwag/rominopage/backend/db/generated/acquisitiondb"
	"github.com/Okemwag/rominopage/backend/db/generated/inboxdb"
	"github.com/Okemwag/rominopage/backend/internal/audit"
	"github.com/Okemwag/rominopage/backend/internal/authorization"
	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/events"
	"github.com/Okemwag/rominopage/backend/internal/platform/http/kit"
	"github.com/Okemwag/rominopage/backend/internal/platform/ids"
	"github.com/Okemwag/rominopage/backend/internal/platform/secrets"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Providers.
const (
	ProviderMetaLeadAds = "meta_lead_ads"
	ProviderWhatsApp    = "whatsapp"
)

var ErrNotFound = apperr.NotFound("Integration not found.")

// Integration is a connected provider account. Secrets are never included.
type Integration struct {
	ID                uuid.UUID  `json:"id"`
	Provider          string     `json:"provider"`
	Status            string     `json:"status"`
	DisplayName       string     `json:"display_name"`
	ExternalAccountID *string    `json:"external_account_id"`
	ConnectedByName   *string    `json:"connected_by_name"`
	LastError         *string    `json:"last_error"`
	LastSyncedAt      *time.Time `json:"last_synced_at"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

type Service struct {
	Pool  *pgxpool.Pool
	Vault *secrets.Vault
}

func (s *Service) List(ctx context.Context, p authorization.Principal) ([]Integration, error) {
	if err := p.Require(authorization.IntegrationManage); err != nil {
		return nil, err
	}
	var out []Integration
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		rows, err := acquisitiondb.New(tx).ListIntegrations(ctx, p.OrganizationID)
		for _, r := range rows {
			out = append(out, Integration{ID: r.ID, Provider: r.Provider, Status: r.Status, DisplayName: r.DisplayName,
				ExternalAccountID: textPtr(r.ExternalAccountID), ConnectedByName: textPtr(r.ConnectedByName), LastError: textPtr(r.LastError),
				LastSyncedAt: timePtr(r.LastSyncedAt), CreatedAt: r.CreatedAt.Time, UpdatedAt: r.UpdatedAt.Time})
		}
		return err
	})
	return out, err
}

// Disconnect stops ingestion: credentials are deleted, routing removed and
// the integration kept (status disconnected) for history.
func (s *Service) Disconnect(ctx context.Context, p authorization.Principal, id uuid.UUID) error {
	if err := p.Require(authorization.IntegrationManage); err != nil {
		return err
	}
	return database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		q := acquisitiondb.New(tx)
		cur, err := q.GetIntegration(ctx, acquisitiondb.GetIntegrationParams{OrganizationID: p.OrganizationID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if err := q.DeleteCredentials(ctx, acquisitiondb.DeleteCredentialsParams{OrganizationID: p.OrganizationID, IntegrationID: id}); err != nil {
			return err
		}
		if err := q.DeleteRoutesFor(ctx, acquisitiondb.DeleteRoutesForParams{OrganizationID: p.OrganizationID, Provider: cur.Provider, TargetID: id}); err != nil {
			return err
		}
		if cur.Provider == ProviderWhatsApp {
			if err := inboxdb.New(tx).DeactivateNumbers(ctx, inboxdb.DeactivateNumbersParams{OrganizationID: p.OrganizationID, IntegrationID: id}); err != nil {
				return err
			}
		}
		row, err := q.SetIntegrationStatus(ctx, acquisitiondb.SetIntegrationStatusParams{OrganizationID: p.OrganizationID, ID: id, Status: "disconnected"})
		if err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Entry{OrganizationID: p.OrganizationID, ActorType: audit.ActorUser, ActorID: p.UserID,
			Action: "integration.disconnected", ResourceType: "integration", ResourceID: id}); err != nil {
			return err
		}
		_, err = events.Append(ctx, tx, events.Event{OrganizationID: p.OrganizationID, Type: "integration.disconnected",
			AggregateType: "integration", AggregateID: id, AggregateVersion: row.Version})
		return err
	})
}

// Credentials ----------------------------------------------------------------

func aad(orgID, integrationID uuid.UUID, name string) []byte {
	return []byte(orgID.String() + "|" + integrationID.String() + "|" + name)
}

// PutSecretTx stores a secret sealed to its row.
func (s *Service) PutSecretTx(ctx context.Context, tx pgx.Tx, orgID, integrationID uuid.UUID, name string, value []byte, expires *time.Time) error {
	sealed, err := s.Vault.Seal(value, aad(orgID, integrationID, name))
	if err != nil {
		return err
	}
	exp := pgtype.Timestamptz{}
	if expires != nil {
		exp = pgtype.Timestamptz{Time: *expires, Valid: true}
	}
	return acquisitiondb.New(tx).UpsertCredential(ctx, acquisitiondb.UpsertCredentialParams{OrganizationID: orgID, IntegrationID: integrationID,
		Name: name, KeyID: sealed.KeyID, WrappedKey: sealed.WrappedKey, Ciphertext: sealed.Ciphertext, ExpiresAt: exp})
}

// ErrNoSecret: the integration has no such credential (disconnected).
var ErrNoSecret = errors.New("integration: credential not found")

// SecretTx decrypts a secret. Only workers and OAuth callbacks call this;
// secrets never leave the server.
func (s *Service) SecretTx(ctx context.Context, tx pgx.Tx, orgID, integrationID uuid.UUID, name string) ([]byte, error) {
	row, err := acquisitiondb.New(tx).GetCredential(ctx, acquisitiondb.GetCredentialParams{OrganizationID: orgID, IntegrationID: integrationID, Name: name})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNoSecret
	}
	if err != nil {
		return nil, err
	}
	return s.Vault.Open(secrets.Sealed{KeyID: row.KeyID, WrappedKey: row.WrappedKey, Ciphertext: row.Ciphertext}, aad(orgID, integrationID, name))
}

// MarkTx moves an integration to a problem state (degraded or
// reauthorization_required) and tells the people who manage integrations.
func MarkTx(ctx context.Context, tx pgx.Tx, orgID, integrationID uuid.UUID, status, reason string) error {
	q := acquisitiondb.New(tx)
	cur, err := q.GetIntegration(ctx, acquisitiondb.GetIntegrationParams{OrganizationID: orgID, ID: integrationID})
	if err != nil || cur.Status == status || cur.Status == "disconnected" {
		return err
	}
	row, err := q.SetIntegrationStatus(ctx, acquisitiondb.SetIntegrationStatusParams{OrganizationID: orgID, ID: integrationID, Status: status,
		LastError: pgtype.Text{String: reason, Valid: reason != ""}})
	if err != nil {
		return err
	}
	if _, err := events.Append(ctx, tx, events.Event{OrganizationID: orgID, Type: "integration.status_changed", AggregateType: "integration",
		AggregateID: integrationID, AggregateVersion: row.Version, Data: []byte(fmt.Sprintf(`{"status":%q}`, status))}); err != nil {
		return err
	}
	admins, err := q.MembersWithPermission(ctx, acquisitiondb.MembersWithPermissionParams{OrganizationID: orgID, PermissionCode: authorization.IntegrationManage})
	if err != nil {
		return err
	}
	title := cur.DisplayName + " needs attention"
	body := "Leads may not arrive until this is fixed. " + reason
	if status == "reauthorization_required" {
		body = "Reconnect it in Settings → Integrations so new leads keep arriving."
	}
	for _, m := range admins {
		if err := q.Notify(ctx, acquisitiondb.NotifyParams{ID: ids.New(), OrganizationID: orgID, RecipientMembershipID: m,
			NotificationType: "integration.attention", Title: title, Body: body,
			EntityType: pgtype.Text{String: "integration", Valid: true}, EntityID: uuid.NullUUID{UUID: integrationID, Valid: true},
			DedupeKey: pgtype.Text{String: fmt.Sprintf("integration:%s:%s:%d:%s", integrationID, status, row.Version, m), Valid: true}}); err != nil {
			return err
		}
	}
	return nil
}

func textPtr(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	return &t.String
}

func timePtr(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	return &t.Time
}

// Handler ---------------------------------------------------------------------

type Handler struct {
	Svc      *Service
	WriteErr kit.ErrorWriter
}

func (h *Handler) TenantRoutes(r chi.Router) {
	r.Get("/integrations", h.list)
	r.Post("/integrations/{integration_id}/disconnect", h.disconnect)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	items, err := h.Svc.List(r.Context(), kit.Principal(r))
	if items == nil {
		items = []Integration{}
	}
	kit.List(w, r, h.WriteErr, items, "", len(items), err)
}

func (h *Handler) disconnect(w http.ResponseWriter, r *http.Request) {
	id, ok := kit.PathID(w, r, "integration_id", ErrNotFound, h.WriteErr)
	if !ok {
		return
	}
	if err := h.Svc.Disconnect(r.Context(), kit.Principal(r), id); err != nil {
		h.WriteErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Route is one organization that connected an external account.
type Route struct {
	OrganizationID uuid.UUID
	TargetID       uuid.UUID
	ExternalID     string
}

// RouteOrgs finds the organizations an external account (a Facebook page, a
// form key) belongs to, across tenants, through the definer function
// (ADR 0007 §5). tx carries no tenant.
func RouteOrgs(ctx context.Context, tx pgx.Tx, provider, externalID string) ([]Route, error) {
	rows, err := tx.Query(ctx, "SELECT organization_id, target_id FROM integration_route_orgs($1, $2)", provider, externalID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Route, error) {
		rt := Route{ExternalID: externalID}
		return rt, r.Scan(&rt.OrganizationID, &rt.TargetID)
	})
}

// RoutesFor lists every route of a provider (periodic reconciliation).
func RoutesFor(ctx context.Context, tx pgx.Tx, provider string) ([]Route, error) {
	rows, err := tx.Query(ctx, "SELECT organization_id, external_id FROM integration_routes_for($1)", provider)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Route, error) {
		var rt Route
		return rt, r.Scan(&rt.OrganizationID, &rt.ExternalID)
	})
}
