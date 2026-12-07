// Package app composes services, HTTP modules and job workers. The api,
// worker and integration tests share it so they run the same wiring.
package app

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/Okemwag/rominopage/backend/internal/activity"
	"github.com/Okemwag/rominopage/backend/internal/authorization"
	"github.com/Okemwag/rominopage/backend/internal/company"
	"github.com/Okemwag/rominopage/backend/internal/contact"
	"github.com/Okemwag/rominopage/backend/internal/customfield"
	"github.com/Okemwag/rominopage/backend/internal/dataio"
	"github.com/Okemwag/rominopage/backend/internal/deal"
	"github.com/Okemwag/rominopage/backend/internal/identity"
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
	"github.com/Okemwag/rominopage/backend/internal/platform/security"
	"github.com/Okemwag/rominopage/backend/internal/tag"
	"github.com/Okemwag/rominopage/backend/internal/task"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
)

type Config struct {
	Hasher       security.Hasher
	SessionTTL   time.Duration
	CookieSecure bool
	WebBaseURL   string
}

type Services struct {
	Pool         *pgxpool.Pool
	Log          *slog.Logger
	Config       Config
	Identity     *identity.Service
	Organization *organization.Service
	Authz        *authorization.Service
	Contacts     *contact.Service
	Companies    *company.Service
	Activity     *activity.Service
	CustomFields *customfield.Service
	Pipelines    *pipeline.Service
	Deals        *deal.Service
	Leads        *lead.Service
	Tasks        *task.Service
	DataIO       *dataio.Service
}

func New(pool *pgxpool.Pool, inserter jobs.Inserter, log *slog.Logger, cfg Config) (*Services, error) {
	idSvc, err := identity.NewService(pool, cfg.Hasher, cfg.SessionTTL, inserter)
	if err != nil {
		return nil, err
	}
	contacts := contact.NewService(pool, inserter)
	deals := &deal.Service{Pool: pool}
	return &Services{
		Pool: pool, Log: log, Config: cfg,
		Identity:     idSvc,
		Organization: organization.NewService(pool, inserter, pipeline.Seeder{}, lead.Seeder{}),
		Authz:        authorization.NewService(pool),
		Contacts:     contacts,
		Companies:    &company.Service{Pool: pool},
		Activity:     &activity.Service{Pool: pool},
		CustomFields: &customfield.Service{Pool: pool},
		Pipelines:    &pipeline.Service{Pool: pool},
		Deals:        deals,
		Leads:        &lead.Service{Pool: pool, Contacts: contacts, Deals: deals},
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
