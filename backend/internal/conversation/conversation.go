// Package conversation is the unified inbox (M06, ADR 0008): conversations,
// messages, sending through a Channel and inbound processing.
package conversation

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Okemwag/rominopage/backend/internal/platform/validation"
	"strings"
	"time"

	"github.com/Okemwag/rominopage/backend/db/generated/inboxdb"
	"github.com/Okemwag/rominopage/backend/internal/audit"
	"github.com/Okemwag/rominopage/backend/internal/authorization"
	"github.com/Okemwag/rominopage/backend/internal/contact"
	"github.com/Okemwag/rominopage/backend/internal/lead"
	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/events"
	"github.com/Okemwag/rominopage/backend/internal/platform/jobs"
	"github.com/Okemwag/rominopage/backend/internal/platform/pagination"
	"github.com/Okemwag/rominopage/backend/internal/platform/storage"
	"github.com/Okemwag/rominopage/backend/internal/realtime"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
)

// ServiceWindow is WhatsApp's customer service window (ADR 0008 §7).
const ServiceWindow = 24 * time.Hour

var (
	ErrNotFound        = apperr.NotFound("Conversation not found.")
	ErrMessageNotFound = apperr.NotFound("Message not found.")
)

type Service struct {
	Pool     *pgxpool.Pool
	Leads    *lead.Service
	Contacts *contact.Service
	Jobs     jobs.Inserter
	Store    storage.Store
	Channel  Channel
	// Inbound reads inbound jobs' content from stored webhooks.
	Inbound InboundSource
}

type Conversation struct {
	ID                   uuid.UUID  `json:"id"`
	Channel              string     `json:"channel"`
	NumberID             uuid.UUID  `json:"number_id"`
	BusinessNumber       string     `json:"business_number"`
	ContactID            uuid.UUID  `json:"contact_id"`
	ContactName          string     `json:"contact_name"`
	CustomerAddress      string     `json:"customer_address"`
	LeadID               *uuid.UUID `json:"lead_id"`
	Status               string     `json:"status"`
	SnoozedUntil         *time.Time `json:"snoozed_until"`
	AssignedMembershipID *uuid.UUID `json:"assigned_membership_id"`
	AssigneeName         *string    `json:"assignee_name"`
	LastMessageAt        time.Time  `json:"last_message_at"`
	LastMessagePreview   string     `json:"last_message_preview"`
	LastMessageDirection *string    `json:"last_message_direction"`
	// WindowExpiresAt is when free-form replies stop being allowed; nil
	// means the customer hasn't written yet, so only templates can be sent.
	WindowExpiresAt *time.Time `json:"window_expires_at"`
	UnreadCount     int32      `json:"unread_count"`
	Version         int32      `json:"version"`
}

type Media struct {
	MimeType string `json:"mime_type"`
	Filename string `json:"filename,omitempty"`
	Size     int64  `json:"size,omitempty"`
	// Status: pending (downloading), available, failed.
	Status string `json:"status"`
}

type Message struct {
	ID             uuid.UUID  `json:"id"`
	ConversationID uuid.UUID  `json:"conversation_id"`
	Direction      string     `json:"direction"`
	Type           string     `json:"message_type"`
	Body           string     `json:"body"`
	Status         string     `json:"status"`
	SenderName     *string    `json:"sender_name"`
	TemplateName   *string    `json:"template_name"`
	Media          *Media     `json:"media"`
	ErrorCode      *string    `json:"error_code"`
	ErrorDetail    *string    `json:"error_detail"`
	CreatedAt      time.Time  `json:"created_at"`
	SentAt         *time.Time `json:"sent_at"`
	DeliveredAt    *time.Time `json:"delivered_at"`
	ReadAt         *time.Time `json:"read_at"`
}

// mediaRef is the JSON stored in messages.media.
type mediaRef struct {
	Key             string `json:"key,omitempty"`
	MimeType        string `json:"mime_type"`
	Filename        string `json:"filename,omitempty"`
	Size            int64  `json:"size,omitempty"`
	ProviderMediaID string `json:"provider_media_id,omitempty"`
}

func windowEnd(last pgtype.Timestamptz) *time.Time {
	if !last.Valid {
		return nil
	}
	t := last.Time.Add(ServiceWindow)
	return &t
}

