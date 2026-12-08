package whatsapp

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Okemwag/rominopage/backend/db/generated/acquisitiondb"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Okemwag/rominopage/backend/internal/conversation"
	"github.com/Okemwag/rominopage/backend/internal/integration"
	"github.com/Okemwag/rominopage/backend/internal/integration/meta"
	"github.com/Okemwag/rominopage/backend/internal/platform/jobs"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
)

// WebhookProvider verifies Cloud API webhooks (signed with the Meta app
// secret) and routes them by phone_number_id (ADR 0008 §1).
type WebhookProvider struct {
	AppSecret   string
	VerifyToken string
}

func (WebhookProvider) Name() string { return "whatsapp" }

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
	if !meta.VerifySignature(p.AppSecret, body, r.Header.Get("X-Hub-Signature-256")) {
		return errors.New("bad or missing X-Hub-Signature-256")
	}
	return nil
}

type media struct {
	ID       string `json:"id"`
	MimeType string `json:"mime_type"`
	Caption  string `json:"caption"`
	Filename string `json:"filename"`
}

type rawMessage struct {
	From      string `json:"from"`
	ID        string `json:"id"`
	Timestamp string `json:"timestamp"`
	Type      string `json:"type"`
	Text      struct {
		Body string `json:"body"`
	} `json:"text"`
	Context struct {
		ID string `json:"id"`
	} `json:"context"`
	Image    *media `json:"image"`
	Document *media `json:"document"`
	Audio    *media `json:"audio"`
	Video    *media `json:"video"`
	Sticker  *media `json:"sticker"`
	Location *struct {
		Latitude  float64 `json:"latitude"`
		Longitude float64 `json:"longitude"`
		Name      string  `json:"name"`
		Address   string  `json:"address"`
	} `json:"location"`
	Button *struct {
		Text string `json:"text"`
	} `json:"button"`
	Interactive *struct {
		ButtonReply *struct {
			Title string `json:"title"`
		} `json:"button_reply"`
		ListReply *struct {
			Title string `json:"title"`
		} `json:"list_reply"`
	} `json:"interactive"`
	Reaction *struct {
		Emoji string `json:"emoji"`
	} `json:"reaction"`
	Contacts []struct {
		Name struct {
			FormattedName string `json:"formatted_name"`
		} `json:"name"`
	} `json:"contacts"`
}

type rawStatus struct {
	ID        string `json:"id"`
	Status    string `json:"status"`
	Timestamp string `json:"timestamp"`
	Errors    []struct {
		Code      int    `json:"code"`
		Title     string `json:"title"`
		Message   string `json:"message"`
		ErrorData struct {
			Details string `json:"details"`
		} `json:"error_data"`
	} `json:"errors"`
}

type payload struct {
	Object string `json:"object"`
	Entry  []struct {
		// The WhatsApp Business Account ID.
		ID      string      `json:"id"`
		Changes []rawChange `json:"changes"`
	} `json:"entry"`
}

type rawChange struct {
	Field string `json:"field"`
	Value struct {
		Metadata struct {
			PhoneNumberID string `json:"phone_number_id"`
		} `json:"metadata"`
		Contacts []struct {
			WaID    string `json:"wa_id"`
			Profile struct {
				Name string `json:"name"`
			} `json:"profile"`
		} `json:"contacts"`
		Messages []rawMessage `json:"messages"`
		Statuses []rawStatus  `json:"statuses"`
	} `json:"value"`
}

func unix(s string) time.Time {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n <= 0 {
		return time.Time{}
	}
	return time.Unix(n, 0).UTC()
}

// change is one "messages" change of a webhook, in the inbox's terms.
type change struct {
	PhoneNumberID string
	Messages      []conversation.InboundMessage
	Statuses      []conversation.StatusUpdate
}

// changes lists every change of a payload in order; position i is the
// reference inbound jobs use. Changes the inbox doesn't use stay as zero
// values so positions don't shift.
func changes(body []byte) ([]change, error) {
	var pl payload
	if err := json.Unmarshal(body, &pl); err != nil {
		return nil, err
	}
	var out []change
	if pl.Object != "whatsapp_business_account" {
		return out, nil
	}
	for _, e := range pl.Entry {
		for _, c := range e.Changes {
			v := c.Value
			if c.Field != "messages" || v.Metadata.PhoneNumberID == "" || (len(v.Messages) == 0 && len(v.Statuses) == 0) {
				out = append(out, change{})
				continue
			}
			names := map[string]string{}
			for _, ct := range v.Contacts {
				names[ct.WaID] = ct.Profile.Name
			}
			ch := change{PhoneNumberID: v.Metadata.PhoneNumberID}
			for _, m := range v.Messages {
				ch.Messages = append(ch.Messages, translate(m, names[m.From]))
			}
			for _, s := range v.Statuses {
				st := conversation.StatusUpdate{ProviderID: s.ID, Status: s.Status, Timestamp: unix(s.Timestamp)}
				if len(s.Errors) > 0 {
					st.ErrorCode = strconv.Itoa(s.Errors[0].Code)
					st.ErrorClass = receiptClass(s.Errors[0].Code)
					st.ErrorDetail = firstNonEmpty(s.Errors[0].ErrorData.Details, s.Errors[0].Message, s.Errors[0].Title)
				}
				ch.Statuses = append(ch.Statuses, st)
			}
			out = append(out, ch)
		}
	}
	return out, nil
}

