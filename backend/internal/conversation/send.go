package conversation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Okemwag/rominopage/backend/db/generated/acquisitiondb"
	"github.com/Okemwag/rominopage/backend/db/generated/inboxdb"
	"github.com/Okemwag/rominopage/backend/internal/authorization"
	"github.com/Okemwag/rominopage/backend/internal/integration"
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

// MaxAttachmentBytes caps outbound images and documents (ADR 0008 §8).
const MaxAttachmentBytes = 5 << 20

var attachmentTypes = map[string]string{
	"image/jpeg": "image", "image/png": "image",
	"application/pdf": "document", "application/msword": "document",
	"application/vnd.openxmlformats-officedocument.wordprocessingml.document": "document",
	"application/vnd.ms-excel": "document",
	"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet": "document",
	"text/plain": "document",
}

type TemplateInput struct {
	Name     string   `json:"name" validate:"required,max=512"`
	Language string   `json:"language" validate:"required,max=20"`
	Params   []string `json:"params" validate:"max=20"`
}

type SendInput struct {
	Text     string         `json:"text" validate:"max=4096"`
	Template *TemplateInput `json:"template"`
	// ClientMessageID makes a retry from the composer idempotent.
	ClientMessageID string     `json:"client_message_id" validate:"omitempty,min=8,max=100"`
	ReplyToID       *uuid.UUID `json:"reply_to_id"`
	// Attachment comes from a multipart upload, never JSON.
	Attachment *Attachment `json:"-"`
	// staged is the message ID whose attachment was already stored.
	staged uuid.UUID
}

type Attachment struct {
	Data     []byte
	MimeType string
	Filename string
}

// ErrErased: the contact was erased, so the conversation has no number.
var ErrErased = apperr.New(409, "CONFLICT", "This contact's data was erased, so the conversation can't be continued.")

// erased reports whether a conversation's address was removed by erasure.
func erased(address string) bool { return strings.HasPrefix(address, "erased:") }

var ErrWindowClosed = apperr.New(409, "MESSAGE_POLICY_VIOLATION",
	"More than 24 hours have passed since the customer last wrote, so WhatsApp only allows an approved template. Choose a template to restart the conversation.")

var placeholder = regexp.MustCompile(`\{\{\s*\d+\s*\}\}`)

// Send queues a message from a member (conversation.reply). The provider
// call happens in a messages_outbound job.
func (s *Service) Send(ctx context.Context, p authorization.Principal, id uuid.UUID, in SendInput) (Message, error) {
	in.Text = strings.TrimSpace(in.Text)
	kinds := 0
	for _, set := range []bool{in.Text != "" && in.Attachment == nil, in.Template != nil, in.Attachment != nil} {
		if set {
			kinds++
		}
	}
	if kinds != 1 {
		return Message{}, apperr.Field("text", "Write a message, choose a template or attach a file.")
	}
	if utf8.RuneCountInString(in.Text) > 4096 {
		return Message{}, apperr.Field("text", "WhatsApp messages can be up to 4,096 characters.")
	}
	msgType := "text"
	if a := in.Attachment; a != nil {
		kind, ok := attachmentTypes[a.MimeType]
		if !ok {
			return Message{}, apperr.Field("file", "Send JPEG or PNG images, or PDF, Word, Excel or text documents.")
		}
		if len(a.Data) == 0 || len(a.Data) > MaxAttachmentBytes {
			return Message{}, apperr.Field("file", "Attachments can be up to 5 MB.")
		}
		msgType = kind
	}
	if in.Template != nil {
		msgType = "template"
	}
	// The attachment is stored before the transaction (no slow upload while
	// holding a row lock) and removed again if the message isn't created.
	var stagedKey string
	if a := in.Attachment; a != nil {
		// Only members who may reply here can put files in storage.
		if err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
			_, err := access(ctx, tx, p, id, authorization.ConversationReply)
			return err
		}); err != nil {
			return Message{}, err
		}
		in.staged = ids.New()
		stagedKey = storage.Key(p.OrganizationID, "media", in.staged)
		if err := s.Store.Put(ctx, stagedKey, a.MimeType, a.Data); err != nil {
			return Message{}, err
		}
	}
	var out Message
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		var err error
		out, err = s.sendTx(ctx, tx, p, id, in, msgType)
		return err
	})
	if stagedKey != "" && (err != nil || out.ID != in.staged) {
		dctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		if derr := s.Store.Delete(dctx, stagedKey); derr != nil {
			slog.WarnContext(ctx, "conversation: removing unused attachment", "key", stagedKey, "error", derr)
		}
	}
	return out, err
}

