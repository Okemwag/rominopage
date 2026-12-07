// Package respond writes the API envelopes of docs/product/SPEC.md §6:
// {data, meta} for success and problem details (application/problem+json)
// for errors.
package respond

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5/middleware"
)

// Code is a stable, machine-readable error code.
type Code string

const (
	CodeValidation              Code = "VALIDATION_ERROR"
	CodeUnauthenticated         Code = "UNAUTHENTICATED"
	CodeForbidden               Code = "FORBIDDEN"
	CodeNotFound                Code = "RESOURCE_NOT_FOUND"
	CodeTenantAccessDenied      Code = "TENANT_ACCESS_DENIED"
	CodeConflict                Code = "CONFLICT"
	CodeVersionConflict         Code = "VERSION_CONFLICT"
	CodeRateLimited             Code = "RATE_LIMIT_EXCEEDED"
	CodeSubscriptionRequired    Code = "SUBSCRIPTION_REQUIRED"
	CodeEntitlementExceeded     Code = "ENTITLEMENT_EXCEEDED"
	CodeIntegrationDisconnected Code = "INTEGRATION_DISCONNECTED"
	CodeProviderUnavailable     Code = "PROVIDER_UNAVAILABLE"
	CodeMessagePolicyViolation  Code = "MESSAGE_POLICY_VIOLATION"
	CodePaymentPending          Code = "PAYMENT_PENDING"
	CodeInternal                Code = "INTERNAL_ERROR"
	CodeMethodNotAllowed        Code = "METHOD_NOT_ALLOWED"
	CodePayloadTooLarge         Code = "PAYLOAD_TOO_LARGE"
)

var titles = map[Code]string{
	CodeValidation:              "Validation failed",
	CodeUnauthenticated:         "Authentication required",
	CodeForbidden:               "Permission denied",
	CodeNotFound:                "Resource not found",
	CodeTenantAccessDenied:      "Organization access denied",
	CodeConflict:                "Conflict",
	CodeVersionConflict:         "Version conflict",
	CodeRateLimited:             "Too many requests",
	CodeSubscriptionRequired:    "Subscription required",
	CodeEntitlementExceeded:     "Plan limit reached",
	CodeIntegrationDisconnected: "Integration disconnected",
	CodeProviderUnavailable:     "Provider unavailable",
	CodeMessagePolicyViolation:  "Message not allowed",
	CodePaymentPending:          "Payment pending",
	CodeInternal:                "Internal error",
	CodeMethodNotAllowed:        "Method not allowed",
	CodePayloadTooLarge:         "Payload too large",
}

// Type is the problem type URI reference for a code, e.g. /errors/validation-error.
func (c Code) Type() string {
	return "/errors/" + strings.ReplaceAll(strings.ToLower(string(c)), "_", "-")
}

// Title is the short human summary for a code.
func (c Code) Title() string {
	if t, ok := titles[c]; ok {
		return t
	}
	return "Error"
}

type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

type Meta struct {
	RequestID  string `json:"request_id,omitempty"`
	NextCursor string `json:"next_cursor,omitempty"`
	HasMore    *bool  `json:"has_more,omitempty"`
	Limit      int    `json:"limit,omitempty"`
}

// Page describes one page of a cursor-paginated list.
type Page struct {
	NextCursor string
	HasMore    bool
	Limit      int
}

// Problem is the error body (RFC 9457 shape plus code, errors and request_id).
type Problem struct {
	Type      string       `json:"type"`
	Title     string       `json:"title"`
	Status    int          `json:"status"`
	Code      Code         `json:"code"`
	Detail    string       `json:"detail"`
	Errors    []FieldError `json:"errors,omitempty"`
	RequestID string       `json:"request_id,omitempty"`
}

// Data writes {"data": ..., "meta": {"request_id"}}.
func Data(w http.ResponseWriter, r *http.Request, status int, data any) {
	JSON(w, status, struct {
		Data any  `json:"data"`
		Meta Meta `json:"meta"`
	}{data, Meta{RequestID: middleware.GetReqID(r.Context())}})
}

// List writes {"data": [...], "meta": {"request_id", "next_cursor", "has_more", "limit"}}.
func List[T any](w http.ResponseWriter, r *http.Request, items []T, page Page) {
	if items == nil {
		items = []T{}
	}
	hasMore := page.HasMore
	JSON(w, http.StatusOK, struct {
		Data []T  `json:"data"`
		Meta Meta `json:"meta"`
	}{items, Meta{
		RequestID:  middleware.GetReqID(r.Context()),
		NextCursor: page.NextCursor,
		HasMore:    &hasMore,
		Limit:      page.Limit,
	}})
}

// Error writes a problem-details body as application/problem+json.
func Error(w http.ResponseWriter, r *http.Request, status int, code Code, detail string, errs ...FieldError) {
	body := Problem{
		Type:      code.Type(),
		Title:     code.Title(),
		Status:    status,
		Code:      code,
		Detail:    detail,
		Errors:    errs,
		RequestID: middleware.GetReqID(r.Context()),
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// JSON writes an arbitrary JSON value. Prefer Data, List or Error for API routes.
func JSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
