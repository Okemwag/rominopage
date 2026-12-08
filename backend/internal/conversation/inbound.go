package conversation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/Okemwag/rominopage/backend/db/generated/inboxdb"
	"github.com/Okemwag/rominopage/backend/internal/authorization"
	"github.com/Okemwag/rominopage/backend/internal/contact"
	"github.com/Okemwag/rominopage/backend/internal/lead"
	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/events"
	"github.com/Okemwag/rominopage/backend/internal/platform/ids"
	"github.com/Okemwag/rominopage/backend/internal/platform/jobs"
	"github.com/Okemwag/rominopage/backend/internal/platform/storage"
	"github.com/Okemwag/rominopage/backend/internal/platform/validation"
	"github.com/Okemwag/rominopage/backend/internal/realtime"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/riverqueue/river"
)

// InboundMessage is a customer message, already translated from the
// provider's format by the channel adapter.
type InboundMessage struct {
	ProviderID  string    `json:"provider_id"`
	From        string    `json:"from"` // digits
	ProfileName string    `json:"profile_name,omitempty"`
	Timestamp   time.Time `json:"timestamp"`
	// Type is one of the messages.message_type values.
	Type      string `json:"type"`
	Text      string `json:"text,omitempty"`
	MediaID   string `json:"media_id,omitempty"`
	MimeType  string `json:"mime_type,omitempty"`
	Filename  string `json:"filename,omitempty"`
	ReplyToID string `json:"reply_to_id,omitempty"`
}

// StatusUpdate is a delivery receipt for an outbound message.
type StatusUpdate struct {
	ProviderID string    `json:"provider_id"`
	Status     string    `json:"status"` // sent, delivered, read, failed
	Timestamp  time.Time `json:"timestamp"`
	ErrorCode  string    `json:"error_code,omitempty"`
	// ErrorClass is the provider's failure class (rate_limited,
	// authorization_required, invalid_request...); empty means invalid_request.
	ErrorClass  Class  `json:"error_class,omitempty"`
	ErrorDetail string `json:"error_detail,omitempty"`
}

// InboundArgs carries one webhook change for one organization
// (messages_inbound, kept apart from other queues per SPEC §8).
//
// It holds a reference, not the content: InboundSource reads the change back
// from the stored webhook, so message text and phone numbers never sit in
// the job table.
type InboundArgs struct {
	OrganizationID uuid.UUID `json:"organization_id"`
	InboxID        uuid.UUID `json:"inbox_id"`
	Change         int       `json:"change"`
}

// InboundChange is one webhook change for one business number.
type InboundChange struct {
	PhoneNumberID string
	Messages      []InboundMessage
	Statuses      []StatusUpdate
}

// InboundSource loads the change an InboundArgs refers to (implemented by
// the WhatsApp integration).
type InboundSource interface {
	Load(ctx context.Context, a InboundArgs) (InboundChange, error)
}

func (InboundArgs) Kind() string { return "conversation.inbound" }
func (InboundArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueMessagesInbound, MaxAttempts: 10}
}

type InboundWorker struct {
	river.WorkerDefaults[InboundArgs]
	Svc *Service
	Log *slog.Logger
}

func (w *InboundWorker) Work(ctx context.Context, job *river.Job[InboundArgs]) error {
	a := job.Args
	ch, err := w.Svc.Inbound.Load(ctx, a)
	if err != nil {
		return err
	}
	for _, m := range ch.Messages {
		err := database.InTenantTx(ctx, w.Svc.Pool, a.OrganizationID, func(tx pgx.Tx) error {
			return w.Svc.ReceiveTx(ctx, tx, a.OrganizationID, ch.PhoneNumberID, m)
		})
		var ae *apperr.Error
		if errors.As(err, &ae) {
			// The same data can't succeed later; don't block the rest.
			w.Log.WarnContext(ctx, "inbound message skipped", "organization_id", a.OrganizationID, "error", err.Error())
			continue
		}
		if err != nil {
			return err // retried; duplicates are skipped by provider ID
		}
	}
	early := 0
	for _, st := range ch.Statuses {
		err := database.InTenantTx(ctx, w.Svc.Pool, a.OrganizationID, func(tx pgx.Tx) error {
			return w.Svc.ApplyStatusTx(ctx, tx, a.OrganizationID, st)
		})
		if errors.Is(err, errReceiptEarly) {
			early++
			continue
		}
		if err != nil {
			return err
		}
	}
	if early > 0 && job.Attempt < earlyReceiptAttempts {
		// Retried with backoff; everything above is idempotent.
		return fmt.Errorf("%d receipt(s) arrived before their send result", early)
	}
	return nil
}

