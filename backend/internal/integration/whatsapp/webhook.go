package whatsapp

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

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
		Changes []struct {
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
		} `json:"changes"`
	} `json:"entry"`
}

func unix(s string) time.Time {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n <= 0 {
		return time.Time{}
	}
	return time.Unix(n, 0).UTC()
}

// Process routes each change to the organizations owning the number.
func (p WebhookProvider) Process(ctx context.Context, tx pgx.Tx, ins jobs.Inserter, body []byte) error {
	var pl payload
	if err := json.Unmarshal(body, &pl); err != nil {
		return river.JobCancel(fmt.Errorf("whatsapp webhook: %w", err))
	}
	if pl.Object != "whatsapp_business_account" {
		return nil
	}
	for _, e := range pl.Entry {
		for _, c := range e.Changes {
			v := c.Value
			if c.Field != "messages" || v.Metadata.PhoneNumberID == "" || (len(v.Messages) == 0 && len(v.Statuses) == 0) {
				continue
			}
			names := map[string]string{}
			for _, ct := range v.Contacts {
				names[ct.WaID] = ct.Profile.Name
			}
			args := conversation.InboundArgs{PhoneNumberID: v.Metadata.PhoneNumberID}
			for _, m := range v.Messages {
				args.Messages = append(args.Messages, translate(m, names[m.From]))
			}
			for _, s := range v.Statuses {
				st := conversation.StatusUpdate{ProviderID: s.ID, Status: s.Status, Timestamp: unix(s.Timestamp)}
				if len(s.Errors) > 0 {
					st.ErrorCode = strconv.Itoa(s.Errors[0].Code)
					st.ErrorDetail = firstNonEmpty(s.Errors[0].ErrorData.Details, s.Errors[0].Message, s.Errors[0].Title)
				}
				args.Statuses = append(args.Statuses, st)
			}
			routes, err := integration.RouteOrgs(ctx, tx, provider, v.Metadata.PhoneNumberID)
			if err != nil {
				return err
			}
			for _, r := range routes {
				a := args
				a.OrganizationID = r.OrganizationID
				if _, err := ins.InsertTx(ctx, tx, a, nil); err != nil {
					return err
				}
			}
		}
	}
	return nil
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