// Process routes each change to the organizations owning the number. The
// jobs carry only a reference to the stored webhook: message text and
// phone numbers stay out of job arguments.
func (p WebhookProvider) Process(ctx context.Context, tx pgx.Tx, ins jobs.Inserter, inboxID uuid.UUID, body []byte) error {
	list, err := changes(body)
	if err != nil {
		return river.JobCancel(fmt.Errorf("whatsapp webhook: %w", err))
	}
	if err := syncOnTemplateChange(ctx, tx, ins, body); err != nil {
		return err
	}
	for i, ch := range list {
		if ch.PhoneNumberID == "" {
			continue
		}
		routes, err := integration.RouteOrgs(ctx, tx, provider, ch.PhoneNumberID)
		if err != nil {
			return err
		}
		for _, r := range routes {
			a := conversation.InboundArgs{OrganizationID: r.OrganizationID, InboxID: inboxID, Change: i}
			if _, err := ins.InsertTx(ctx, tx, a, nil); err != nil {
				return err
			}
		}
	}
	return nil
}

// InboundSource reads an inbound job's change back from the stored webhook.
type InboundSource struct {
	Pool *pgxpool.Pool
}

func (s InboundSource) Load(ctx context.Context, a conversation.InboundArgs) (conversation.InboundChange, error) {
	body, err := acquisitiondb.New(s.Pool).WebhookPayload(ctx, acquisitiondb.WebhookPayloadParams{ID: a.InboxID, Provider: provider})
	if errors.Is(err, pgx.ErrNoRows) {
		// Purged (kept 7 days): nothing left to process.
		return conversation.InboundChange{}, river.JobCancel(fmt.Errorf("whatsapp webhook %s no longer stored", a.InboxID))
	}
	if err != nil {
		return conversation.InboundChange{}, err
	}
	list, err := changes(body)
	if err != nil {
		return conversation.InboundChange{}, river.JobCancel(err)
	}
	if a.Change < 0 || a.Change >= len(list) || list[a.Change].PhoneNumberID == "" {
		return conversation.InboundChange{}, river.JobCancel(fmt.Errorf("whatsapp webhook %s has no change %d", a.InboxID, a.Change))
	}
	ch := list[a.Change]
	return conversation.InboundChange{PhoneNumberID: ch.PhoneNumberID, Messages: ch.Messages, Statuses: ch.Statuses}, nil
}

// translate turns a Cloud API message into the inbox's provider-neutral form.
func translate(m rawMessage, profileName string) conversation.InboundMessage {
	in := conversation.InboundMessage{ProviderID: m.ID, From: m.From, ProfileName: profileName, Timestamp: unix(m.Timestamp),
		Type: m.Type, Text: m.Text.Body, ReplyToID: m.Context.ID}
	attach := func(md *media) {
		if md != nil {
			in.MediaID, in.MimeType, in.Filename = md.ID, md.MimeType, md.Filename
			if md.Caption != "" {
				in.Text = md.Caption
			}
		}
	}
	switch m.Type {
	case "image":
		attach(m.Image)
	case "document":
		attach(m.Document)
	case "audio":
		attach(m.Audio)
	case "video":
		attach(m.Video)
	case "sticker":
		attach(m.Sticker)
	case "location":
		if l := m.Location; l != nil {
			in.Text = strings.TrimSpace(fmt.Sprintf("📍 %s %s https://maps.google.com/?q=%f,%f", l.Name, l.Address, l.Latitude, l.Longitude))
		}
	case "button":
		in.Type = "interactive"
		if m.Button != nil {
			in.Text = m.Button.Text
		}
	case "interactive":
		if i := m.Interactive; i != nil {
			if i.ButtonReply != nil {
				in.Text = i.ButtonReply.Title
			} else if i.ListReply != nil {
				in.Text = i.ListReply.Title
			}
		}
	case "reaction":
		if m.Reaction != nil {
			in.Text = "Reacted " + m.Reaction.Emoji
		}
	case "contacts":
		var names []string
		for _, c := range m.Contacts {
			names = append(names, c.Name.FormattedName)
		}
		in.Text = "Shared contact: " + strings.Join(names, ", ")
	}
	return in
}

// receiptClass classifies the error code of a failed delivery receipt with
// the same rules as a refused send (a receipt has no HTTP status).
func receiptClass(code int) conversation.Class {
	return classify(&meta.Error{Code: code}).Class
}

// templateFields are account changes that alter what templates can be sent.
var templateFields = map[string]bool{
	"message_template_status_update": true, "message_template_quality_update": true, "template_category_update": true,
}

// syncOnTemplateChange refreshes the templates of the workspace owning the
// account when Meta reports a template change (the event itself is only a
// trigger; the sync reads the authoritative list).
func syncOnTemplateChange(ctx context.Context, tx pgx.Tx, ins jobs.Inserter, body []byte) error {
	var pl payload
	if err := json.Unmarshal(body, &pl); err != nil || pl.Object != "whatsapp_business_account" {
		return nil
	}
	for _, e := range pl.Entry {
		if e.ID == "" || !slices.ContainsFunc(e.Changes, func(c rawChange) bool { return templateFields[c.Field] }) {
			continue
		}
		routes, err := integration.RouteOrgs(ctx, tx, provider, wabaRoute(e.ID))
		if err != nil {
			return err
		}
		for _, r := range routes {
			args, opts := syncSoon(r.OrganizationID, time.Now())
			if _, err := ins.InsertTx(ctx, tx, args, opts); err != nil {
				return err
			}
		}
	}
	return nil
}