// errReceiptEarly: a recent receipt for a message whose send result isn't
// stored yet (Meta's webhook can beat the send job's commit).
var errReceiptEarly = errors.New("conversation: receipt before send result")

// earlyReceiptAttempts bounds those retries (River's backoff makes this
// about a minute); after that the receipt is for a message sent elsewhere.
const earlyReceiptAttempts = 5

// ReceiveTx stores one inbound message: finds or starts the conversation
// (with a contact and lead for new numbers, ADR 0008 §4) and reopens it.
func (s *Service) ReceiveTx(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, phoneNumberID string, in InboundMessage) error {
	q := inboxdb.New(tx)
	if in.ProviderID == "" || !digitsOnly(in.From) {
		return apperr.Field("from", "unusable inbound message")
	}
	number, err := q.NumberByPhoneID(ctx, inboxdb.NumberByPhoneIDParams{OrganizationID: orgID, PhoneNumberID: phoneNumberID})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !number.Active) {
		return nil // disconnected since the webhook arrived
	}
	if err != nil {
		return err
	}
	// One customer's messages are handled one at a time, so two arriving
	// together don't both start a conversation or a lead.
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", orgID.String()+"|wa|"+in.From); err != nil {
		return err
	}
	// A redelivered webhook changes nothing (checked before any lead work).
	if _, err := q.MessageByProviderID(ctx, inboxdb.MessageByProviderIDParams{OrganizationID: orgID,
		ProviderMessageID: pgtype.Text{String: in.ProviderID, Valid: true}}); err == nil {
		return nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	p := authorization.SystemPrincipal(orgID)
	conv, err := q.ConversationByAddress(ctx, inboxdb.ConversationByAddressParams{OrganizationID: orgID, NumberID: number.ID, ExternalAddress: in.From})
	isNew := errors.Is(err, pgx.ErrNoRows)
	if err != nil && !isNew {
		return err
	}
	if !isNew {
		// Lock before adding to it (erasure locks it the same way). If the
		// contact was erased meanwhile, this number starts a new conversation.
		locked, err := q.LockConversation(ctx, inboxdb.LockConversationParams{OrganizationID: orgID, ID: conv.ID})
		if err != nil {
			return err
		}
		isNew = erased(locked.ExternalAddress)
	}
	if isNew {
		if conv, err = s.startConversation(ctx, tx, p, number, in); err != nil {
			return err
		}
	} else if err := s.ensureLead(ctx, tx, p, &conv, in.ProfileName, number); err != nil {
		return err
	}

	msgType, body := in.Type, validation.Clip(strings.TrimSpace(in.Text), 4096)
	if !knownType(msgType) {
		msgType = "unsupported"
	}
	var media []byte
	var mediaStatus pgtype.Text
	if in.MediaID != "" {
		media = mustJSON(mediaRef{MimeType: in.MimeType, Filename: validation.Clip(in.Filename, 200), ProviderMediaID: in.MediaID})
		mediaStatus = pgtype.Text{String: "pending", Valid: true}
	}
	at := in.Timestamp
	if at.IsZero() || at.After(time.Now().Add(time.Minute)) {
		at = time.Now()
	}
	m, err := q.InsertInboundMessage(ctx, inboxdb.InsertInboundMessageParams{ID: ids.New(), OrganizationID: orgID, ConversationID: conv.ID,
		MessageType: msgType, Body: body, ProviderMessageID: pgtype.Text{String: in.ProviderID, Valid: true}, Media: media, MediaStatus: mediaStatus,
		ProviderTimestamp: pgtype.Timestamptz{Time: at, Valid: true}})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // a redelivered webhook (T012 style duplicate)
	}
	if err != nil {
		return err
	}
	wasClosed := conv.Status == "resolved" || conv.Status == "snoozed"
	c, err := q.RecordInbound(ctx, inboxdb.RecordInboundParams{OrganizationID: orgID, ID: conv.ID, At: pgtype.Timestamptz{Time: at, Valid: true},
		Preview: preview(msgType, body, nil)})
	if err != nil {
		return err
	}
	if in.MediaID != "" && s.Jobs != nil {
		if _, err := s.Jobs.InsertTx(ctx, tx, MediaArgs{OrganizationID: orgID, MessageID: m.ID}, nil); err != nil {
			return err
		}
	}
	if err := emitMessage(ctx, tx, c, m, "message.created"); err != nil {
		return err
	}
	if _, err := events.Append(ctx, tx, events.Event{OrganizationID: orgID, Type: "message.received", AggregateType: "conversation",
		AggregateID: c.ID, AggregateVersion: c.Version, Data: mustJSON(map[string]any{"message_id": m.ID, "message_type": msgType})}); err != nil {
		return err
	}
	if c.AssignedMembershipID.Valid && (isNew || wasClosed) {
		title := "New WhatsApp conversation"
		if !isNew {
			title = "Conversation reopened"
		}
		name := in.ProfileName
		if name == "" {
			name = "+" + in.From
		}
		return notify(ctx, tx, orgID, c.AssignedMembershipID.UUID, "conversation.message_received", title, name+" wrote: "+validation.Clip(preview(msgType, body, nil), 120),
			c.ID, "inbound:"+m.ID.String())
	}
	return nil
}

