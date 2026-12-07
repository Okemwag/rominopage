// Package kit holds small helpers shared by module HTTP handlers.
package kit

import (
	"net/http"
	"strconv"

	"github.com/Okemwag/rominopage/backend/internal/authorization"
	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/Okemwag/rominopage/backend/internal/platform/http/respond"
	"github.com/Okemwag/rominopage/backend/internal/platform/pagination"
	"github.com/Okemwag/rominopage/backend/internal/platform/validation"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// ErrorWriter writes any error as a problem response.
type ErrorWriter func(http.ResponseWriter, *http.Request, error)

// Principal returns the tenant principal set by the membership middleware.
func Principal(r *http.Request) authorization.Principal {
	p, _ := authorization.PrincipalFrom(r.Context())
	return p
}

// Decode reads a JSON body into T, writing the error response on failure.
func Decode[T any](w http.ResponseWriter, r *http.Request, writeErr ErrorWriter) (T, bool) {
	var in T
	if err := validation.DecodeJSON(r, &in); err != nil {
		writeErr(w, r, err)
		return in, false
	}
	return in, true
}

// PathID parses a UUID URL parameter, writing notFound when malformed.
func PathID(w http.ResponseWriter, r *http.Request, name string, notFound error, writeErr ErrorWriter) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		writeErr(w, r, notFound)
		return uuid.Nil, false
	}
	return id, true
}

// QueryID parses an optional UUID query parameter.
func QueryID(r *http.Request, name string) (*uuid.UUID, error) {
	v := r.URL.Query().Get(name)
	if v == "" {
		return nil, nil
	}
	id, err := uuid.Parse(v)
	if err != nil {
		return nil, apperr.Field(name, "Must be a UUID.")
	}
	return &id, nil
}

// QueryInt parses an optional non-negative integer query parameter.
func QueryInt(r *http.Request, name string) (int, error) {
	v := r.URL.Query().Get(name)
	if v == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return 0, apperr.Field(name, "Must be a non-negative whole number.")
	}
	return n, nil
}

// Page parses pagination parameters for a listing kind.
func Page(r *http.Request, kind string) (pagination.Params, error) {
	p, err := pagination.Parse(r.URL.Query(), kind)
	if err != nil {
		return p, apperr.Field("cursor", err.Error())
	}
	return p, nil
}

// Reply writes data (or an empty body for nil) or the error.
func Reply(w http.ResponseWriter, r *http.Request, writeErr ErrorWriter, status int, data any, err error) {
	if err != nil {
		writeErr(w, r, err)
		return
	}
	if data == nil {
		w.WriteHeader(status)
		return
	}
	respond.Data(w, r, status, data)
}

// List writes a list page or the error.
func List[T any](w http.ResponseWriter, r *http.Request, writeErr ErrorWriter, items []T, next string, limit int, err error) {
	if err != nil {
		writeErr(w, r, err)
		return
	}
	respond.List(w, r, items, respond.Page{NextCursor: next, HasMore: next != "", Limit: limit})
}
