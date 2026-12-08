// Package app composes services, HTTP modules and job workers. The api,
// worker and integration tests share it so they run the same wiring.
package app

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/Okemwag/rominopage/backend/internal/activity"
	"github.com/Okemwag/rominopage/backend/internal/assignment"
	"github.com/Okemwag/rominopage/backend/internal/authorization"
	"github.com/Okemwag/rominopage/backend/internal/company"
	"github.com/Okemwag/rominopage/backend/internal/contact"
	"github.com/Okemwag/rominopage/backend/internal/conversation"
	"github.com/Okemwag/rominopage/backend/internal/customfield"
	"github.com/Okemwag/rominopage/backend/internal/dataio"
	"github.com/Okemwag/rominopage/backend/internal/deal"
	"github.com/Okemwag/rominopage/backend/internal/identity"
	"github.com/Okemwag/rominopage/backend/internal/integration"
	"github.com/Okemwag/rominopage/backend/internal/integration/meta"
	"github.com/Okemwag/rominopage/backend/internal/integration/whatsapp"
	"github.com/Okemwag/rominopage/backend/internal/lead"
	"github.com/Okemwag/rominopage/backend/internal/notification"
	"github.com/Okemwag/rominopage/backend/internal/organization"
	"github.com/Okemwag/rominopage/backend/internal/pipeline"
	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/Okemwag/rominopage/backend/internal/platform/events"
	httpapi "github.com/Okemwag/rominopage/backend/internal/platform/http"
	"github.com/Okemwag/rominopage/backend/internal/platform/idempotency"
	"github.com/Okemwag/rominopage/backend/internal/platform/jobs"
	"github.com/Okemwag/rominopage/backend/internal/platform/mail"
	"github.com/Okemwag/rominopage/backend/internal/platform/secrets"
	"github.com/Okemwag/rominopage/backend/internal/platform/security"
	"github.com/Okemwag/rominopage/backend/internal/platform/storage"
	"github.com/Okemwag/rominopage/backend/internal/realtime"
	"github.com/Okemwag/rominopage/backend/internal/tag"
	"github.com/Okemwag/rominopage/backend/internal/task"
	"github.com/Okemwag/rominopage/backend/internal/webform"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
)

type Config struct {
	Hasher       security.Hasher
	SessionTTL   time.Duration
	CookieSecure bool
	WebBaseURL   string
	// Integrations (ADR 0007); all optional outside production.
	CredentialsKey  string
	MetaAppID       string
	MetaAppSecret   string
	MetaVerifyToken string
	// MetaWhatsAppConfigID enables WhatsApp Embedded Signup.
	MetaWhatsAppConfigID string
	// Store holds message media; nil uses memory (tests only).
	Store storage.Store
}

type Services struct {
	Pool          *pgxpool.Pool
	Log           *slog.Logger
	Config        Config
	Identity      *identity.Service
	Organization  *organization.Service
	Authz         *authorization.Service
	Contacts      *contact.Service
	Companies     *company.Service
	Activity      *activity.Service
	CustomFields  *customfield.Service
	Pipelines     *pipeline.Service
	Deals         *deal.Service
	Leads         *lead.Service
	Tasks         *task.Service
	DataIO        *dataio.Service
	Assignment    *assignment.Service
	Integrations  *integration.Service
	Meta          *meta.Service
	WebForms      *webform.Service
	Conversations *conversation.Service
	WhatsApp      *whatsapp.Service
	// Hub fans stream events out to SSE clients; the API runs it.
	Hub      *realtime.Hub
	Jobs     jobs.Inserter
	webhooks []integration.Provider
}

