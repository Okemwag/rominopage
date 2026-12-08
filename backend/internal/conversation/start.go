package conversation

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"strings"

	"github.com/Okemwag/rominopage/backend/db/generated/inboxdb"
	"github.com/Okemwag/rominopage/backend/internal/authorization"
	"github.com/Okemwag/rominopage/backend/internal/contact"
	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/events"
	"github.com/Okemwag/rominopage/backend/internal/platform/ids"
	"github.com/Okemwag/rominopage/backend/internal/platform/storage"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// Template is an approved message template as the composer shows it.
type Template struct {
	Name     string `json:"name"`
	Language string `json:"language"`
	Category string `json:"category"`
	Status   string `json:"status"`
	Body     string `json:"body"`
	// Params is how many {{n}} values the body needs.
	Params int `json:"params"`
}

var bodyParam = regexp.MustCompile(`\{\{\s*\d+\s*\}\}`)

func TemplateOf(t inboxdb.MessageTemplate) Template {
	v := Template{Name: t.Name, Language: t.Language, Category: t.Category, Status: t.Status}
	var comps []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	_ = json.Unmarshal(t.Components, &comps)
	for _, c := range comps {
		if strings.EqualFold(c.Type, "body") {
			v.Body = c.Text
			v.Params = len(bodyParam.FindAllString(c.Text, -1))
		}
	}
	return v
}

// Templates lists the approved templates usable in a conversation.
func (s *Service) Templates(ctx context.Context, p authorization.Principal, id uuid.UUID) ([]Template, error) {
	out := []Template{}
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		conv, err := access(ctx, tx, p, id, authorization.ConversationReply)
		if err != nil {
			return err
		}
		rows, err := inboxdb.New(tx).ListTemplates(ctx, inboxdb.ListTemplatesParams{OrganizationID: p.OrganizationID, IntegrationID: conv.IntegrationID, ApprovedOnly: true})
		for _, r := range rows {
			out = append(out, TemplateOf(r))
		}
		return err
	})
	return out, err
}

// NumberTemplates are the approved templates of one connected number.
type NumberTemplates struct {
	NumberID       uuid.UUID  `json:"number_id"`
	BusinessNumber string     `json:"business_number"`
	VerifiedName   string     `json:"verified_name"`
	Templates      []Template `json:"templates"`
}

// StartOptions lists connected numbers and their approved templates, for
// messaging a contact first (conversation.reply).
func (s *Service) StartOptions(ctx context.Context, p authorization.Principal) ([]NumberTemplates, error) {
	if err := p.Require(authorization.ConversationReply); err != nil {
		return nil, err
	}
	out := []NumberTemplates{}
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		q := inboxdb.New(tx)
		nums, err := q.ListNumbers(ctx, p.OrganizationID)
		if err != nil {
			return err
		}
		for _, n := range nums {
			if !n.Active {
				continue
			}
			rows, err := q.ListTemplates(ctx, inboxdb.ListTemplatesParams{OrganizationID: p.OrganizationID, IntegrationID: n.IntegrationID, ApprovedOnly: true})
			if err != nil {
				return err
			}
			nt := NumberTemplates{NumberID: n.ID, BusinessNumber: n.DisplayPhoneNumber, VerifiedName: n.VerifiedName, Templates: []Template{}}
			for _, r := range rows {
				nt.Templates = append(nt.Templates, TemplateOf(r))
			}
			out = append(out, nt)
		}
		return nil
	})
	return out, err
}

type StartInput struct {
	ContactID uuid.UUID `json:"contact_id" validate:"required"`
	// NumberID picks the business number; optional with only one connected.
	NumberID *uuid.UUID     `json:"number_id"`
	Template *TemplateInput `json:"template" validate:"required"`
	// ClientMessageID makes a retried start idempotent.
	ClientMessageID string `json:"client_message_id" validate:"omitempty,min=8,max=100"`
}

type StartResult struct {
	Conversation Conversation `json:"conversation"`
	Message      Message      `json:"message"`
}

