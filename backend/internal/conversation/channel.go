package conversation

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
)

// Outbound is a message for the channel to send.
type Outbound struct {
	OrganizationID uuid.UUID
	IntegrationID  uuid.UUID
	PhoneNumberID  string
	To             string // digits, as WhatsApp wa_id
	Type           string // text, template, image, document
	Text           string
	// Template sends.
	TemplateName, TemplateLanguage string
	TemplateParams                 []string
	// Media sends: bytes are uploaded by the channel first.
	Media     []byte
	MimeType  string
	Filename  string
	ReplyToID string // provider ID of the quoted message
}

// Channel is the provider side (WhatsApp Cloud API). Implementations load
// their own credentials and return SendError for classified failures.
type Channel interface {
	Send(ctx context.Context, out Outbound) (providerMessageID string, err error)
	// FetchMedia downloads inbound media by the provider's media ID.
	FetchMedia(ctx context.Context, orgID, integrationID uuid.UUID, mediaID string) (data []byte, mimeType string, err error)
}

// Failure classes of SPEC §8 that sending distinguishes (ADR 0008 §6).
type Class string

const (
	// Transient: nothing reached the provider; retrying is safe.
	Transient Class = "transient"
	// RateLimited: retry later.
	RateLimited Class = "rate_limited"
	// InvalidRequest: the provider refused this message; it is failed.
	InvalidRequest Class = "invalid_request"
	// AuthorizationRequired: the integration must be reconnected.
	AuthorizationRequired Class = "authorization_required"
	// UnknownOutcome: the provider may have accepted it; never resent automatically.
	UnknownOutcome Class = "unknown_outcome"
)

type SendError struct {
	Class  Class
	Code   string // provider error code, when known
	Detail string // safe to show to the sender
	Err    error
}

func (e *SendError) Error() string { return fmt.Sprintf("send %s (%s): %s", e.Class, e.Code, e.Detail) }
func (e *SendError) Unwrap() error { return e.Err }

// classify treats unclassified errors as an unknown outcome: the safe choice
// for a non-idempotent send.
func classify(err error) *SendError {
	var se *SendError
	if errors.As(err, &se) {
		return se
	}
	return &SendError{Class: UnknownOutcome, Detail: "We couldn't confirm whether WhatsApp received this message.", Err: err}
}