func uuidPtr(u uuid.NullUUID) *uuid.UUID {
	if !u.Valid {
		return nil
	}
	return &u.UUID
}

func textPtr(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	return &t.String
}

func timePtr(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	return &t.Time
}

func messageView(m inboxdb.Message, sender pgtype.Text) Message {
	out := Message{ID: m.ID, ConversationID: m.ConversationID, Direction: m.Direction, Type: m.MessageType, Body: m.Body, Status: m.Status,
		SenderName: textPtr(sender), TemplateName: textPtr(m.TemplateName), ErrorCode: textPtr(m.ErrorCode), ErrorDetail: textPtr(m.ErrorDetail),
		CreatedAt: m.CreatedAt.Time, SentAt: timePtr(m.SentAt), DeliveredAt: timePtr(m.DeliveredAt), ReadAt: timePtr(m.ReadAt)}
	if len(m.Media) > 0 {
		var ref mediaRef
		if json.Unmarshal(m.Media, &ref) == nil {
			out.Media = &Media{MimeType: ref.MimeType, Filename: ref.Filename, Size: ref.Size, Status: m.MediaStatus.String}
		}
	}
	return out
}

// access loads a conversation the principal may act on with perm. Holders
// of conversation.assign also reach unassigned conversations.
func access(ctx context.Context, tx pgx.Tx, p authorization.Principal, id uuid.UUID, perm string) (inboxdb.GetConversationRow, error) {
	vis, err := authorization.VisibilityFor(ctx, tx, p, perm)
	if err != nil {
		return inboxdb.GetConversationRow{}, err
	}
	row, err := inboxdb.New(tx).GetConversation(ctx, inboxdb.GetConversationParams{OrganizationID: p.OrganizationID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return row, ErrNotFound
	}
	if err != nil {
		return row, err
	}
	unassigned := !row.AssignedMembershipID.Valid && !row.AssignedTeamID.Valid
	if !vis.Allows(row.AssignedMembershipID, row.AssignedTeamID) && !(unassigned && p.Can(authorization.ConversationAssign)) {
		return row, ErrNotFound
	}
	return row, nil
}

// lockConversation holds the row until commit so a version check stays true.
func lockConversation(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID) error {
	_, err := inboxdb.New(tx).LockConversation(ctx, inboxdb.LockConversationParams{OrganizationID: orgID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func conversationView(r inboxdb.GetConversationRow) Conversation {
	return Conversation{ID: r.ID, Channel: r.Channel, NumberID: r.NumberID, BusinessNumber: r.DisplayPhoneNumber, ContactID: r.ContactID,
		ContactName: r.ContactName, CustomerAddress: customerAddress(r.ExternalAddress), LeadID: uuidPtr(r.LeadID), Status: r.Status,
		SnoozedUntil: timePtr(r.SnoozedUntil), AssignedMembershipID: uuidPtr(r.AssignedMembershipID), AssigneeName: textPtr(r.AssigneeName),
		LastMessageAt: r.LastMessageAt.Time, LastMessagePreview: r.LastMessagePreview, LastMessageDirection: textPtr(r.LastMessageDirection),
		WindowExpiresAt: windowEnd(r.LastInboundAt), UnreadCount: r.UnreadCount, Version: r.Version}
}

type ListFilter struct {
	// View: "active" (default: open and pending), "resolved", "snoozed", "all".
	View       string
	Mine       bool
	Unassigned bool
	Unread     bool
	ContactID  *uuid.UUID
	Query      string
}

const ListCursor = "conversations"

func (s *Service) List(ctx context.Context, p authorization.Principal, f ListFilter, page pagination.Params) ([]Conversation, string, error) {
	out := []Conversation{}
	next := ""
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		vis, err := authorization.VisibilityFor(ctx, tx, p, authorization.ConversationRead)
		if err != nil {
			return err
		}
		params := inboxdb.ListConversationsParams{OrganizationID: p.OrganizationID, AllVisible: vis.All, MemberIds: vis.MembershipIDs,
			TeamIds: vis.TeamIDs, IncludeUnassigned: p.Can(authorization.ConversationAssign), Unassigned: f.Unassigned, Unread: f.Unread,
			RowLimit: int32(page.Limit + 1)}
		switch f.View {
		case "", "active":
			params.ActiveOnly = true
		case "resolved", "snoozed":
			params.Status = pgtype.Text{String: f.View, Valid: true}
		case "all":
		default:
			return apperr.Field("view", "Use active, resolved, snoozed or all.")
		}
		if f.Mine {
			params.Assignee = uuid.NullUUID{UUID: p.MembershipID, Valid: true}
		}
		if f.ContactID != nil {
			params.ContactID = uuid.NullUUID{UUID: *f.ContactID, Valid: true}
		}
		if q := strings.TrimSpace(f.Query); q != "" {
			q = numberQuery(q)
			params.Q = pgtype.Text{String: escapeLike(validation.Clip(q, 100)), Valid: true}
		}
		if page.Cursor != nil {
			params.AfterAt = pgtype.Timestamptz{Time: page.Cursor.At, Valid: true}
			params.AfterID = uuid.NullUUID{UUID: page.Cursor.ID, Valid: true}
		}
		rows, err := inboxdb.New(tx).ListConversations(ctx, params)
		if err != nil {
			return err
		}
		if len(rows) > page.Limit {
			rows = rows[:page.Limit]
			last := rows[len(rows)-1]
			next = pagination.Encode(pagination.Cursor{Kind: ListCursor, At: last.LastMessageAt.Time, ID: last.ID})
		}
		for _, r := range rows {
			out = append(out, Conversation{ID: r.ID, Channel: r.Channel, NumberID: r.NumberID, BusinessNumber: r.DisplayPhoneNumber,
				ContactID: r.ContactID, ContactName: r.ContactName, CustomerAddress: customerAddress(r.ExternalAddress), LeadID: uuidPtr(r.LeadID),
				Status: r.Status, SnoozedUntil: timePtr(r.SnoozedUntil), AssignedMembershipID: uuidPtr(r.AssignedMembershipID),
				AssigneeName: textPtr(r.AssigneeName), LastMessageAt: r.LastMessageAt.Time, LastMessagePreview: r.LastMessagePreview,
				LastMessageDirection: textPtr(r.LastMessageDirection), WindowExpiresAt: windowEnd(r.LastInboundAt), UnreadCount: r.UnreadCount,
				Version: r.Version})
		}
		return nil
	})
	return out, next, err
}

func (s *Service) Get(ctx context.Context, p authorization.Principal, id uuid.UUID) (Conversation, error) {
	var out Conversation
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		row, err := access(ctx, tx, p, id, authorization.ConversationRead)
		out = conversationView(row)
		return err
	})
	return out, err
}

