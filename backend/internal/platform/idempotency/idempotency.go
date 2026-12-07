// Package idempotency implements Idempotency-Key handling for tenant POST
// requests (SPEC §6, A§38.1). The first response for a key is stored for 24
// hours and replayed for retries with the same request; a different request
// under the same key is rejected.
package idempotency

import (
	"bytes"
	"context"
	"crypto/sha256"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/Okemwag/rominopage/backend/internal/authorization"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/http/respond"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const Header = "Idempotency-Key"

const maxStoredBody = 1 << 20

// Middleware must run after the membership middleware.
func Middleware(pool *pgxpool.Pool, log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := r.Header.Get(Header)
			p, ok := authorization.PrincipalFrom(r.Context())
			if key == "" || r.Method != http.MethodPost || !ok {
				next.ServeHTTP(w, r)
				return
			}
			if len(key) < 8 || len(key) > 255 {
				respond.Error(w, r, http.StatusUnprocessableEntity, respond.CodeValidation, "Idempotency-Key must be 8–255 characters.")
				return
			}
			body, err := io.ReadAll(r.Body)
			if err != nil {
				respond.Error(w, r, http.StatusRequestEntityTooLarge, respond.CodePayloadTooLarge, "The request body is too large.")
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
			h := sha256.New()
			h.Write([]byte(r.Method + " " + r.URL.Path + "\n"))
			h.Write(body)
			hash := h.Sum(nil)

			var inserted bool
			var status *int32
			var stored, storedHash []byte
			var state string
			err = database.InTenantTx(r.Context(), pool, p.OrganizationID, func(tx pgx.Tx) error {
				// Expired keys, and keys stuck in progress (the process died before
				// recording the result), are taken over by the new request.
				tag, err := tx.Exec(r.Context(), `INSERT INTO idempotency_keys (organization_id, user_id, key, request_hash)
					VALUES ($1, $2, $3, $4)
					ON CONFLICT (organization_id, user_id, key) DO UPDATE
					SET request_hash = EXCLUDED.request_hash, status = 'in_progress', response_status = NULL, response_body = NULL,
					    created_at = now(), expires_at = now() + interval '24 hours'
					WHERE idempotency_keys.expires_at <= now()
					   OR (idempotency_keys.status = 'in_progress' AND idempotency_keys.created_at < now() - $5::interval)`,
					p.OrganizationID, p.UserID, key, hash, staleAfter)
				if err != nil {
					return err
				}
				if tag.RowsAffected() == 1 {
					inserted = true
					return nil
				}
				return tx.QueryRow(r.Context(), `SELECT request_hash, status, response_status, response_body FROM idempotency_keys
					WHERE organization_id = $1 AND user_id = $2 AND key = $3`, p.OrganizationID, p.UserID, key).Scan(&storedHash, &state, &status, &stored)
			})
			if err != nil {
				log.ErrorContext(r.Context(), "idempotency lookup", "error", err)
				respond.Error(w, r, http.StatusInternalServerError, respond.CodeInternal, "An internal error occurred.")
				return
			}
			if !inserted {
				switch {
				case !bytes.Equal(storedHash, hash):
					respond.Error(w, r, http.StatusUnprocessableEntity, respond.CodeValidation, "This Idempotency-Key was already used for a different request.")
				case state != "completed" || status == nil:
					respond.Error(w, r, http.StatusConflict, respond.CodeConflict, "A request with this Idempotency-Key is still being processed.")
				default:
					w.Header().Set("Content-Type", "application/json; charset=utf-8")
					w.Header().Set("Idempotent-Replayed", "true")
					w.WriteHeader(int(*status))
					_, _ = w.Write(stored)
				}
				return
			}

			// The result is recorded even if the client hangs up: the business
			// transaction may already have committed, and a key left in progress
			// would answer 409 to every retry.
			store := func(fn func(ctx context.Context, tx pgx.Tx) error) {
				ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
				defer cancel()
				if err := database.InTenantTx(ctx, pool, p.OrganizationID, func(tx pgx.Tx) error { return fn(ctx, tx) }); err != nil {
					log.ErrorContext(ctx, "idempotency store", "error", err, "request_id", chimw.GetReqID(r.Context()))
				}
			}
			release := func(ctx context.Context, tx pgx.Tx) error {
				_, err := tx.Exec(ctx, "DELETE FROM idempotency_keys WHERE organization_id = $1 AND user_id = $2 AND key = $3",
					p.OrganizationID, p.UserID, key)
				return err
			}
			defer func() {
				if v := recover(); v != nil {
					store(release) // a panicking handler rolled back; let the client retry
					panic(v)
				}
			}()

			rec := &recorder{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(rec, r)
			store(func(ctx context.Context, tx pgx.Tx) error {
				if rec.status >= 500 {
					// Handlers answer 5xx when their transaction failed; let the client retry with the same key.
					return release(ctx, tx)
				}
				status, body := rec.status, rec.body.Bytes()
				if rec.overflow {
					// Too large to replay, but the work is done: never run it twice.
					status, body = http.StatusConflict, overflowBody
				}
				_, err := tx.Exec(ctx, `UPDATE idempotency_keys SET status = 'completed', response_status = $4, response_body = $5
					WHERE organization_id = $1 AND user_id = $2 AND key = $3`, p.OrganizationID, p.UserID, key, status, body)
				return err
			})
		})
	}
}

// staleAfter is how long an in-progress key blocks retries before a new
// request may take it over (the original process must have died).
const staleAfter = "5 minutes"

var overflowBody = []byte(`{"type":"/errors/conflict","title":"Already processed","status":409,"code":"CONFLICT",` +
	`"detail":"This request was already completed, but its response is too large to replay. Reload the record instead."}`)

type recorder struct {
	http.ResponseWriter
	status   int
	body     bytes.Buffer
	overflow bool
}

func (r *recorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func (r *recorder) Write(b []byte) (int, error) {
	if r.body.Len()+len(b) <= maxStoredBody {
		r.body.Write(b)
	} else {
		r.overflow = true
	}
	return r.ResponseWriter.Write(b)
}