func New(pool *pgxpool.Pool, inserter jobs.Inserter, log *slog.Logger, cfg Config) (*Services, error) {
	idSvc, err := identity.NewService(pool, cfg.Hasher, cfg.SessionTTL, inserter)
	if err != nil {
		return nil, err
	}
	contacts := contact.NewService(pool, inserter)
	deals := &deal.Service{Pool: pool}
	vault, err := secrets.New(cfg.CredentialsKey)
	if err != nil {
		return nil, err
	}
	if vault.Development {
		log.Warn("CREDENTIALS_KEY not set: integration secrets use the public development key")
	}
	authz := authorization.NewService(pool)
	leads := &lead.Service{Pool: pool, Contacts: contacts, Deals: deals, Jobs: inserter}
	integrations := &integration.Service{Pool: pool, Vault: vault}
	metaSvc := &meta.Service{Pool: pool, Graph: meta.NewGraph(cfg.MetaAppID, cfg.MetaAppSecret), Integrations: integrations,
		Authz: authz, Leads: leads, WebBaseURL: cfg.WebBaseURL}
	store := cfg.Store
	if store == nil {
		store = storage.NewMemory()
	}
	wa := &whatsapp.Service{Pool: pool, Client: whatsapp.NewClient(cfg.MetaAppID, cfg.MetaAppSecret), Integrations: integrations,
		ConfigID: cfg.MetaWhatsAppConfigID}
	conversations := &conversation.Service{Pool: pool, Leads: leads, Contacts: contacts, Jobs: inserter, Store: store, Channel: wa,
		Inbound: whatsapp.InboundSource{Pool: pool}}
	// Erasing a contact also scrubs their WhatsApp messages.
	contacts.OnErase(conversations.EraseContactTx)
	return &Services{
		WhatsApp:      wa,
		Conversations: conversations,
		Hub:           &realtime.Hub{Pool: pool, Log: log},
		Jobs:          inserter,
		Assignment:    &assignment.Service{Pool: pool},
		Integrations:  integrations,
		Meta:          metaSvc,
		WebForms:      &webform.Service{Pool: pool, Leads: leads, Vault: vault, WebBaseURL: cfg.WebBaseURL},
		webhooks: []integration.Provider{
			meta.WebhookProvider{AppSecret: cfg.MetaAppSecret, VerifyToken: cfg.MetaVerifyToken},
			whatsapp.WebhookProvider{AppSecret: cfg.MetaAppSecret, VerifyToken: cfg.MetaVerifyToken},
		},
		Pool: pool, Log: log, Config: cfg,
		Identity:     idSvc,
		Organization: organization.NewService(pool, inserter, pipeline.Seeder{}, lead.Seeder{}),
		Authz:        authz,
		Contacts:     contacts,
		Companies:    &company.Service{Pool: pool},
		Activity:     &activity.Service{Pool: pool},
		CustomFields: &customfield.Service{Pool: pool},
		Pipelines:    &pipeline.Service{Pool: pool},
		Deals:        deals,
		Leads:        leads,
		Tasks:        &task.Service{Pool: pool, Jobs: inserter},
		DataIO:       &dataio.Service{Pool: pool, Jobs: inserter},
	}, nil
}

// RouterOptions fills the auth and module parts of the router options.
func (s *Services) RouterOptions(base httpapi.Options) httpapi.Options {
	writeErr := apperr.Writer{Log: s.Log}.Write
	idHandler := identity.NewHandler(s.Identity, identity.CookieConfig{Secure: s.Config.CookieSecure, TTL: s.Config.SessionTTL}, writeErr)
	base.SessionCookie = identity.SessionCookieName
	base.Authenticate = idHandler.Authenticate
	base.RequireAuth = identity.RequireAuth
	base.RequireMembership = authorization.RequireMembership(s.Authz, s.Log)
	base.TenantMiddleware = []func(http.Handler) http.Handler{idempotency.Middleware(s.Pool, s.Log)}
	base.Modules = []httpapi.Module{
		idHandler,
		organization.NewHandler(s.Organization, writeErr),
		&organization.AuditHandler{Pool: s.Pool, WriteErr: writeErr},
		authorization.NewHandler(s.Authz, writeErr),
		&contact.Handler{Svc: s.Contacts, WriteErr: writeErr},
		&company.Handler{Svc: s.Companies, WriteErr: writeErr},
		&activity.Handler{Svc: s.Activity, WriteErr: writeErr},
		&customfield.Handler{Svc: s.CustomFields, WriteErr: writeErr},
		&tag.Handler{Pool: s.Pool, WriteErr: writeErr},
		&pipeline.Handler{Svc: s.Pipelines, WriteErr: writeErr},
		&deal.Handler{Svc: s.Deals, WriteErr: writeErr},
		&lead.Handler{Svc: s.Leads, WriteErr: writeErr},
		&task.Handler{Svc: s.Tasks, WriteErr: writeErr},
		&notification.Handler{Pool: s.Pool, WriteErr: writeErr},
		&dataio.Handler{Svc: s.DataIO, WriteErr: writeErr},
		&assignment.Handler{Svc: s.Assignment, WriteErr: writeErr},
		&integration.Handler{Svc: s.Integrations, WriteErr: writeErr},
		&meta.Handler{Svc: s.Meta, Log: s.Log, WriteErr: writeErr},
		&integration.WebhookHandler{Pool: s.Pool, Jobs: s.Jobs, Log: s.Log, Providers: s.webhooks},
		webform.NewHandler(s.WebForms, writeErr, base.TrustProxyHeaders),
		&whatsapp.Handler{Svc: s.WhatsApp, WriteErr: writeErr},
		&conversation.Handler{Svc: s.Conversations, WriteErr: writeErr},
		&realtime.Handler{Pool: s.Pool, Hub: s.Hub, Authz: s.Authz, Sessions: s.Identity, Log: s.Log},
	}
	return base
}

