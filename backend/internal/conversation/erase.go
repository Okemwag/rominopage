package conversation

import (
	"context"
	"errors"

	"github.com/Okemwag/rominopage/backend/db/generated/inboxdb"
	"github.com/Okemwag/rominopage/backend/internal/platform/jobs"
	"github.com/Okemwag/rominopage/backend/internal/platform/storage"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
)

// EraseContactTx is the contact erasure hook (SPEC §7): the contact's
// WhatsApp messages lose their text, template values and attachments, and
// their conversations lose the customer's number and preview. Rows stay so
// reporting and the lead's history keep their shape. Stored files are
// deleted by a job after the erasure commits.
func (s *Service) EraseContactTx(ctx context.Context, tx pgx.Tx, orgID, contactID uuid.UUID) error {
	q := inboxdb.New(tx)
	// Inbound processing, sends and downloads lock the conversation too, so
	// once these locks are held nothing new lands until the scrub commits.
	convs, err := q.LockContactConversations(ctx, inboxdb.LockContactConversationsParams{OrganizationID: orgID, ContactID: contactID})
	if err != nil {
		return err
	}
	// Lead titles name the WhatsApp profile ("WhatsApp: Achieng").
	if _, err := tx.Exec(ctx, `UPDATE leads SET title = 'WhatsApp lead', updated_at = now()
		WHERE organization_id = $1 AND contact_id = $2 AND title LIKE 'WhatsApp:%'`, orgID, contactID); err != nil {
		return err
	}
	if len(convs) == 0 {
		return nil
	}
	keys, err := q.ConversationMediaKeys(ctx, inboxdb.ConversationMediaKeysParams{OrganizationID: orgID, Ids: convs})
	if err != nil {
		return err
	}
	if err := q.EraseConversationMessages(ctx, inboxdb.EraseConversationMessagesParams{OrganizationID: orgID, Ids: convs}); err != nil {
		return err
	}
	if err := q.EraseConversations(ctx, inboxdb.EraseConversationsParams{OrganizationID: orgID, Ids: convs}); err != nil {
		return err
	}
	if err := q.EraseConversationNotifications(ctx, inboxdb.EraseConversationNotificationsParams{OrganizationID: orgID, Ids: convs}); err != nil {
		return err
	}
	var owned []string
	for _, k := range keys {
		if storage.OwnedBy(k, orgID) {
			owned = append(owned, k)
		}
	}
	// Bounded jobs, so a contact with many files doesn't make one huge job.
	for len(owned) > 0 {
		n := min(len(owned), deleteBatch)
		if _, err := s.Jobs.InsertTx(ctx, tx, DeleteMediaArgs{OrganizationID: orgID, Keys: owned[:n]}, nil); err != nil {
			return err
		}
		owned = owned[n:]
	}
	return nil
}

const deleteBatch = 100

// DeleteMediaArgs removes stored attachments (object keys only; they hold
// no personal data).
type DeleteMediaArgs struct {
	OrganizationID uuid.UUID `json:"organization_id"`
	Keys           []string  `json:"keys"`
}

func (DeleteMediaArgs) Kind() string { return "conversation.delete_media" }
func (DeleteMediaArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueMedia, MaxAttempts: 12}
}

type DeleteMediaWorker struct {
	river.WorkerDefaults[DeleteMediaArgs]
	Svc *Service
}

func (w *DeleteMediaWorker) Work(ctx context.Context, job *river.Job[DeleteMediaArgs]) error {
	var errs []error
	for _, k := range job.Args.Keys {
		if !storage.OwnedBy(k, job.Args.OrganizationID) {
			continue
		}
		if err := w.Svc.Store.Delete(ctx, k); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...) // retried; deleting twice is harmless
}