func (s *Service) startConversation(ctx context.Context, tx pgx.Tx, p authorization.Principal, number inboxdb.WhatsappNumber, in InboundMessage) (inboxdb.Conversation, error) {
	phone := "+" + in.From
	source := "whatsapp"
	cin := contact.CreateInput{Phones: []string{phone}, WhatsApp: &phone, SourceType: &source}
	if name := strings.TrimSpace(in.ProfileName); name != "" {
		name = validation.Clip(name, 100)
		cin.FirstName = &name
		if first, last, ok := strings.Cut(name, " "); ok {
			cin.FirstName, cin.LastName = &first, &last
		}
	}
	ct, _, err := s.Contacts.ResolveOrCreate(ctx, tx, p, cin)
	var ae *apperr.Error
	if errors.As(err, &ae) && ae.Status == 409 {
		cin.AllowDuplicate = true
		ct, err = s.Contacts.CreateTx(ctx, tx, p, cin)
	}
	if err != nil {
		return inboxdb.Conversation{}, fmt.Errorf("inbound contact: %w", err)
	}
	conv := inboxdb.Conversation{OrganizationID: p.OrganizationID, ContactID: ct.ID}
	owner, team := uuid.NullUUID{}, uuid.NullUUID{}
	if ct.OwnerMembershipID != nil {
		owner = uuid.NullUUID{UUID: *ct.OwnerMembershipID, Valid: true}
	}
	leadID, lOwner, lTeam, err := s.openLead(ctx, tx, p, ct.ID, in.ProfileName, number)
	if err != nil {
		return conv, err
	}
	if lOwner.Valid || lTeam.Valid {
		owner, team = lOwner, lTeam
	}
	row, err := inboxdb.New(tx).InsertConversation(ctx, inboxdb.InsertConversationParams{ID: ids.New(), OrganizationID: p.OrganizationID,
		NumberID: number.ID, ContactID: ct.ID, ExternalAddress: in.From, LeadID: leadID, AssignedMembershipID: owner, AssignedTeamID: team})
	if err != nil {
		return row, err
	}
	_, err = events.Append(ctx, tx, events.Event{OrganizationID: p.OrganizationID, Type: "conversation.started", AggregateType: "conversation",
		AggregateID: row.ID, AggregateVersion: row.Version, Data: mustJSON(map[string]any{"channel": "whatsapp", "contact_id": ct.ID})})
	return row, err
}

