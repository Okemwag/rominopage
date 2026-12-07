package validation

import (
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
)

type createLead struct {
	Title    string `json:"title" validate:"required,max=10"`
	Priority string `json:"priority" validate:"omitempty,oneof=LOW NORMAL HIGH URGENT"`
	Currency string `json:"currency" validate:"omitempty,iso4217"`
}

func decode(body string) error {
	var dst createLead
	return DecodeJSON(httptest.NewRequest("POST", "/", strings.NewReader(body)), &dst)
}

func TestDecodeJSON(t *testing.T) {
	for _, tc := range []struct {
		name, body, field, contains string
	}{
		{"valid", `{"title":"Kiambu","priority":"HIGH","currency":"KES"}`, "", ""},
		{"empty", ``, "body", "empty"},
		{"syntax", `{"title":`, "body", ""},
		{"unknown", `{"title":"x","owner":"y"}`, "body", "owner"},
		{"trailing", `{"title":"x"}{}`, "body", "single"},
		{"required", `{}`, "title", "required"},
		{"oneof", `{"title":"x","priority":"MAYBE"}`, "priority", "one of"},
		{"currency", `{"title":"x","currency":"XXZ"}`, "currency", "ISO 4217"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := decode(tc.body)
			if tc.field == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			var verr *Error
			if !errors.As(err, &verr) || len(verr.Fields) == 0 {
				t.Fatalf("want validation error, got %v", err)
			}
			if verr.Fields[0].Field != tc.field || !strings.Contains(verr.Fields[0].Message, tc.contains) {
				t.Fatalf("got %+v", verr.Fields[0])
			}
		})
	}
}
