// Package whatsapp is the WhatsApp Cloud API adapter (E15; SPEC §8, §15;
// ADR 0008 §1, §6–§8): connecting numbers, sending, media, templates and
// verified webhooks. Provider JSON stays inside this package.
package whatsapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/textproto"
	"net/url"
	"strings"
	"time"

	"github.com/Okemwag/rominopage/backend/internal/conversation"
	"github.com/Okemwag/rominopage/backend/internal/integration/meta"
)

// Client calls the Cloud API with a business token in the Authorization
// header, so tokens never appear in URLs or logs. BaseURL and MediaHosts are
// fields so tests can use a fake server.
type Client struct {
	AppID, AppSecret string
	BaseURL          string // https://graph.facebook.com/v26.0
	// MediaHosts are the only hosts media downloads may come from (Meta's
	// CDN); a download URL elsewhere would receive the token.
	MediaHosts []string
	HTTP       *http.Client
}

func NewClient(appID, appSecret string) *Client {
	return &Client{AppID: appID, AppSecret: appSecret, BaseURL: "https://graph.facebook.com/" + meta.GraphVersion,
		MediaHosts: []string{".fbsbx.com", ".facebook.com", ".fbcdn.net", ".whatsapp.net"},
		HTTP:       &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// Configured reports whether the Meta app is set (needed for Embedded Signup
// and webhook verification; manual connect works with a system-user token).
func (c *Client) Configured() bool { return c != nil && c.AppID != "" && c.AppSecret != "" }

// requestError means the request may not have reached Meta at all.
type requestError struct{ err error }

func (e *requestError) Error() string { return "whatsapp: request not sent: " + e.err.Error() }
func (e *requestError) Unwrap() error { return e.err }

func (c *Client) do(ctx context.Context, method, path, token, contentType string, body []byte, out any) error {
	base, err := url.Parse(c.BaseURL)
	if err != nil {
		return err
	}
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	rel, err := url.Parse(path)
	if err != nil || rel.IsAbs() || rel.Host != "" {
		return errors.New("whatsapp: bad API path")
	}
	target := base.JoinPath(rel.Path)
	target.RawQuery = rel.RawQuery
	req, err := http.NewRequestWithContext(ctx, method, target.String(), rd)
	if err != nil {
		return err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		var op *net.OpError
		if errors.As(err, &op) && op.Op == "dial" {
			return &requestError{err: op}
		}
		// The path alone: query strings can carry the app secret or a code.
		return fmt.Errorf("whatsapp: %s %s: %w", method, strings.SplitN(path, "?", 2)[0], unwrapURL(err))
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return err
	}
	if res.StatusCode >= 400 {
		var env struct {
			Error *meta.Error `json:"error"`
		}
		if json.Unmarshal(raw, &env) == nil && env.Error != nil {
			env.Error.Status = res.StatusCode
			return env.Error
		}
		return &meta.Error{Status: res.StatusCode, Message: http.StatusText(res.StatusCode)}
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(raw, out)
}

func unwrapURL(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return fmt.Errorf("%s: %w", ue.Op, ue.Err)
	}
	return err
}

// ExchangeCode turns an Embedded Signup code into a business token.
func (c *Client) ExchangeCode(ctx context.Context, code string) (string, error) {
	q := url.Values{"client_id": {c.AppID}, "client_secret": {c.AppSecret}, "code": {code}}
	var out struct {
		AccessToken string `json:"access_token"`
	}
	if err := c.do(ctx, http.MethodGet, "oauth/access_token?"+q.Encode(), "", "", nil, &out); err != nil {
		return "", err
	}
	if out.AccessToken == "" {
		return "", errors.New("whatsapp: no access token in the code exchange")
	}
	return out.AccessToken, nil
}

// PhoneNumber describes a business phone number.
type PhoneNumber struct {
	ID                 string `json:"id"`
	DisplayPhoneNumber string `json:"display_phone_number"`
	VerifiedName       string `json:"verified_name"`
	QualityRating      string `json:"quality_rating"`
}

func (c *Client) PhoneNumber(ctx context.Context, token, phoneNumberID string) (PhoneNumber, error) {
	var out PhoneNumber
	err := c.do(ctx, http.MethodGet, url.PathEscape(phoneNumberID)+"?fields=id,display_phone_number,verified_name,quality_rating", token, "", nil, &out)
	return out, err
}

// PhoneNumbers lists a WABA's numbers.
func (c *Client) PhoneNumbers(ctx context.Context, token, wabaID string) ([]PhoneNumber, error) {
	var out struct {
		Data []PhoneNumber `json:"data"`
	}
	err := c.do(ctx, http.MethodGet, url.PathEscape(wabaID)+"/phone_numbers?fields=id,display_phone_number,verified_name,quality_rating&limit=100", token, "", nil, &out)
	return out.Data, err
}

// SubscribeApp makes the WABA send webhooks to this app.
func (c *Client) SubscribeApp(ctx context.Context, token, wabaID string) error {
	return c.do(ctx, http.MethodPost, url.PathEscape(wabaID)+"/subscribed_apps", token, "", nil, nil)
}

// Template is a message template as Meta returns it.
type Template struct {
	ID         string            `json:"id"`
	Name       string            `json:"name"`
	Language   string            `json:"language"`
	Category   string            `json:"category"`
	Status     string            `json:"status"`
	Components []json.RawMessage `json:"components"`
}

// Templates lists every template of a WABA (paged, capped).
func (c *Client) Templates(ctx context.Context, token, wabaID string) ([]Template, error) {
	var out []Template
	after := ""
	for range 20 {
		path := url.PathEscape(wabaID) + "/message_templates?fields=id,name,language,category,status,components&limit=100"
		if after != "" {
			path += "&after=" + url.QueryEscape(after)
		}
		var page struct {
			Data   []Template `json:"data"`
			Paging struct {
				Cursors struct {
					After string `json:"after"`
				} `json:"cursors"`
				Next string `json:"next"`
			} `json:"paging"`
		}
		if err := c.do(ctx, http.MethodGet, path, token, "", nil, &page); err != nil {
			return nil, err
		}
		out = append(out, page.Data...)
		if page.Paging.Next == "" || page.Paging.Cursors.After == "" {
			return out, nil
		}
		after = page.Paging.Cursors.After
	}
	return out, nil
}

// SendMessage posts a message payload and returns Meta's message ID.
func (c *Client) SendMessage(ctx context.Context, token, phoneNumberID string, payload map[string]any) (string, error) {
	payload["messaging_product"] = "whatsapp"
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	var out struct {
		Messages []struct {
			ID string `json:"id"`
		} `json:"messages"`
	}
	if err := c.do(ctx, http.MethodPost, url.PathEscape(phoneNumberID)+"/messages", token, "application/json", body, &out); err != nil {
		return "", err
	}
	if len(out.Messages) == 0 || out.Messages[0].ID == "" {
		return "", errors.New("whatsapp: no message ID in the response")
	}
	return out.Messages[0].ID, nil
}

// UploadMedia stores a file with Meta for sending and returns its media ID.
func (c *Client) UploadMedia(ctx context.Context, token, phoneNumberID string, data []byte, mimeType, filename string) (string, error) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	_ = w.WriteField("messaging_product", "whatsapp")
	_ = w.WriteField("type", mimeType)
	h := textproto.MIMEHeader{}
	if filename == "" {
		filename = "file"
	}
	h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename=%q`, strings.ReplaceAll(filename, `"`, "")))
	h.Set("Content-Type", mimeType)
	part, err := w.CreatePart(h)
	if err != nil {
		return "", err
	}
	if _, err := part.Write(data); err != nil {
		return "", err
	}
	if err := w.Close(); err != nil {
		return "", err
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := c.do(ctx, http.MethodPost, url.PathEscape(phoneNumberID)+"/media", token, w.FormDataContentType(), buf.Bytes(), &out); err != nil {
		return "", err
	}
	return out.ID, nil
}

// DownloadMedia resolves a media ID and downloads it (at most max bytes).
func (c *Client) DownloadMedia(ctx context.Context, token, mediaID string, max int64) ([]byte, string, error) {
	var info struct {
		URL      string `json:"url"`
		MimeType string `json:"mime_type"`
	}
	if err := c.do(ctx, http.MethodGet, url.PathEscape(mediaID), token, "", nil, &info); err != nil {
		return nil, "", err
	}
	u, err := url.Parse(info.URL)
	if err != nil || !c.mediaHost(u) {
		return nil, "", errors.New("whatsapp: refusing a media URL outside Meta's hosts")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, "", unwrapURL(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, "", &meta.Error{Status: res.StatusCode, Message: "media download failed"}
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, max+1))
	return data, info.MimeType, err
}

func (c *Client) mediaHost(u *url.URL) bool {
	base, _ := url.Parse(c.BaseURL)
	if base != nil && u.Host == base.Host && u.Scheme == base.Scheme {
		return true
	}
	if u.Scheme != "https" {
		return false
	}
	host := u.Hostname()
	for _, suffix := range c.MediaHosts {
		if strings.HasSuffix(host, suffix) {
			return true
		}
	}
	return false
}

// classify maps Cloud API failures onto the send outcome classes.
func classify(err error) *conversation.SendError {
	var re *requestError
	if errors.As(err, &re) {
		return &conversation.SendError{Class: conversation.Transient, Detail: "WhatsApp couldn't be reached. Retrying.", Err: err}
	}
	var e *meta.Error
	if !errors.As(err, &e) {
		// Timed out or cut off after the request was written.
		return &conversation.SendError{Class: conversation.UnknownOutcome, Detail: "We couldn't confirm whether WhatsApp received this message.", Err: err}
	}
	code := fmt.Sprint(e.Code)
	switch {
	case e.Status == http.StatusTooManyRequests || e.Code == 4 || e.Code == 80007 || e.Code == 130429 || e.Code == 131056 || e.Code == 613:
		return &conversation.SendError{Class: conversation.RateLimited, Code: code, Detail: "WhatsApp is rate limiting this number. Retrying.", Err: err}
	case meta.AuthError(err) || e.Status == http.StatusUnauthorized || e.Code == 131005:
		return &conversation.SendError{Class: conversation.AuthorizationRequired, Code: code, Detail: "WhatsApp access was revoked or expired. Reconnect the number in Settings.", Err: err}
	case e.Status >= 500:
		return &conversation.SendError{Class: conversation.UnknownOutcome, Code: code, Detail: "WhatsApp had a problem and may not have sent this message.", Err: err}
	case e.Code == 131047:
		return &conversation.SendError{Class: conversation.InvalidRequest, Code: code, Detail: "More than 24 hours have passed since the customer last wrote. Send a template instead.", Err: err}
	case e.Code == 132001:
		return &conversation.SendError{Class: conversation.InvalidRequest, Code: code, Detail: "This template doesn't exist in that language, or isn't approved yet.", Err: err}
	case e.Code == 132000:
		return &conversation.SendError{Class: conversation.InvalidRequest, Code: code, Detail: "The template values don't match the template.", Err: err}
	case e.Code == 131026:
		return &conversation.SendError{Class: conversation.InvalidRequest, Code: code, Detail: "This number can't receive WhatsApp messages.", Err: err}
	}
	return &conversation.SendError{Class: conversation.InvalidRequest, Code: code, Detail: "WhatsApp refused this message.", Err: err}
}
