// Package mail sends transactional email through Resend (SPEC §17 DEC-06:
// Resend chosen). Callers enqueue jobs; workers call Sender.
package mail

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"
)

type Message struct {
	To      string
	Subject string
	HTML    string
	Text    string
	// IdempotencyKey makes provider retries safe (Resend dedupes for 24 h).
	IdempotencyKey string
}

type Sender interface {
	Send(ctx context.Context, m Message) error
}

// ErrPermanent marks failures that retrying cannot fix (bad address, rejected
// sender). Workers cancel instead of retrying.
var ErrPermanent = errors.New("mail: permanent failure")

// Resend sends through https://resend.com.
type Resend struct {
	APIKey  string
	From    string
	BaseURL string // default https://api.resend.com
	Client  *http.Client
}

func NewResend(apiKey, from string) *Resend {
	return &Resend{APIKey: apiKey, From: from, BaseURL: "https://api.resend.com", Client: &http.Client{Timeout: 15 * time.Second}}
}

func (r *Resend) Send(ctx context.Context, m Message) error {
	body, _ := json.Marshal(map[string]any{
		"from": r.From, "to": []string{m.To}, "subject": m.Subject, "html": m.HTML, "text": m.Text,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.BaseURL+"/emails", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+r.APIKey)
	req.Header.Set("Content-Type", "application/json")
	if m.IdempotencyKey != "" {
		req.Header.Set("Idempotency-Key", m.IdempotencyKey)
	}
	res, err := r.Client.Do(req)
	if err != nil {
		return fmt.Errorf("resend request: %w", err)
	}
	defer res.Body.Close()
	detail, _ := io.ReadAll(io.LimitReader(res.Body, 2048))
	switch {
	case res.StatusCode >= 200 && res.StatusCode < 300:
		return nil
	case res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500:
		return fmt.Errorf("resend transient status %d: %s", res.StatusCode, detail)
	default:
		return fmt.Errorf("%w: resend status %d: %s", ErrPermanent, res.StatusCode, detail)
	}
}

// LogSender writes emails to the log instead of sending. Development only:
// config refuses it in production.
type LogSender struct{ Log *slog.Logger }

func (l LogSender) Send(ctx context.Context, m Message) error {
	l.Log.InfoContext(ctx, "email (not sent: RESEND_API_KEY unset)", "to", m.To, "subject", m.Subject, "text", m.Text)
	return nil
}
