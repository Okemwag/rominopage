package integration

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Okemwag/rominopage/backend/internal/platform/validation"
	"io"
	"log/slog"
	"net/http"

	"github.com/Okemwag/rominopage/backend/db/generated/acquisitiondb"
	"github.com/Okemwag/rominopage/backend/internal/platform/http/respond"
	"github.com/Okemwag/rominopage/backend/internal/platform/ids"
	"github.com/Okemwag/rominopage/backend/internal/platform/jobs"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
)

// maxWebhookBody bounds what is read before verification.
const maxWebhookBody = 1 << 20

// Provider verifies and interprets one provider's webhooks.
type Provider interface {
	// Name is the {provider} path segment, e.g. "meta".
	Name() string
	// Challenge answers a subscription handshake (GET). ok=false means 404.
	Challenge(w http.ResponseWriter, r *http.Request) (ok bool)
	// Verify checks the signature over the raw body (constant time).
	Verify(r *http.Request, body []byte) error
	// Process runs in a worker, outside any tenant, inside tx: it routes the
	// payload to organizations by enqueueing tenant jobs through ins. Jobs
	// refer to the stored webhook by inboxID rather than copying personal
	// data into their arguments.
	Process(ctx context.Context, tx pgx.Tx, ins jobs.Inserter, inboxID uuid.UUID, payload []byte) error
}

// WebhookHandler implements SPEC §10: limit, verify, persist, deduplicate,
// enqueue, then acknowledge. Nothing slow happens before the 200.
type WebhookHandler struct {
	Pool      *pgxpool.Pool
	Jobs      jobs.Inserter
	Log       *slog.Logger
	Providers []Provider
}

func (h *WebhookHandler) provider(r *http.Request) Provider {
	name := chi.URLParam(r, "provider")
	for _, p := range h.Providers {
		if p.Name() == name {
			return p
		}
	}
	return nil
}

func (h *WebhookHandler) ExternalRoutes(r chi.Router) {
	r.Get("/webhooks/{provider}", h.challenge)
	r.Post("/webhooks/{provider}", h.receive)
}

func (h *WebhookHandler) challenge(w http.ResponseWriter, r *http.Request) {
	p := h.provider(r)
	if p == nil || !p.Challenge(w, r) {
		respond.Error(w, r, http.StatusNotFound, respond.CodeNotFound, "Not found.")
	}
}

func (h *WebhookHandler) receive(w http.ResponseWriter, r *http.Request) {
	p := h.provider(r)
	if p == nil {
		respond.Error(w, r, http.StatusNotFound, respond.CodeNotFound, "Not found.")
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxWebhookBody+1))
	if err != nil || len(body) > maxWebhookBody {
		respond.Error(w, r, http.StatusRequestEntityTooLarge, respond.CodePayloadTooLarge, "The request body is too large.")
		return
	}
	if err := p.Verify(r, body); err != nil {
		// Never persisted: unverified payloads are untrusted input.
		h.Log.WarnContext(r.Context(), "webhook rejected", "provider", p.Name(), "reason", err.Error())
		respond.Error(w, r, http.StatusUnauthorized, respond.CodeUnauthenticated, "Invalid signature.")
		return
	}
	if !json.Valid(body) {
		respond.Error(w, r, http.StatusBadRequest, respond.CodeValidation, "Body must be JSON.")
		return
	}
	sum := sha256.Sum256(body)
	inserted, err := h.persist(r.Context(), p.Name(), hex.EncodeToString(sum[:]), body)
	if err != nil {
		// 5xx makes the provider retry; nothing was acknowledged.
		h.Log.ErrorContext(r.Context(), "webhook persist", "provider", p.Name(), "error", err)
		respond.Error(w, r, http.StatusInternalServerError, respond.CodeInternal, "An internal error occurred.")
		return
	}
	if !inserted {
		h.Log.InfoContext(r.Context(), "webhook duplicate", "provider", p.Name())
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("EVENT_RECEIVED"))
}

// persist stores the payload and its processing job in one transaction, so
// an acknowledged webhook always gets processed. Duplicates (same body) are
// stored once.
func (h *WebhookHandler) persist(ctx context.Context, provider, dedupe string, body []byte) (bool, error) {
	tx, err := h.Pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	id, err := acquisitiondb.New(tx).InsertWebhook(ctx, acquisitiondb.InsertWebhookParams{ID: ids.New(), Provider: provider, DedupeKey: dedupe, Payload: body})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if _, err := h.Jobs.InsertTx(ctx, tx, WebhookArgs{InboxID: id, Provider: provider}, nil); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

// WebhookArgs processes one stored webhook.
type WebhookArgs struct {
	InboxID  uuid.UUID `json:"inbox_id"`
	Provider string    `json:"provider"`
}

func (WebhookArgs) Kind() string { return "webhook.process" }
func (WebhookArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueWebhooks, MaxAttempts: 12}
}

type WebhookWorker struct {
	river.WorkerDefaults[WebhookArgs]
	Pool      *pgxpool.Pool
	Jobs      jobs.Inserter
	Providers []Provider
}

func (w *WebhookWorker) Work(ctx context.Context, job *river.Job[WebhookArgs]) error {
	var p Provider
	for _, candidate := range w.Providers {
		if candidate.Name() == job.Args.Provider {
			p = candidate
		}
	}
	if p == nil {
		return river.JobCancel(fmt.Errorf("unknown webhook provider %q", job.Args.Provider))
	}
	err := w.process(ctx, p, job.Args.InboxID)
	if err == nil {
		return nil
	}
	status := "received"
	var cancel *river.JobCancelError
	if job.Attempt >= job.MaxAttempts || errors.As(err, &cancel) {
		status = "failed" // no retry is coming
	}
	if ferr := finish(ctx, w.Pool, job.Args.InboxID, status, err.Error()); ferr != nil {
		return errors.Join(err, ferr)
	}
	return err
}

func (w *WebhookWorker) process(ctx context.Context, p Provider, id uuid.UUID) error {
	tx, err := w.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := acquisitiondb.New(tx)
	row, err := q.GetWebhook(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return river.JobCancel(fmt.Errorf("webhook %s not found", id))
	}
	if err != nil {
		return err
	}
	if row.Status == "processed" || row.Status == "ignored" {
		return nil
	}
	if err := p.Process(ctx, tx, w.Jobs, id, row.Payload); err != nil {
		return err
	}
	if err := q.FinishWebhook(ctx, acquisitiondb.FinishWebhookParams{ID: id, Status: "processed"}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func finish(ctx context.Context, pool *pgxpool.Pool, id uuid.UUID, status, reason string) error {
	if len(reason) > 500 {
		reason = validation.Clip(reason, 500)
	}
	return acquisitiondb.New(pool).FinishWebhook(ctx, acquisitiondb.FinishWebhookParams{ID: id, Status: status,
		LastError: pgtype.Text{String: reason, Valid: reason != ""}})
}