const MessagesCursor = "messages"

// Messages lists a thread newest first; the cursor pages back in time.
func (s *Service) Messages(ctx context.Context, p authorization.Principal, id uuid.UUID, page pagination.Params) ([]Message, string, error) {
	out := []Message{}
	next := ""
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		if _, err := access(ctx, tx, p, id, authorization.ConversationRead); err != nil {
			return err
		}
		params := inboxdb.ListMessagesParams{OrganizationID: p.OrganizationID, ConversationID: id, RowLimit: int32(page.Limit + 1)}
		if page.Cursor != nil {
			params.BeforeAt = pgtype.Timestamptz{Time: page.Cursor.At, Valid: true}
			params.BeforeID = uuid.NullUUID{UUID: page.Cursor.ID, Valid: true}
		}
		rows, err := inboxdb.New(tx).ListMessages(ctx, params)
		if err != nil {
			return err
		}
		if len(rows) > page.Limit {
			rows = rows[:page.Limit]
			last := rows[len(rows)-1]
			next = pagination.Encode(pagination.Cursor{Kind: MessagesCursor, At: last.CreatedAt.Time, ID: last.ID})
		}
		for _, r := range rows {
			out = append(out, messageView(inboxdb.Message{ID: r.ID, OrganizationID: r.OrganizationID, ConversationID: r.ConversationID,
				Direction: r.Direction, MessageType: r.MessageType, Body: r.Body, Status: r.Status, ProviderMessageID: r.ProviderMessageID,
				SentByMembershipID: r.SentByMembershipID, TemplateName: r.TemplateName, Media: r.Media, MediaStatus: r.MediaStatus,
				ErrorCode: r.ErrorCode, ErrorDetail: r.ErrorDetail, CreatedAt: r.CreatedAt, SentAt: r.SentAt, DeliveredAt: r.DeliveredAt,
				ReadAt: r.ReadAt}, r.SenderName))
		}
		return nil
	})
	return out, next, err
}