// Start messages a contact first, with a template (business-initiated
// conversations need one). An existing conversation with that number is
// reused; a new one is assigned to the member who started it.
func (s *Service) Start(ctx context.Context, p authorization.Principal, in StartInput) (StartResult, error) {
	if err := p.Require(authorization.ConversationReply); err != nil {
		return StartResult{}, err
	}
	var out StartResult
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		ct, err := contact.AccessibleTx(ctx, tx, p, in.ContactID)
		if err != nil {
			return err
		}
		q := inboxdb.New(tx)
		addr, err := q.ContactAddress(ctx, inboxdb.ContactAddressParams{OrganizationID: p.OrganizationID, ContactID: ct.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.Field("contact_id", "Add a WhatsApp or phone number to this contact first.")
		}
		if err != nil {
			return err
		}
		addr = strings.TrimPrefix(addr, "+")
		if !digitsOnly(addr) {
			return apperr.Field("contact_id", "This contact's number can't be used on WhatsApp.")
		}
		number, err := s.pickNumber(ctx, q, p.OrganizationID, in.NumberID)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", p.OrganizationID.String()+"|wa|"+addr); err != nil {
			return err
		}
		conv, err := q.ConversationByAddress(ctx, inboxdb.ConversationByAddressParams{OrganizationID: p.OrganizationID, NumberID: number.ID, ExternalAddress: addr})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			var leadID uuid.NullUUID
			if l, err := q.OpenLeadForContact(ctx, inboxdb.OpenLeadForContactParams{OrganizationID: p.OrganizationID, ContactID: ct.ID}); err == nil {
				leadID = uuid.NullUUID{UUID: l.ID, Valid: true}
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			if conv, err = q.InsertConversation(ctx, inboxdb.InsertConversationParams{ID: ids.New(), OrganizationID: p.OrganizationID, NumberID: number.ID,
				ContactID: ct.ID, ExternalAddress: addr, LeadID: leadID, AssignedMembershipID: p.Actor()}); err != nil {
				return err
			}
			if _, err := events.Append(ctx, tx, events.Event{OrganizationID: p.OrganizationID, Type: "conversation.started", AggregateType: "conversation",
				AggregateID: conv.ID, AggregateVersion: conv.Version, Data: mustJSON(map[string]any{"channel": "whatsapp", "contact_id": ct.ID, "initiated_by": "business"})}); err != nil {
				return err
			}
		case err != nil:
			return err
		}
		msg, err := s.sendTx(ctx, tx, p, conv.ID, SendInput{Template: in.Template, ClientMessageID: in.ClientMessageID}, "template")
		if err != nil {
			return err
		}
		full, err := q.GetConversation(ctx, inboxdb.GetConversationParams{OrganizationID: p.OrganizationID, ID: conv.ID})
		out = StartResult{Conversation: conversationView(full), Message: msg}
		return err
	})
	return out, err
}

func (s *Service) pickNumber(ctx context.Context, q *inboxdb.Queries, orgID uuid.UUID, id *uuid.UUID) (inboxdb.WhatsappNumber, error) {
	if id != nil {
		n, err := q.GetNumber(ctx, inboxdb.GetNumberParams{OrganizationID: orgID, ID: *id})
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && !n.Active) {
			return n, apperr.Field("number_id", "Choose a connected WhatsApp number.")
		}
		return n, err
	}
	nums, err := q.ListNumbers(ctx, orgID)
	if err != nil {
		return inboxdb.WhatsappNumber{}, err
	}
	var active []inboxdb.WhatsappNumber
	for _, n := range nums {
		if n.Active {
			active = append(active, n)
		}
	}
	switch len(active) {
	case 0:
		return inboxdb.WhatsappNumber{}, apperr.New(409, "INTEGRATION_DISCONNECTED", "Connect a WhatsApp number in Settings first.")
	case 1:
		return active[0], nil
	}
	return inboxdb.WhatsappNumber{}, apperr.Field("number_id", "Choose which WhatsApp number to send from.")
}

// MediaFile is an attachment ready to stream to a member.
type MediaFile struct {
	Body     io.ReadCloser
	MimeType string
	Filename string
	Size     int64
}

// Media opens a message's stored attachment after the access check.
func (s *Service) Media(ctx context.Context, p authorization.Principal, conversationID, messageID uuid.UUID) (MediaFile, error) {
	var ref mediaRef
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		if _, err := access(ctx, tx, p, conversationID, authorization.ConversationRead); err != nil {
			return err
		}
		m, err := inboxdb.New(tx).GetMessage(ctx, inboxdb.GetMessageParams{OrganizationID: p.OrganizationID, ID: messageID})
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && m.ConversationID != conversationID) {
			return ErrMessageNotFound
		}
		if err != nil {
			return err
		}
		if m.MediaStatus != (pgtype.Text{String: "available", Valid: true}) || json.Unmarshal(m.Media, &ref) != nil || !storage.OwnedBy(ref.Key, p.OrganizationID) {
			return apperr.NotFound("This attachment isn't available.")
		}
		return nil
	})
	if err != nil {
		return MediaFile{}, err
	}
	body, err := s.Store.Get(ctx, ref.Key)
	if errors.Is(err, storage.ErrNotFound) {
		return MediaFile{}, apperr.NotFound("This attachment isn't available.")
	}
	return MediaFile{Body: body, MimeType: ref.MimeType, Filename: ref.Filename, Size: ref.Size}, err
}
