package contact

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Okemwag/rominopage/backend/db/generated/crmdb"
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

// DeliverCodeArgs asks the worker to generate a contact verification code
// and email it. IDs only; the code never enters the job table.
type DeliverCodeArgs struct {
	OrganizationID uuid.UUID `json:"organization_id"`
	CodeID         uuid.UUID `json:"code_id"`
}

func (DeliverCodeArgs) Kind() string { return "contact.deliver_verification_code" }
func (DeliverCodeArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueNotifications, MaxAttempts: 6}
}

type DeliverCodeWorker struct {
	river.WorkerDefaults[DeliverCodeArgs]
	Pool   *pgxpool.Pool
	Mailer mail.Sender
}

func (w *DeliverCodeWorker) Work(ctx context.Context, job *river.Job[DeliverCodeArgs]) error {
	var to, orgName, code string
	skip := errors.New("skip")
	err := database.InTenantTx(ctx, w.Pool, job.Args.OrganizationID, func(tx pgx.Tx) error {
		q := crmdb.New(tx)
		row, err := q.GetVerificationCode(ctx, crmdb.GetVerificationCodeParams{OrganizationID: job.Args.OrganizationID, ID: job.Args.CodeID})
		if errors.Is(err, pgx.ErrNoRows) {
			return river.JobCancel(fmt.Errorf("verification code %s not found", job.Args.CodeID))
		}
		if err != nil {
			return err
		}
		if row.ConsumedAt.Valid || !row.ExpiresAt.Time.After(time.Now()) {
			return skip
		}
		if err := tx.QueryRow(ctx, "SELECT normalized_value FROM contact_identities WHERE organization_id = $1 AND id = $2",
			job.Args.OrganizationID, row.IdentityID).Scan(&to); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, "SELECT name FROM organizations WHERE id = $1", job.Args.OrganizationID).Scan(&orgName); err != nil {
			return err
		}
		var salt, hash []byte
		if code, salt, hash, err = security.NewOTP(); err != nil {
			return err
		}
		return q.SetVerificationCode(ctx, crmdb.SetVerificationCodeParams{OrganizationID: job.Args.OrganizationID, ID: row.ID, CodeSalt: salt, CodeHash: hash})
	})
	if errors.Is(err, skip) {
		return nil
	}
	if err != nil {
		return err
	}
	email, err := notification.RenderEmail("contact_verification", map[string]string{"OrganizationName": orgName, "Code": code})
	if err != nil {
		return river.JobCancel(err)
	}
	err = w.Mailer.Send(ctx, mail.Message{To: to, Subject: email.Subject, HTML: email.HTML, Text: email.Text,
		IdempotencyKey: fmt.Sprintf("contact-code-%s-%d", job.Args.CodeID, job.Attempt)})
	if errors.Is(err, mail.ErrPermanent) {
		return river.JobCancel(err)
	}
	return err
}