// ensureLead gives a returning customer a new lead when their previous one
// was closed, and an owner to a conversation nobody holds.
func (s *Service) ensureLead(ctx context.Context, tx pgx.Tx, p authorization.Principal, conv *inboxdb.Conversation, name string, number inboxdb.WhatsappNumber) error {
	q := inboxdb.New(tx)
	if _, err := q.OpenLeadForContact(ctx, inboxdb.OpenLeadForContactParams{OrganizationID: p.OrganizationID, ContactID: conv.ContactID}); err == nil {
		return nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	leadID, owner, team, err := s.openLead(ctx, tx, p, conv.ContactID, name, number)
	if err != nil {
		return err
	}
	if err := q.SetConversationLead(ctx, inboxdb.SetConversationLeadParams{OrganizationID: p.OrganizationID, ID: conv.ID, LeadID: leadID}); err != nil {
		return err
	}
	conv.LeadID = leadID
	if !conv.AssignedMembershipID.Valid && !conv.AssignedTeamID.Valid && (owner.Valid || team.Valid) {
		row, err := q.AssignConversation(ctx, inboxdb.AssignConversationParams{OrganizationID: p.OrganizationID, ID: conv.ID, MembershipID: owner, TeamID: team})
		if err != nil {
			return err
		}
		*conv = row
	}
	return nil
}

// openLead returns the contact's open lead, creating one through the
// assignment rules when there is none.
func (s *Service) openLead(ctx context.Context, tx pgx.Tx, p authorization.Principal, contactID uuid.UUID, name string, number inboxdb.WhatsappNumber) (uuid.NullUUID, uuid.NullUUID, uuid.NullUUID, error) {
	existing, err := inboxdb.New(tx).OpenLeadForContact(ctx, inboxdb.OpenLeadForContactParams{OrganizationID: p.OrganizationID, ContactID: contactID})
	if err == nil {
		return uuid.NullUUID{UUID: existing.ID, Valid: true}, existing.OwnerMembershipID, existing.OwnerTeamID, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return uuid.NullUUID{}, uuid.NullUUID{}, uuid.NullUUID{}, err
	}
	title := "WhatsApp enquiry"
	if n := strings.TrimSpace(name); n != "" {
		title = validation.Clip("WhatsApp: "+n, 200)
	}
	res, err := s.Leads.CreateTx(ctx, tx, p, lead.CreateInput{Title: title, ContactID: &contactID, SourceType: "whatsapp", AutoAssign: true,
		Attribution: map[string]string{"provider": "whatsapp", "business_number": number.DisplayPhoneNumber}})
	if err != nil {
		return uuid.NullUUID{}, uuid.NullUUID{}, uuid.NullUUID{}, fmt.Errorf("inbound lead: %w", err)
	}
	owner, team := uuid.NullUUID{}, uuid.NullUUID{}
	if res.Lead.OwnerMembershipID != nil {
		owner = uuid.NullUUID{UUID: *res.Lead.OwnerMembershipID, Valid: true}
		if err := s.Contacts.AdoptOwnerTx(ctx, tx, p, contactID, owner.UUID); err != nil {
			return uuid.NullUUID{}, uuid.NullUUID{}, uuid.NullUUID{}, err
		}
	}
	if res.Lead.OwnerTeamID != nil {
		team = uuid.NullUUID{UUID: *res.Lead.OwnerTeamID, Valid: true}
	}
	return uuid.NullUUID{UUID: res.Lead.ID, Valid: true}, owner, team, nil
}

// rank orders delivery statuses; updates only move forward (T012).
var rank = map[string]int{"queued": 0, "sending": 1, "unknown": 2, "accepted": 3, "sent": 4, "delivered": 5, "read": 6}

// ApplyStatusTx applies a receipt unless it would move the message back.
// failed applies unless the message was already delivered or read.
func (s *Service) ApplyStatusTx(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, st StatusUpdate) error {
	q := inboxdb.New(tx)
	m, err := q.MessageByProviderID(ctx, inboxdb.MessageByProviderIDParams{OrganizationID: orgID, ProviderMessageID: pgtype.Text{String: st.ProviderID, Valid: true}})
	if errors.Is(err, pgx.ErrNoRows) {
		if time.Since(st.Timestamp) < 10*time.Minute {
			return errReceiptEarly
		}
		return nil // sent from outside SalesFlow
	}
	if err != nil {
		return err
	}
	cur := m.Status
	switch st.Status {
	case "failed":
		if cur == "delivered" || cur == "read" || cur == "failed" {
			return nil
		}
	case "sent", "delivered", "read":
		if r, ok := rank[cur]; !ok || r >= rank[st.Status] {
			return nil
		}
	default:
		return nil
	}
	at := st.Timestamp
	if at.IsZero() {
		at = time.Now()
	}
	params := inboxdb.SetMessageStatusParams{OrganizationID: orgID, ID: m.ID, Status: st.Status, At: pgtype.Timestamptz{Time: at, Valid: true}}
	if st.Status == "failed" {
		class := st.ErrorClass
		if class == "" {
			class = InvalidRequest
		}
		params.ErrorCode = pgtype.Text{String: string(class) + optional(":", st.ErrorCode), Valid: true}
		params.ErrorDetail = pgtype.Text{String: validation.Clip(failureText(st), 500), Valid: true}
	}
	if m, err = q.SetMessageStatus(ctx, params); err != nil {
		return err
	}
	c, err := q.LockConversation(ctx, inboxdb.LockConversationParams{OrganizationID: orgID, ID: m.ConversationID})
	if err != nil {
		return err
	}
	if st.Status == "failed" {
		if _, err := events.Append(ctx, tx, events.Event{OrganizationID: orgID, Type: "message.failed", AggregateType: "conversation",
			AggregateID: c.ID, AggregateVersion: c.Version, Data: mustJSON(map[string]any{"message_id": m.ID, "code": st.ErrorCode})}); err != nil {
			return err
		}
	}
	return realtime.Emit(ctx, tx, realtime.Event{OrganizationID: orgID, Type: "message.updated", ResourceType: "message", ResourceID: m.ID,
		AssignedMember: c.AssignedMembershipID, AssignedTeam: c.AssignedTeamID, Data: map[string]any{"conversation_id": c.ID, "status": m.Status}})
}

// failureText explains common Cloud API failures in the sender's terms.
func failureText(st StatusUpdate) string {
	switch st.ErrorCode {
	case "131047":
		return "More than 24 hours have passed since the customer last wrote. Send a template instead."
	case "131026":
		return "This number can't receive the message (not on WhatsApp, or an old app version)."
	case "131051":
		return "WhatsApp doesn't support this message type."
	case "131049":
		return "Meta didn't deliver this message to keep engagement healthy. Try again later."
	}
	if st.ErrorDetail != "" {
		return st.ErrorDetail
	}
	return "WhatsApp couldn't deliver this message."
}

func knownType(t string) bool {
	switch t {
	case "text", "image", "document", "audio", "video", "sticker", "location", "contacts", "template", "interactive", "reaction":
		return true
	}
	return false
}

func digitsOnly(s string) bool {
	if len(s) < 6 || len(s) > 20 {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// MediaArgs downloads an inbound attachment into storage (media queue).
type MediaArgs struct {
	OrganizationID uuid.UUID `json:"organization_id"`
	MessageID      uuid.UUID `json:"message_id"`
}

func (MediaArgs) Kind() string { return "conversation.media" }
func (MediaArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueMedia, MaxAttempts: 6, UniqueOpts: river.UniqueOpts{ByArgs: true}}
}

type MediaWorker struct {
	river.WorkerDefaults[MediaArgs]
	Svc *Service
}

// MaxInboundMediaBytes is WhatsApp's largest document (100 MB) — kept lower:
// larger files are marked failed rather than filling storage.
const MaxInboundMediaBytes = 25 << 20

func (w *MediaWorker) Work(ctx context.Context, job *river.Job[MediaArgs]) error {
	s, a := w.Svc, job.Args
	var ref mediaRef
	var integrationID uuid.UUID
	err := database.InTenantTx(ctx, s.Pool, a.OrganizationID, func(tx pgx.Tx) error {
		q := inboxdb.New(tx)
		m, err := q.GetMessage(ctx, inboxdb.GetMessageParams{OrganizationID: a.OrganizationID, ID: a.MessageID})
		if err != nil {
			return err
		}
		if m.MediaStatus.String != "pending" || json.Unmarshal(m.Media, &ref) != nil {
			return river.JobCancel(errors.New("no pending media"))
		}
		c, err := q.GetConversation(ctx, inboxdb.GetConversationParams{OrganizationID: a.OrganizationID, ID: m.ConversationID})
		integrationID = c.IntegrationID
		return err
	})
	if err != nil {
		return err
	}
	data, mime, err := s.Channel.FetchMedia(ctx, a.OrganizationID, integrationID, ref.ProviderMediaID)
	if err == nil && len(data) > MaxInboundMediaBytes {
		err = river.JobCancel(errors.New("media too large"))
	}
	if err != nil {
		var cancel *river.JobCancelError
		if job.Attempt >= job.MaxAttempts || errors.As(err, &cancel) {
			return s.setMedia(ctx, a, ref, "failed")
		}
		return err
	}
	ref.Key = storage.Key(a.OrganizationID, "media", a.MessageID)
	if mime != "" {
		ref.MimeType = mime
	}
	ref.Size = int64(len(data))
	if err := s.Store.Put(ctx, ref.Key, ref.MimeType, data); err != nil {
		return err
	}
	return s.setMedia(ctx, a, ref, "available")
}

func (s *Service) setMedia(ctx context.Context, a MediaArgs, ref mediaRef, status string) error {
	return database.InTenantTx(ctx, s.Pool, a.OrganizationID, func(tx pgx.Tx) error {
		q := inboxdb.New(tx)
		m, err := q.GetMessage(ctx, inboxdb.GetMessageParams{OrganizationID: a.OrganizationID, ID: a.MessageID})
		if err != nil {
			return err
		}
		// Same lock order as erasure: conversation first.
		c, err := q.LockConversation(ctx, inboxdb.LockConversationParams{OrganizationID: a.OrganizationID, ID: m.ConversationID})
		if err != nil {
			return err
		}
		n, err := q.SetMessageMedia(ctx, inboxdb.SetMessageMediaParams{OrganizationID: a.OrganizationID, ID: a.MessageID, Media: mustJSON(ref),
			MediaStatus: pgtype.Text{String: status, Valid: true}})
		if err != nil {
			return err
		}
		if n == 0 {
			// Erased while downloading: the copy just stored must go too.
			if ref.Key != "" {
				if err := s.Store.Delete(ctx, ref.Key); err != nil {
					return err
				}
			}
			return nil
		}
		return realtime.Emit(ctx, tx, realtime.Event{OrganizationID: a.OrganizationID, Type: "message.updated", ResourceType: "message", ResourceID: m.ID,
			AssignedMember: c.AssignedMembershipID, AssignedTeam: c.AssignedTeamID, Data: map[string]any{"conversation_id": c.ID}})
	})
}

// WakeArgs reopens a snoozed conversation at its time; a changed snooze
// makes older jobs stale (At no longer matches).
type WakeArgs struct {
	OrganizationID uuid.UUID `json:"organization_id"`
	ConversationID uuid.UUID `json:"conversation_id"`
	At             int64     `json:"at"`
}

func (WakeArgs) Kind() string { return "conversation.wake" }
func (WakeArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueScheduled, MaxAttempts: 5}
}

type WakeWorker struct {
	river.WorkerDefaults[WakeArgs]
	Svc *Service
}

func (w *WakeWorker) Work(ctx context.Context, job *river.Job[WakeArgs]) error {
	a := job.Args
	return database.InTenantTx(ctx, w.Svc.Pool, a.OrganizationID, func(tx pgx.Tx) error {
		q := inboxdb.New(tx)
		c, err := q.LockConversation(ctx, inboxdb.LockConversationParams{OrganizationID: a.OrganizationID, ID: a.ConversationID})
		if err != nil {
			return err
		}
		if c.Status != "snoozed" || !c.SnoozedUntil.Valid || c.SnoozedUntil.Time.Unix() != a.At {
			return nil
		}
		row, err := q.SetConversationStatus(ctx, inboxdb.SetConversationStatusParams{OrganizationID: a.OrganizationID, ID: c.ID, Status: "open"})
		if err != nil {
			return err
		}
		if err := emitConversation(ctx, tx, row, "conversation.updated", nil); err != nil {
			return err
		}
		if row.AssignedMembershipID.Valid {
			return notify(ctx, tx, a.OrganizationID, row.AssignedMembershipID.UUID, "conversation.snooze_ended", "Snoozed conversation is back",
				"A conversation you snoozed needs your attention again.", row.ID, fmt.Sprintf("wake:%s:%d", row.ID, a.At))
		}
		return nil
	})
}