// emitConversation tells streams that may see c that it changed.
func emitConversation(ctx context.Context, tx pgx.Tx, c inboxdb.Conversation, eventType string, data map[string]any) error {
	return realtime.Emit(ctx, tx, realtime.Event{OrganizationID: c.OrganizationID, Type: eventType, ResourceType: "conversation",
		ResourceID: c.ID, AssignedMember: c.AssignedMembershipID, AssignedTeam: c.AssignedTeamID, Data: data})
}

type AssignInput struct {
	MembershipID    *uuid.UUID `json:"membership_id"`
	ExpectedVersion int32      `json:"expected_version" validate:"required,min=1"`
}

// Assign hands a conversation to a member, or clears it (conversation.assign).
func (s *Service) Assign(ctx context.Context, p authorization.Principal, id uuid.UUID, in AssignInput) (Conversation, error) {
	if err := p.Require(authorization.ConversationAssign); err != nil {
		return Conversation{}, err
	}
	var out Conversation
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		// The current assignee must be within the member's assign scope, not
		// just their read scope; the lock makes the version check hold.
		if err := lockConversation(ctx, tx, p.OrganizationID, id); err != nil {
			return err
		}
		before, err := access(ctx, tx, p, id, authorization.ConversationAssign)
		if err != nil {
			return err
		}
		if before.Version != in.ExpectedVersion {
			return apperr.VersionConflict
		}
		if err := contact.CheckOwner(ctx, tx, p, authorization.ConversationAssign, in.MembershipID, nil); err != nil {
			return err
		}
		member := uuid.NullUUID{}
		if in.MembershipID != nil {
			member = uuid.NullUUID{UUID: *in.MembershipID, Valid: true}
		}
		q := inboxdb.New(tx)
		row, err := q.AssignConversation(ctx, inboxdb.AssignConversationParams{OrganizationID: p.OrganizationID, ID: id, MembershipID: member})
		if err != nil {
			return err
		}
		// Both the old and the new assignee's streams hear about it.
		if before.AssignedMembershipID.Valid && before.AssignedMembershipID != member {
			if err := realtime.Emit(ctx, tx, realtime.Event{OrganizationID: p.OrganizationID, Type: "conversation.updated", ResourceType: "conversation",
				ResourceID: id, AudienceMember: before.AssignedMembershipID}); err != nil {
				return err
			}
		}
		if err := emitConversation(ctx, tx, row, "conversation.updated", nil); err != nil {
			return err
		}
		if _, err := events.Append(ctx, tx, events.Event{OrganizationID: p.OrganizationID, Type: "conversation.assigned", AggregateType: "conversation",
			AggregateID: id, AggregateVersion: row.Version, Data: mustJSON(map[string]any{"previous_membership_id": before.AssignedMembershipID, "membership_id": member})}); err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Entry{OrganizationID: p.OrganizationID, ActorType: audit.ActorUser, ActorID: p.UserID,
			Action: "conversation.assigned", ResourceType: "conversation", ResourceID: id}); err != nil {
			return err
		}
		if member.Valid && member.UUID != p.MembershipID {
			if err := notify(ctx, tx, p.OrganizationID, member.UUID, "conversation.assigned", "Conversation assigned to you",
				"A WhatsApp conversation with "+before.ContactName+" is now yours.", id, "assigned:"+id.String()+":"+row.UpdatedAt.Time.Format(time.RFC3339Nano)); err != nil {
				return err
			}
		}
		full, err := q.GetConversation(ctx, inboxdb.GetConversationParams{OrganizationID: p.OrganizationID, ID: id})
		out = conversationView(full)
		return err
	})
	return out, err
}

type StatusInput struct {
	Status          string     `json:"status" validate:"required,oneof=open pending_customer pending_internal snoozed resolved"`
	SnoozedUntil    *time.Time `json:"snoozed_until"`
	ExpectedVersion int32      `json:"expected_version" validate:"required,min=1"`
}

