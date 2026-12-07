package identity

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/Okemwag/rominopage/backend/db/generated/identitydb"
	"github.com/Okemwag/rominopage/backend/internal/notification"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/jobs"
	"github.com/Okemwag/rominopage/backend/internal/platform/mail"
	"github.com/Okemwag/rominopage/backend/internal/platform/security"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
)

// DeliverTokenArgs asks the worker to generate a token's secret and email it.
// It carries IDs only; secrets never enter the job table.
type DeliverTokenArgs struct {
	TokenID uuid.UUID `json:"token_id"`
	UserID  uuid.UUID `json:"user_id"`
	Resend  int64     `json:"resend,omitempty"` // distinguishes explicit resends
}

func (DeliverTokenArgs) Kind() string { return "identity.deliver_token" }

func (DeliverTokenArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueNotifications, MaxAttempts: 8}
}

type DeliverTokenWorker struct {
	river.WorkerDefaults[DeliverTokenArgs]
	Pool       *pgxpool.Pool
	Mailer     mail.Sender
	WebBaseURL string
}

func (w *DeliverTokenWorker) Timeout(*river.Job[DeliverTokenArgs]) time.Duration {
	return 30 * time.Second
}

func (w *DeliverTokenWorker) Work(ctx context.Context, job *river.Job[DeliverTokenArgs]) error {
	var template, to string
	data := map[string]string{}
	err := database.InUserTx(ctx, w.Pool, job.Args.UserID, func(tx pgx.Tx) error {
		q := identitydb.New(tx)
		tok, err := q.GetAuthToken(ctx, job.Args.TokenID)
		if errors.Is(err, pgx.ErrNoRows) {
			return river.JobCancel(fmt.Errorf("token %s not found", job.Args.TokenID))
		}
		if err != nil {
			return err
		}
		if tok.ConsumedAt.Valid || !tok.ExpiresAt.Time.After(time.Now()) {
			return errSkip
		}
		user, err := q.GetUser(ctx, job.Args.UserID)
		if err != nil {
			return err
		}
		to, data["Name"] = tok.Email, user.FullName
		switch tok.Purpose {
		case PurposeEmailVerification, PurposePasswordReset:
			token, hash, err := security.NewToken()
			if err != nil {
				return err
			}
			if err := q.SetAuthTokenLink(ctx, identitydb.SetAuthTokenLinkParams{ID: tok.ID, TokenHash: hash}); err != nil {
				return err
			}
			path, tpl := "/verify-email", "verify_email"
			if tok.Purpose == PurposePasswordReset {
				path, tpl = "/reset-password", "password_reset"
			}
			template, data["Link"] = tpl, w.WebBaseURL+path+"?token="+url.QueryEscape(token)
		case PurposeMFALogin, PurposeMFASetup:
			code, salt, hash, err := security.NewOTP()
			if err != nil {
				return err
			}
			if err := q.SetAuthTokenCode(ctx, identitydb.SetAuthTokenCodeParams{ID: tok.ID, CodeSalt: salt, CodeHash: hash}); err != nil {
				return err
			}
			template, data["Code"] = "mfa_code", code
			data["Purpose"] = "sign in"
			if tok.Purpose == PurposeMFASetup {
				data["Purpose"] = "turn on two-step verification"
			}
		default:
			return river.JobCancel(fmt.Errorf("unknown token purpose %q", tok.Purpose))
		}
		return nil
	})
	if errors.Is(err, errSkip) {
		return nil
	}
	if err != nil {
		return err
	}
	email, err := notification.RenderEmail(template, data)
	if err != nil {
		return river.JobCancel(err)
	}
	// The secret was regenerated for this attempt, so the key includes it.
	key := fmt.Sprintf("auth-%s-%d", job.Args.TokenID, job.Attempt)
	if err := w.Mailer.Send(ctx, mail.Message{To: to, Subject: email.Subject, HTML: email.HTML, Text: email.Text, IdempotencyKey: key}); err != nil {
		if errors.Is(err, mail.ErrPermanent) {
			return river.JobCancel(err)
		}
		return err
	}
	return nil
}

var errSkip = errors.New("skip")
