package meta

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"log/slog"
	"net/http"
	"time"

	"github.com/Okemwag/rominopage/backend/db/generated/acquisitiondb"
	"github.com/Okemwag/rominopage/backend/internal/integration"
	"github.com/Okemwag/rominopage/backend/internal/lead"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/jobs"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/riverqueue/river"
)

// Webhooks -------------------------------------------------------------------------

// WebhookProvider verifies Meta webhooks and routes leadgen changes to the
// organizations that connected the page.
type WebhookProvider struct {
	AppSecret   string
	VerifyToken string
}

func (WebhookProvider) Name() string { return "meta" }

// Challenge answers Meta's subscription handshake.
func (p WebhookProvider) Challenge(w http.ResponseWriter, r *http.Request) bool {
	q := r.URL.Query()
	if p.VerifyToken == "" || q.Get("hub.mode") != "subscribe" ||
		subtle.ConstantTimeCompare([]byte(q.Get("hub.verify_token")), []byte(p.VerifyToken)) != 1 {
		return false
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte(q.Get("hub.challenge")))
	return true
}

func (p WebhookProvider) Verify(r *http.Request, body []byte) error {
	if !VerifySignature(p.AppSecret, body, r.Header.Get("X-Hub-Signature-256")) {
		return errors.New("bad or missing X-Hub-Signature-256")
	}
	return nil
}

// flexID accepts IDs Meta sends as strings or numbers.
type flexID string

func (f *flexID) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) == nil {
		*f = flexID(s)
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(b, &n); err != nil {
		return err
	}
	*f = flexID(n.String())
	return nil
}

type webhookPayload struct {
	Object string `json:"object"`
	Entry  []struct {
		ID      flexID `json:"id"`
		Changes []struct {
			Field string `json:"field"`
			Value struct {
				LeadgenID flexID `json:"leadgen_id"`
				PageID    flexID `json:"page_id"`
				FormID    flexID `json:"form_id"`
			} `json:"value"`
		} `json:"changes"`
	} `json:"entry"`
}