func (s *Service) sendTx(ctx context.Context, tx pgx.Tx, p authorization.Principal, id uuid.UUID, in SendInput, msgType string) (Message, error) {
	var out Message
	err := func() error {
		// Sends to one conversation run one at a time, so two retries with
		// the same client_message_id can't both insert.
		if err := lockConversation(ctx, tx, p.OrganizationID, id); err != nil {
			return err
		}
		conv, err := access(ctx, tx, p, id, authorization.ConversationReply)
		if err != nil {
			return err
		}
		if erased(conv.ExternalAddress) {
			return ErrErased
		}
		q := inboxdb.New(tx)
		if in.ClientMessageID != "" {
			// A retry of a message we already queued returns it unchanged.
			if m, err := q.MessageByClientID(ctx, inboxdb.MessageByClientIDParams{OrganizationID: p.OrganizationID, ConversationID: id,
				ClientMessageID: pgtype.Text{String: in.ClientMessageID, Valid: true}}); err == nil {
				out = messageView(m, pgtype.Text{})
				return nil
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		body := in.Text
		var tmplName, tmplLang pgtype.Text
		if t := in.Template; t != nil {
			tmpl, err := q.GetTemplate(ctx, inboxdb.GetTemplateParams{OrganizationID: p.OrganizationID, IntegrationID: conv.IntegrationID,
				Name: t.Name, Language: t.Language})
			if errors.Is(err, pgx.ErrNoRows) || (err == nil && tmpl.Status != "approved") {
				return apperr.Field("template", "Choose an approved template. Refresh templates if you just created one.")
			}
			if err != nil {
				return err
			}
			body, err = renderTemplate(tmpl.Components, t.Params)
			if err != nil {
				return err
			}
			tmplName, tmplLang = pgtype.Text{String: t.Name, Valid: true}, pgtype.Text{String: t.Language, Valid: true}
		} else if end := windowEnd(conv.LastInboundAt); end == nil || time.Now().After(*end) {
			return ErrWindowClosed
		}
		var mediaJSON []byte
		var mediaStatus pgtype.Text
		msgID := ids.New()
		if a := in.Attachment; a != nil {
			if in.staged == uuid.Nil {
				return errors.New("conversation: attachment not staged")
			}
			msgID = in.staged
			key := storage.Key(p.OrganizationID, "media", msgID)
			mediaJSON = mustJSON(mediaRef{Key: key, MimeType: a.MimeType, Filename: validation.Clip(a.Filename, 200), Size: int64(len(a.Data))})
			mediaStatus = pgtype.Text{String: "available", Valid: true}
			body = validation.Clip(strings.TrimSpace(in.Text), 1024) // caption
		}
		var replyTo uuid.NullUUID
		if in.ReplyToID != nil {
			if m, err := q.GetMessage(ctx, inboxdb.GetMessageParams{OrganizationID: p.OrganizationID, ID: *in.ReplyToID}); err != nil || m.ConversationID != id {
				return apperr.Field("reply_to_id", "That message isn't in this conversation.")
			}
			replyTo = uuid.NullUUID{UUID: *in.ReplyToID, Valid: true}
		}
		m, err := q.InsertOutboundMessage(ctx, inboxdb.InsertOutboundMessageParams{ID: msgID, OrganizationID: p.OrganizationID, ConversationID: id,
			MessageType: msgType, Body: body, SentByMembershipID: p.Actor(), ClientMessageID: pgtype.Text{String: in.ClientMessageID, Valid: in.ClientMessageID != ""},
			TemplateName: tmplName, TemplateLanguage: tmplLang, Media: mediaJSON, MediaStatus: mediaStatus, ReplyToMessageID: replyTo,
			TemplateParams: templateParamsJSON(in.Template)})
		if err != nil {
			return err
		}
		if _, err := s.Jobs.InsertTx(ctx, tx, SendArgs{OrganizationID: p.OrganizationID, MessageID: m.ID}, nil); err != nil {
			return err
		}
		c, err := q.RecordOutbound(ctx, inboxdb.RecordOutboundParams{OrganizationID: p.OrganizationID, ID: id, Preview: preview(msgType, body, in.Attachment)})
		if err != nil {
			return err
		}
		if err := emitMessage(ctx, tx, c, m, "message.created"); err != nil {
			return err
		}
		if _, err := events.Append(ctx, tx, events.Event{OrganizationID: p.OrganizationID, Type: "message.queued", AggregateType: "conversation",
			AggregateID: id, AggregateVersion: c.Version, Data: mustJSON(map[string]any{"message_id": m.ID, "message_type": msgType})}); err != nil {
			return err
		}
		// A member's reply is the lead's first response (ADR 0008 §4).
		if conv.LeadID.Valid && !p.IsSystem() {
			if err := s.Leads.RecordResponseTx(ctx, tx, p, conv.LeadID.UUID, "WhatsApp"); err != nil {
				return err
			}
		}
		out = messageView(m, pgtype.Text{})
		return nil
	}()
	return out, err
}

// templateParamsJSON stores a template's values on the message, so the send
// job's arguments carry no personal data.
func templateParamsJSON(t *TemplateInput) []byte {
	if t == nil {
		return nil
	}
	return mustJSON(append([]string{}, t.Params...))
}

// renderTemplate fills the body's {{n}} placeholders for the stored copy and
// checks the parameter count Meta will enforce.
func renderTemplate(components []byte, params []string) (string, error) {
	var comps []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	_ = json.Unmarshal(components, &comps)
	body := ""
	for _, c := range comps {
		if strings.EqualFold(c.Type, "body") {
			body = c.Text
		}
	}
	want := len(placeholder.FindAllString(body, -1))
	if len(params) != want {
		return "", apperr.Field("template", "This template needs "+itoa(want)+" values.")
	}
	for i, v := range params {
		v = strings.TrimSpace(v)
		if v == "" || utf8.RuneCountInString(v) > 1024 || strings.ContainsAny(v, "\n\t") {
			return "", apperr.Field("template", "Template values can't be empty or contain line breaks.")
		}
		body = regexp.MustCompile(`\{\{\s*`+itoa(i+1)+`\s*\}\}`).ReplaceAllLiteralString(body, v)
	}
	return validation.Clip(body, 4096), nil
}

func itoa(n int) string { return strconv.Itoa(n) }

func preview(msgType, body string, a *Attachment) string {
	switch {
	case a != nil && body == "":
		return "📎 " + validation.Clip(a.Filename, 80)
	case body != "":
		return validation.Clip(strings.Join(strings.Fields(body), " "), 160)
	default:
		return "[" + msgType + "]"
	}
}

func emitMessage(ctx context.Context, tx pgx.Tx, c inboxdb.Conversation, m inboxdb.Message, eventType string) error {
	if err := emitConversation(ctx, tx, c, "conversation.updated", nil); err != nil {
		return err
	}
	return realtime.Emit(ctx, tx, realtime.Event{OrganizationID: c.OrganizationID, Type: eventType, ResourceType: "message", ResourceID: m.ID,
		AssignedMember: c.AssignedMembershipID, AssignedTeam: c.AssignedTeamID, Data: map[string]any{"conversation_id": c.ID, "status": m.Status}})
}

// SendArgs delivers one queued message (messages_outbound).
type SendArgs struct {
	OrganizationID uuid.UUID `json:"organization_id"`
	MessageID      uuid.UUID `json:"message_id"`
}

func (SendArgs) Kind() string { return "conversation.send" }
func (SendArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueMessagesOutbound, MaxAttempts: 6, UniqueOpts: river.UniqueOpts{ByArgs: true}}
}

type SendWorker struct {
	river.WorkerDefaults[SendArgs]
	Svc *Service
}

func (w *SendWorker) Timeout(*river.Job[SendArgs]) time.Duration { return 90 * time.Second }

func (w *SendWorker) Work(ctx context.Context, job *river.Job[SendArgs]) error {
	s, a := w.Svc, job.Args
	var out Outbound
	var skip bool
	// Claim: queued → sending. Anything else means another attempt already
	// reached an outcome, so this one must not send again.
	err := database.InTenantTx(ctx, s.Pool, a.OrganizationID, func(tx pgx.Tx) error {
		q := inboxdb.New(tx)
		m, err := q.LockMessage(ctx, inboxdb.LockMessageParams{OrganizationID: a.OrganizationID, ID: a.MessageID})
		if errors.Is(err, pgx.ErrNoRows) {
			skip = true
			return nil
		}
		if err != nil {
			return err
		}
		if m.Status == "sending" {
			// An earlier attempt claimed it and then lost track (crash,
			// timeout, failed bookkeeping): WhatsApp may already have it.
			// Never send twice; let a person decide.
			skip = true
			_, err := q.SetMessageStatus(ctx, inboxdb.SetMessageStatusParams{OrganizationID: a.OrganizationID, ID: m.ID, Status: "unknown",
				ErrorCode: pgtype.Text{String: string(UnknownOutcome), Valid: true}, At: pgtype.Timestamptz{Time: time.Now(), Valid: true}})
			return err
		}
		if m.Status != "queued" {
			skip = true
			return nil
		}
		c, err := q.GetConversation(ctx, inboxdb.GetConversationParams{OrganizationID: a.OrganizationID, ID: m.ConversationID})
		if err != nil {
			return err
		}
		if erased(c.ExternalAddress) {
			// Erasure fails queued messages; this only guards a stale claim.
			return river.JobCancel(ErrErased)
		}
		out = Outbound{OrganizationID: a.OrganizationID, IntegrationID: c.IntegrationID, PhoneNumberID: c.PhoneNumberID, To: c.ExternalAddress,
			Type: m.MessageType, Text: m.Body, TemplateName: m.TemplateName.String, TemplateLanguage: m.TemplateLanguage.String}
		if len(m.TemplateParams) > 0 {
			if err := json.Unmarshal(m.TemplateParams, &out.TemplateParams); err != nil {
				return fmt.Errorf("conversation: template params: %w", err)
			}
		}
		if m.MessageType == "template" {
			out.Text = ""
		}
		if m.ReplyToMessageID.Valid {
			if r, err := q.GetMessage(ctx, inboxdb.GetMessageParams{OrganizationID: a.OrganizationID, ID: m.ReplyToMessageID.UUID}); err == nil {
				out.ReplyToID = r.ProviderMessageID.String
			}
		}
		if len(m.Media) > 0 {
			var ref mediaRef
			if err := json.Unmarshal(m.Media, &ref); err != nil || !storage.OwnedBy(ref.Key, a.OrganizationID) {
				return errors.New("conversation: bad media reference")
			}
			rc, err := s.Store.Get(ctx, ref.Key)
			if err != nil {
				return err
			}
			out.Media, err = io.ReadAll(io.LimitReader(rc, MaxAttachmentBytes+1))
			rc.Close()
			if err != nil {
				return err
			}
			out.MimeType, out.Filename = ref.MimeType, ref.Filename
		}
		_, err = q.SetMessageStatus(ctx, inboxdb.SetMessageStatusParams{OrganizationID: a.OrganizationID, ID: m.ID, Status: "sending",
			At: pgtype.Timestamptz{Time: time.Now(), Valid: true}})
		return err
	})
	if err != nil || skip {
		return err
	}
	providerID, sendErr := s.Channel.Send(ctx, out)
	// Record the outcome even if the job's context has just run out: losing
	// it would leave the message "sending" with WhatsApp holding it.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	if sendErr != nil {
		se := classify(sendErr)
		switch se.Class {
		case Transient, RateLimited:
			if job.Attempt < job.MaxAttempts {
				// Back to queued so the retry may claim it again.
				if err := s.finish(ctx, a, "queued", "", nil); err != nil {
					return errors.Join(sendErr, err)
				}
				return sendErr
			}
			return s.finish(ctx, a, "failed", "", se)
		case AuthorizationRequired:
			if err := s.finish(ctx, a, "failed", "", se); err != nil {
				return err
			}
			return river.JobCancel(sendErr)
		case InvalidRequest:
			return s.finish(ctx, a, "failed", "", se)
		default:
			return s.finish(ctx, a, "unknown", "", se)
		}
	}
	return s.finish(ctx, a, "accepted", providerID, nil)
}

