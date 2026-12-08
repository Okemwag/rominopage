// Package contact owns contacts, their identities (phone, email, WhatsApp …),
// consent, duplicate resolution and merges (M03; B§7.2; A§8).
package contact

import (
	"context"
	"net/mail"
	"regexp"
	"strings"

	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/nyaruka/phonenumbers"
)

// Identity types.
const (
	TypePhone     = "phone"
	TypeEmail     = "email"
	TypeWhatsApp  = "whatsapp"
	TypeFacebook  = "facebook"
	TypeInstagram = "instagram"
	TypeExternal  = "external"
)

var identityTypes = map[string]bool{TypePhone: true, TypeEmail: true, TypeWhatsApp: true, TypeFacebook: true, TypeInstagram: true, TypeExternal: true}

// NormalizePhone converts a number to E.164 using region (ISO country code)
// for national formats: "0712 345 678" in KE becomes "+254712345678".
func NormalizePhone(raw, region string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", apperr.Field("phone", "Enter a phone number.")
	}
	if strings.HasPrefix(raw, "00") {
		raw = "+" + raw[2:]
	}
	num, err := phonenumbers.Parse(raw, strings.ToUpper(region))
	if err != nil || !phonenumbers.IsPossibleNumber(num) || !phonenumbers.IsValidNumber(num) {
		return "", apperr.Field("phone", "Enter a valid phone number, for example 0712 345 678 or +254 712 345 678.")
	}
	return phonenumbers.Format(num, phonenumbers.E164), nil
}

// NormalizeEmail lowercases and validates an address.
func NormalizeEmail(raw string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(raw))
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || !strings.Contains(email[strings.LastIndex(email, "@"):], ".") {
		return "", apperr.Field("email", "Enter a valid email address.")
	}
	return email, nil
}

var externalID = regexp.MustCompile(`^[A-Za-z0-9._:@-]{1,200}$`)

// NormalizeIdentity returns the comparison value for an identity.
func NormalizeIdentity(kind, raw, region string) (string, error) {
	switch kind {
	case TypePhone, TypeWhatsApp:
		return NormalizePhone(raw, region)
	case TypeEmail:
		return NormalizeEmail(raw)
	case TypeFacebook, TypeInstagram, TypeExternal:
		v := strings.TrimSpace(raw)
		if !externalID.MatchString(v) {
			return "", apperr.Field("identities", "Use a provider identifier of letters, numbers and . _ : @ -")
		}
		return v, nil
	}
	return "", apperr.Field("identities", "Unknown identity type.")
}

// phoneDigits extracts a search fragment from a phone-like query.
func digitCount(q string) int {
	n := 0
	for _, r := range q {
		if r >= '0' && r <= '9' {
			n++
		}
	}
	return n
}

func phoneDigits(q string) string {
	var b strings.Builder
	for _, r := range q {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	d := b.String()
	if strings.HasPrefix(d, "0") && len(d) > 1 { // national format: drop trunk prefix
		d = d[1:]
	}
	return d
}

// OrgRegion is the organization's default phone region (e.g. "KE").
func OrgRegion(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) (string, error) {
	return orgRegion(ctx, tx, orgID)
}
