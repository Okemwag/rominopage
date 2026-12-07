// Package validation decodes and validates JSON request bodies and converts
// failures into the VALIDATION_ERROR field details of spec §38.4.
package validation

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"

	"github.com/Okemwag/rominopage/backend/internal/platform/http/respond"
	"github.com/go-playground/validator/v10"
)

var validate = newValidator()

func newValidator() *validator.Validate {
	v := validator.New(validator.WithRequiredStructEnabled())
	v.RegisterTagNameFunc(func(field reflect.StructField) string {
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if name == "-" {
			return ""
		}
		if name == "" {
			return field.Name
		}
		return name
	})
	return v
}

// Error carries field-level problems for a VALIDATION_ERROR response.
type Error struct {
	Fields []respond.FieldError
}

func (e *Error) Error() string {
	return fmt.Sprintf("validation failed: %d field error(s)", len(e.Fields))
}

// DecodeJSON reads exactly one JSON object into dst, rejecting unknown fields
// and trailing data, then validates struct tags. Size limits are enforced by
// middleware.MaxBodyBytes; that error is returned unchanged.
func DecodeJSON(r *http.Request, dst any) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return err
		}
		return &Error{Fields: []respond.FieldError{{Field: "body", Message: decodeMessage(err)}}}
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return &Error{Fields: []respond.FieldError{{Field: "body", Message: "Body must contain a single JSON object."}}}
	}
	return Struct(dst)
}

// Struct validates struct tags and returns *Error on failure.
func Struct(v any) error {
	err := validate.Struct(v)
	if err == nil {
		return nil
	}
	var verrs validator.ValidationErrors
	if !errors.As(err, &verrs) {
		return err
	}
	out := &Error{}
	for _, fe := range verrs {
		out.Fields = append(out.Fields, respond.FieldError{Field: fieldPath(fe), Message: message(fe)})
	}
	return out
}

func fieldPath(fe validator.FieldError) string {
	// Namespace is "Struct.field.nested"; drop the root type name.
	_, path, found := strings.Cut(fe.Namespace(), ".")
	if !found {
		return fe.Field()
	}
	return path
}

func message(fe validator.FieldError) string {
	switch fe.Tag() {
	case "required":
		return "This field is required."
	case "email":
		return "Must be a valid email address."
	case "uuid", "uuid4", "uuid7":
		return "Must be a valid UUID."
	case "oneof":
		return "Must be one of: " + fe.Param() + "."
	case "min":
		return "Must be at least " + fe.Param() + "."
	case "max":
		return "Must be at most " + fe.Param() + "."
	case "len":
		return "Must have length " + fe.Param() + "."
	case "e164":
		return "Must be an E.164 telephone number."
	case "iso4217":
		return "Must be an ISO 4217 currency code."
	default:
		return "Failed the " + fe.Tag() + " rule."
	}
}

func decodeMessage(err error) string {
	var syntaxErr *json.SyntaxError
	var typeErr *json.UnmarshalTypeError
	switch {
	case errors.Is(err, io.EOF):
		return "Body must not be empty."
	case errors.As(err, &syntaxErr):
		return "Body is not valid JSON."
	case errors.As(err, &typeErr):
		return fmt.Sprintf("Field %q has the wrong type.", typeErr.Field)
	case strings.HasPrefix(err.Error(), "json: unknown field "):
		return "Unknown field " + strings.TrimPrefix(err.Error(), "json: unknown field ") + "."
	default:
		return "Body could not be decoded."
	}
}