// RegisterWorkers adds every job worker. Consumers of outbox events are
// registered on the delivery worker.
func (s *Services) RegisterWorkers(workers *river.Workers, mailer mail.Sender, consumers ...events.Consumer) error {
	deliver, err := events.NewDeliverWorker(s.Pool, consumers...)
	if err != nil {
		return err
	}
	for _, add := range []func() error{
		func() error { return river.AddWorkerSafely(workers, &jobs.ProbeWorker{Log: s.Log}) },
		func() error { return river.AddWorkerSafely(workers, deliver) },
		func() error {
			return river.AddWorkerSafely(workers, &identity.DeliverTokenWorker{Pool: s.Pool, Mailer: mailer, WebBaseURL: s.Config.WebBaseURL})
		},
		func() error {
			return river.AddWorkerSafely(workers, &organization.DeliverInvitationWorker{Pool: s.Pool, Mailer: mailer, WebBaseURL: s.Config.WebBaseURL})
		},
		func() error {
			return river.AddWorkerSafely(workers, &contact.DeliverCodeWorker{Pool: s.Pool, Mailer: mailer})
		},
		func() error {
			return river.AddWorkerSafely(workers, &task.ReminderWorker{Pool: s.Pool, Mailer: mailer, WebBaseURL: s.Config.WebBaseURL})
		},
		func() error {
			return river.AddWorkerSafely(workers, &dataio.ImportWorker{Pool: s.Pool, Authz: s.Authz, Contacts: s.Contacts, Leads: s.Leads})
		},
		func() error { return river.AddWorkerSafely(workers, &assignment.SLAWorker{Pool: s.Pool, Jobs: s.Jobs}) },
		func() error {
			return river.AddWorkerSafely(workers, &integration.WebhookWorker{Pool: s.Pool, Jobs: s.Jobs, Providers: s.webhooks})
		},
		func() error { return river.AddWorkerSafely(workers, &meta.LeadWorker{Svc: s.Meta}) },
		func() error {
			return river.AddWorkerSafely(workers, &meta.ReconcileAllWorker{Svc: s.Meta, Jobs: s.Jobs})
		},
		func() error { return river.AddWorkerSafely(workers, &meta.ReconcileWorker{Svc: s.Meta}) },
		func() error {
			return river.AddWorkerSafely(workers, &conversation.InboundWorker{Svc: s.Conversations, Log: s.Log})
		},
		func() error { return river.AddWorkerSafely(workers, &conversation.SendWorker{Svc: s.Conversations}) },
		func() error { return river.AddWorkerSafely(workers, &conversation.MediaWorker{Svc: s.Conversations}) },
		func() error { return river.AddWorkerSafely(workers, &conversation.WakeWorker{Svc: s.Conversations}) },
		func() error {
			return river.AddWorkerSafely(workers, &conversation.DeleteMediaWorker{Svc: s.Conversations})
		},
		func() error {
			return river.AddWorkerSafely(workers, &whatsapp.SyncAllWorker{Svc: s.WhatsApp, Jobs: s.Jobs})
		},
		func() error { return river.AddWorkerSafely(workers, &whatsapp.SyncWorker{Svc: s.WhatsApp}) },
		func() error { return river.AddWorkerSafely(workers, &realtime.PurgeWorker{Pool: s.Pool}) },
		func() error {
			return river.AddWorkerSafely(workers, &dataio.ExportWorker{Pool: s.Pool, Authz: s.Authz, Contacts: s.Contacts, Leads: s.Leads, Deals: s.Deals})
		},
	} {
		if err := add(); err != nil {
			return err
		}
	}
	return nil
}

// Mailer returns Resend when a key is configured, else the log sender
// (development only; config refuses production without a key).
func Mailer(apiKey, from string, log *slog.Logger) mail.Sender {
	if apiKey == "" {
		return mail.LogSender{Log: log}
	}
	return mail.NewResend(apiKey, from)
}

// PeriodicJobs are scheduled by the worker's River leader.
func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		// Meta reconciliation (T011): catch leads whose webhooks never arrived.
		river.NewPeriodicJob(river.PeriodicInterval(15*time.Minute), func() (river.JobArgs, *river.InsertOpts) {
			return meta.ReconcileAllArgs{}, nil
		}, nil),
		// Template approvals and rejections, in case a status webhook was missed.
		river.NewPeriodicJob(river.PeriodicInterval(time.Hour), func() (river.JobArgs, *river.InsertOpts) {
			return whatsapp.SyncAllArgs{}, nil
		}, nil),
		// Retention: stream events (reconnect replay only, ADR 0008 §9) and
		// provider data past its use (migration 00014).
		river.NewPeriodicJob(river.PeriodicInterval(time.Hour), func() (river.JobArgs, *river.InsertOpts) {
			return realtime.PurgeArgs{}, nil
		}, nil),
	}
}