// Process fans each leadgen change out to a tenant job per organization.
func (p WebhookProvider) Process(ctx context.Context, tx pgx.Tx, ins jobs.Inserter, _ uuid.UUID, payload []byte) error {
	var body webhookPayload
	if err := json.Unmarshal(payload, &body); err != nil {
		return river.JobCancel(fmt.Errorf("meta webhook: %w", err))
	}
	for _, e := range body.Entry {
		for _, c := range e.Changes {
			if c.Field != "leadgen" || c.Value.LeadgenID == "" {
				continue
			}
			page := string(c.Value.PageID)
			if page == "" {
				page = string(e.ID)
			}
			routes, err := integration.RouteOrgs(ctx, tx, provider, page)
			if err != nil {
				return err
			}
			for _, r := range routes {
				if _, err := ins.InsertTx(ctx, tx, LeadArgs{OrganizationID: r.OrganizationID, PageID: page,
					FormID: string(c.Value.FormID), LeadgenID: string(c.Value.LeadgenID)}, nil); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// Lead ingestion -------------------------------------------------------------------

// LeadArgs fetches one lead from Meta and creates it in one organization.
type LeadArgs struct {
	OrganizationID uuid.UUID `json:"organization_id"`
	PageID         string    `json:"page_id"`
	FormID         string    `json:"form_id"`
	LeadgenID      string    `json:"leadgen_id"`
}

func (LeadArgs) Kind() string { return "meta.lead" }
func (LeadArgs) InsertOpts() river.InsertOpts {
	// Unique by args: duplicate webhooks don't even queue twice (T003).
	return river.InsertOpts{Queue: jobs.QueueLeadIngestion, MaxAttempts: 15, UniqueOpts: river.UniqueOpts{ByArgs: true}}
}

type LeadWorker struct {
	river.WorkerDefaults[LeadArgs]
	Svc *Service
}

// pageContext loads what ingestion needs about a page inside a short
// transaction; HTTP calls to Meta happen outside any transaction.
type pageContext struct {
	page  acquisitiondb.MetaPage
	token string
}

func (s *Service) loadPage(ctx context.Context, orgID uuid.UUID, pageID string) (pageContext, bool, error) {
	var pc pageContext
	found := false
	err := database.InTenantTx(ctx, s.Pool, orgID, func(tx pgx.Tx) error {
		q := acquisitiondb.New(tx)
		page, err := q.MetaPageByPageID(ctx, acquisitiondb.MetaPageByPageIDParams{OrganizationID: orgID, PageID: pageID})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		in, err := q.GetIntegration(ctx, acquisitiondb.GetIntegrationParams{OrganizationID: orgID, ID: page.IntegrationID})
		if err != nil {
			return err
		}
		if in.Status == "disconnected" || in.Status == "suspended" {
			return nil
		}
		tok, err := s.Integrations.SecretTx(ctx, tx, orgID, page.IntegrationID, pageTokenName(pageID))
		if errors.Is(err, integration.ErrNoSecret) {
			return nil
		}
		if err != nil {
			return err
		}
		pc, found = pageContext{page: page, token: string(tok)}, true
		return nil
	})
	return pc, found, err
}

// handleGraphError turns auth failures into reauthorization_required (and
// stops retrying); anything else is retried by River.
func (s *Service) handleGraphError(ctx context.Context, orgID, integrationID uuid.UUID, err error) error {
	var ge *Error
	if errors.As(err, &ge) && ge.Code == 100 {
		// "Object does not exist": the lead or form was deleted on Meta's side.
		return river.JobCancel(err)
	}
	if !AuthError(err) {
		return err
	}
	if merr := database.InTenantTx(ctx, s.Pool, orgID, func(tx pgx.Tx) error {
		return integration.MarkTx(ctx, tx, orgID, integrationID, "reauthorization_required", "Meta access was revoked or expired.")
	}); merr != nil {
		return merr
	}
	return river.JobCancel(err)
}

func (w *LeadWorker) Work(ctx context.Context, job *river.Job[LeadArgs]) error {
	s, a := w.Svc, job.Args
	// Already ingested (a reconciliation got there first)?
	var done bool
	if err := database.InTenantTx(ctx, s.Pool, a.OrganizationID, func(tx pgx.Tx) error {
		_, err := acquisitiondb.New(tx).ExternalRef(ctx, acquisitiondb.ExternalRefParams{OrganizationID: a.OrganizationID, Provider: provider, ExternalID: a.LeadgenID})
		done = err == nil
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	}); err != nil || done {
		return err
	}
	pc, ok, err := s.loadPage(ctx, a.OrganizationID, a.PageID)
	if err != nil || !ok {
		return err
	}
	l, err := s.Graph.GetLead(ctx, a.LeadgenID, pc.token)
	if err != nil {
		return s.handleGraphError(ctx, a.OrganizationID, pc.page.IntegrationID, err)
	}
	formID := l.FormID
	if formID == "" {
		formID = a.FormID
	}
	form, ok, err := s.formFor(ctx, a.OrganizationID, pc, formID)
	if err != nil {
		return s.handleGraphError(ctx, a.OrganizationID, pc.page.IntegrationID, err)
	}
	if !ok || !form.Enabled {
		return nil // switched off in settings
	}
	err = database.InTenantTx(ctx, s.Pool, a.OrganizationID, func(tx pgx.Tx) error {
		_, err := s.ingestTx(ctx, tx, a.OrganizationID, pc.page, form, l)
		return err
	})
	if errors.Is(err, lead.ErrIngestRace) {
		return nil
	}
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return river.JobCancel(err) // retrying the same data can't succeed
	}
	return err
}

// formFor returns the stored form, fetching the page's forms from Meta when
// a lead arrives for a form created after connecting.
func (s *Service) formFor(ctx context.Context, orgID uuid.UUID, pc pageContext, formID string) (acquisitiondb.MetaForm, bool, error) {
	get := func() (acquisitiondb.MetaForm, bool, error) {
		var f acquisitiondb.MetaForm
		found := false
		err := database.InTenantTx(ctx, s.Pool, orgID, func(tx pgx.Tx) error {
			var err error
			f, err = acquisitiondb.New(tx).MetaFormByFormID(ctx, acquisitiondb.MetaFormByFormIDParams{OrganizationID: orgID, FormID: formID})
			found = err == nil
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return err
		})
		return f, found, err
	}
	f, found, err := get()
	if err != nil || found {
		return f, found, err
	}
	forms, err := s.Graph.Forms(ctx, pc.page.PageID, pc.token)
	if err != nil {
		return f, false, err
	}
	if err := database.InTenantTx(ctx, s.Pool, orgID, func(tx pgx.Tx) error {
		return upsertForms(ctx, acquisitiondb.New(tx), orgID, pc.page.ID, forms)
	}); err != nil {
		return f, false, err
	}
	return get()
}

// Reconciliation (T011) ----------------------------------------------------------------

// ReconcileAllArgs is the periodic sweep: it queues one job per connected
// organization.
type ReconcileAllArgs struct{}

func (ReconcileAllArgs) Kind() string { return "meta.reconcile_all" }
func (ReconcileAllArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueReconciliation, MaxAttempts: 3}
}

type ReconcileAllWorker struct {
	river.WorkerDefaults[ReconcileAllArgs]
	Svc  *Service
	Jobs jobs.Inserter
}

func (w *ReconcileAllWorker) Work(ctx context.Context, _ *river.Job[ReconcileAllArgs]) error {
	tx, err := w.Svc.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	routes, err := integration.RoutesFor(ctx, tx, provider)
	if err != nil {
		return err
	}
	seen := map[uuid.UUID]bool{}
	for _, r := range routes {
		if seen[r.OrganizationID] {
			continue
		}
		seen[r.OrganizationID] = true
		if _, err := w.Jobs.InsertTx(ctx, tx, ReconcileArgs{OrganizationID: r.OrganizationID}, nil); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// ReconcileArgs pulls each enabled form's recent leads for one organization
// and ingests any the webhooks missed.
type ReconcileArgs struct {
	OrganizationID uuid.UUID `json:"organization_id"`
}

func (ReconcileArgs) Kind() string { return "meta.reconcile" }
func (ReconcileArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueReconciliation, MaxAttempts: 5,
		UniqueOpts: river.UniqueOpts{ByArgs: true, ByPeriod: 10 * time.Minute}}
}

type ReconcileWorker struct {
	river.WorkerDefaults[ReconcileArgs]
	Svc *Service
}

// overlap re-reads a window before the last sync so leads that Meta
// timestamps slightly late aren't skipped; refs make re-reads harmless.
const overlap = time.Hour

// reconcilePages caps one run at 5,000 leads per form.
const reconcilePages = 50

// Timeout: an organization with many forms makes many Graph calls.
func (w *ReconcileWorker) Timeout(*river.Job[ReconcileArgs]) time.Duration { return 10 * time.Minute }

func (w *ReconcileWorker) Work(ctx context.Context, job *river.Job[ReconcileArgs]) error {
	_, err := w.Svc.Reconcile(ctx, job.Args.OrganizationID)
	return err
}

// Reconcile ingests leads the webhooks missed and returns how many it created.
func (s *Service) Reconcile(ctx context.Context, orgID uuid.UUID) (int, error) {
	var pages []acquisitiondb.MetaPage
	var forms []acquisitiondb.MetaForm
	if err := database.InTenantTx(ctx, s.Pool, orgID, func(tx pgx.Tx) error {
		q := acquisitiondb.New(tx)
		var err error
		if pages, err = q.ListMetaPages(ctx, orgID); err != nil {
			return err
		}
		forms, err = q.ListMetaForms(ctx, orgID)
		return err
	}); err != nil {
		return 0, err
	}
	created := 0
	for _, page := range pages {
		pc, ok, err := s.loadPage(ctx, orgID, page.PageID)
		if err != nil {
			return created, err
		}
		if !ok {
			continue
		}
		for _, form := range forms {
			if form.PageRowID != page.ID || !form.Enabled {
				continue
			}
			started := time.Now()
			since := started.Add(-24 * time.Hour)
			if form.LastReconciledAt.Valid {
				since = form.LastReconciledAt.Time.Add(-overlap)
			}
			leads, complete, err := s.Graph.FormLeads(ctx, form.FormID, pc.token, since, reconcilePages)
			if err != nil {
				return created, s.handleGraphError(ctx, orgID, page.IntegrationID, err)
			}
			for _, l := range leads {
				err := database.InTenantTx(ctx, s.Pool, orgID, func(tx pgx.Tx) error {
					res, err := s.ingestTx(ctx, tx, orgID, pc.page, form, l)
					if err == nil && !res.Duplicate {
						created++
					}
					return err
				})
				var ae *apperr.Error
				switch {
				case err == nil, errors.Is(err, lead.ErrIngestRace):
				case errors.As(err, &ae):
					// This lead can never be ingested as sent; skip it so it
					// doesn't block every later form on each run.
					slog.WarnContext(ctx, "meta reconcile: lead skipped", "organization_id", orgID, "form_id", form.FormID, "leadgen_id", l.ID, "error", err.Error())
				default:
					return created, err
				}
			}
			if !complete {
				// More leads than one run reads: keep the watermark so the
				// next run starts from the same point (refs skip repeats).
				slog.WarnContext(ctx, "meta reconcile: window not fully read", "organization_id", orgID, "form_id", form.FormID)
				continue
			}
			if err := database.InTenantTx(ctx, s.Pool, orgID, func(tx pgx.Tx) error {
				return acquisitiondb.New(tx).MetaFormReconciled(ctx, acquisitiondb.MetaFormReconciledParams{OrganizationID: orgID, ID: form.ID,
					LastReconciledAt: pgtype.Timestamptz{Time: started, Valid: true}})
			}); err != nil {
				return created, err
			}
		}
	}
	return created, nil
}
