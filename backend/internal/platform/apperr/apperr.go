// Package apperr is the error type domain services return when a failure must
// reach the client with a specific status and code (SPEC §6). Anything else
// becomes a logged 500 INTERNAL_ERROR with no internal detail exposed.
package apperr

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/Okemwag/rominopage/backend/internal/platform/http/respond"
	"github.com/Okemwag/rominopage/backend/internal/platform/middleware"
	"github.com/Okemwag/rominopage/backend/internal/platform/validation"
)

type Error struct {
	Status int
	Code   respond.Code
	Detail string
	Fields []respond.FieldError
}

func (e *Error) Error() string { return string(e.Code) + ": " + e.Detail }

// Is lets errors.Is match sentinels by identity or by code.
func (e *Error) Is(target error) bool {
	t, ok := target.(*Error)
	return ok && t == e
}

func New(status int, code respond.Code, detail string) *Error {
	return &Error{Status: status, Code: code, Detail: detail}
}

func Validation(fields ...respond.FieldError) *Error {
	return &Error{Status: http.StatusUnprocessableEntity, Code: respond.CodeValidation, Detail: "One or more fields are invalid.", Fields: fields}
}

func Field(field, message string) *Error {
	return Validation(respond.FieldError{Field: field, Message: message})
}

func NotFound(detail string) *Error { return New(http.StatusNotFound, respond.CodeNotFound, detail) }
func Conflict(detail string) *Error { return New(http.StatusConflict, respond.CodeConflict, detail) }
func Forbidden(detail string) *Error {
	return New(http.StatusForbidden, respond.CodeForbidden, detail)
}
func Unauthenticated(detail string) *Error {
	return New(http.StatusUnauthorized, respond.CodeUnauthenticated, detail)
}

// VersionConflict signals an optimistic-lock failure (expected_version mismatch).
var VersionConflict = New(http.StatusConflict, respond.CodeVersionConflict,
	"This record was changed by someone else. Reload it and try again.")

// Writer converts errors into problem responses.
type Writer struct{ Log *slog.Logger }

func (wr Writer) Write(w http.ResponseWriter, r *http.Request, err error) {
	var appErr *Error
	var valErr *validation.Error
	switch {
	case errors.As(err, &appErr):
		respond.Error(w, r, appErr.Status, appErr.Code, appErr.Detail, appErr.Fields...)
	case errors.As(err, &valErr):
		respond.Error(w, r, http.StatusUnprocessableEntity, respond.CodeValidation, "One or more fields are invalid.", valErr.Fields...)
	case middleware.IsBodyTooLarge(err):
		respond.Error(w, r, http.StatusRequestEntityTooLarge, respond.CodePayloadTooLarge, "The request body is too large.")
	case errors.Is(err, r.Context().Err()) && r.Context().Err() != nil:
		// Client went away or the request deadline passed; nothing useful to send.
		wr.Log.WarnContext(r.Context(), "request cancelled", "error", err)
		respond.Error(w, r, http.StatusServiceUnavailable, respond.CodeInternal, "The request did not complete in time.")
	default:
		wr.Log.ErrorContext(r.Context(), "unhandled error", "error", err)
		respond.Error(w, r, http.StatusInternalServerError, respond.CodeInternal, "An internal error occurred.")
	}
}