// SetStatus resolves, reopens or snoozes a conversation (conversation.reply).
func (s *Service) SetStatus(ctx context.Context, p authorization.Principal, id uuid.UUID, in StatusInput) (Conversation, error) {
	var until pgtype.Timestamptz
	if in.Status == "snoozed" {
		if in.SnoozedUntil == nil || in.SnoozedUntil.Before(time.Now().Add(time.Minute)) || in.SnoozedUntil.After(time.Now().AddDate(0, 3, 0)) {
			return Conversation{}, apperr.Field("snoozed_until", "Choose a time between a minute and three months from now.")
		}
		until = pgtype.Timestamptz{Time: in.SnoozedUntil.Truncate(time.Second), Valid: true}
	}
	var out Conversation
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		if err := lockConversation(ctx, tx, p.OrganizationID, id); err != nil {
			return err
		}
		before, err := access(ctx, tx, p, id, authorization.ConversationReply)
		if err != nil {
			return err
		}
		if before.Version != in.ExpectedVersion {
			return apperr.VersionConflict
		}
		q := inboxdb.New(tx)
		row, err := q.SetConversationStatus(ctx, inboxdb.SetConversationStatusParams{OrganizationID: p.OrganizationID, ID: id, Status: in.Status, SnoozedUntil: until})
		if err != nil {
			return err
		}
		if until.Valid && s.Jobs != nil {
			if _, err := s.Jobs.InsertTx(ctx, tx, WakeArgs{OrganizationID: p.OrganizationID, ConversationID: id, At: until.Time.Unix()},
				&river.InsertOpts{ScheduledAt: until.Time}); err != nil {
				return err
			}
		}
		if err := emitConversation(ctx, tx, row, "conversation.updated", nil); err != nil {
			return err
		}
		if _, err := events.Append(ctx, tx, events.Event{OrganizationID: p.OrganizationID, Type: "conversation.status_changed", AggregateType: "conversation",
			AggregateID: id, AggregateVersion: row.Version, Data: mustJSON(map[string]any{"from": before.Status, "to": in.Status})}); err != nil {
			return err
		}
		full, err := q.GetConversation(ctx, inboxdb.GetConversationParams{OrganizationID: p.OrganizationID, ID: id})
		out = conversationView(full)
		return err
	})
	return out, err
}

// MarkRead clears the unread count when someone opens the thread.
func (s *Service) MarkRead(ctx context.Context, p authorization.Principal, id uuid.UUID) error {
	return database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		if _, err := access(ctx, tx, p, id, authorization.ConversationRead); err != nil {
			return err
		}
		row, err := inboxdb.New(tx).MarkConversationRead(ctx, inboxdb.MarkConversationReadParams{OrganizationID: p.OrganizationID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // already read
		}
		if err != nil {
			return err
		}
		return emitConversation(ctx, tx, row, "conversation.updated", nil)
	})
}

type Counts struct {
	UnreadMine       int32 `json:"unread_mine"`
	UnreadUnassigned int32 `json:"unread_unassigned"`
}

// Counts feeds the sidebar badge.
func (s *Service) Counts(ctx context.Context, p authorization.Principal) (Counts, error) {
	var out Counts
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		if err := p.Require(authorization.ConversationRead); err != nil {
			return err
		}
		r, err := inboxdb.New(tx).UnreadCounts(ctx, inboxdb.UnreadCountsParams{OrganizationID: p.OrganizationID, MembershipID: p.MembershipID})
		if err != nil {
			return err
		}
		out.UnreadMine = r.Mine
		if p.Can(authorization.ConversationAssign) {
			out.UnreadUnassigned = r.Unassigned
		}
		return nil
	})
	return out, err
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

// customerAddress shows the WhatsApp number in E.164, or nothing once erased.
func customerAddress(a string) string {
	if erased(a) {
		return ""
	}
	return "+" + a
}

// escapeLike makes % and _ in a search literal (backslash is LIKE's default
// escape character).
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// numberQuery turns a typed phone number into the stored digits:
// "+254 711-222 333" and "(0711) 222333" both find 254711222333 (a local
// leading 0 is dropped). Anything else is returned as typed.
func numberQuery(q string) string {
	digits := strings.Map(func(r rune) rune {
		switch r {
		case '+', ' ', '-', '(', ')', '.':
			return -1
		}
		return r
	}, q)
	if digits == "" || strings.Trim(digits, "0123456789") != "" {
		return q
	}
	if len(digits) > 1 && digits[0] == '0' {
		digits = digits[1:]
	}
	return digits
}