// finish records a send outcome; outcomes are never moved backwards by
// webhooks that raced ahead (statuses rank above accepted).
func (s *Service) finish(ctx context.Context, a SendArgs, status, providerID string, se *SendError) error {
	return database.InTenantTx(ctx, s.Pool, a.OrganizationID, func(tx pgx.Tx) error {
		q := inboxdb.New(tx)
		m, err := q.LockMessage(ctx, inboxdb.LockMessageParams{OrganizationID: a.OrganizationID, ID: a.MessageID})
		if err != nil {
			return err
		}
		if m.Status != "sending" && m.Status != "queued" {
			return nil
		}
		params := inboxdb.SetMessageStatusParams{OrganizationID: a.OrganizationID, ID: m.ID, Status: status,
			ProviderMessageID: pgtype.Text{String: providerID, Valid: providerID != ""}, At: pgtype.Timestamptz{Time: time.Now(), Valid: true}}
		if se != nil {
			params.ErrorCode = pgtype.Text{String: string(se.Class) + optional(":", se.Code), Valid: true}
			params.ErrorDetail = pgtype.Text{String: validation.Clip(se.Detail, 500), Valid: se.Detail != ""}
		}
		m, err = q.SetMessageStatus(ctx, params)
		if err != nil {
			return err
		}
		c, err := q.LockConversation(ctx, inboxdb.LockConversationParams{OrganizationID: a.OrganizationID, ID: m.ConversationID})
		if err != nil {
			return err
		}
		if se != nil && se.Class == AuthorizationRequired {
			conv, err := q.GetConversation(ctx, inboxdb.GetConversationParams{OrganizationID: a.OrganizationID, ID: c.ID})
			if err != nil {
				return err
			}
			if err := integration.MarkTx(ctx, tx, a.OrganizationID, conv.IntegrationID, "reauthorization_required", "WhatsApp access was revoked or expired."); err != nil {
				return err
			}
		}
		if status == "failed" || status == "unknown" {
			if _, err := events.Append(ctx, tx, events.Event{OrganizationID: a.OrganizationID, Type: "message." + status, AggregateType: "conversation",
				AggregateID: c.ID, AggregateVersion: c.Version, Data: mustJSON(map[string]any{"message_id": m.ID})}); err != nil {
				return err
			}
		}
		return realtime.Emit(ctx, tx, realtime.Event{OrganizationID: a.OrganizationID, Type: "message.updated", ResourceType: "message", ResourceID: m.ID,
			AssignedMember: c.AssignedMembershipID, AssignedTeam: c.AssignedTeamID, Data: map[string]any{"conversation_id": c.ID, "status": m.Status}})
	})
}

func optional(sep, v string) string {
	if v == "" {
		return ""
	}
	return sep + v
}

// notify writes an in-app notification and tells the recipient's stream.
func notify(ctx context.Context, tx pgx.Tx, orgID, to uuid.UUID, kind, title, body string, conversationID uuid.UUID, dedupe string) error {
	if err := acquisitiondb.New(tx).Notify(ctx, acquisitiondb.NotifyParams{ID: ids.New(), OrganizationID: orgID, RecipientMembershipID: to,
		NotificationType: kind, Title: title, Body: body, EntityType: pgtype.Text{String: "conversation", Valid: true},
		EntityID: uuid.NullUUID{UUID: conversationID, Valid: true}, DedupeKey: pgtype.Text{String: dedupe, Valid: true}}); err != nil {
		return err
	}
	return realtime.Emit(ctx, tx, realtime.Event{OrganizationID: orgID, Type: "notification.created", ResourceType: "conversation",
		ResourceID: conversationID, AudienceMember: uuid.NullUUID{UUID: to, Valid: true}})
}
