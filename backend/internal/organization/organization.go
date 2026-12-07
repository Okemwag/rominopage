// Package organization owns organizations, memberships and (later) teams and
// invitations (M02; SPEC §3, §5; B§7.1).
package organization

import (
	"time"

	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/google/uuid"
)

type Organization struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Slug        string    `json:"slug"`
	LegalName   *string   `json:"legal_name"`
	Industry    *string   `json:"industry"`
	CountryCode string    `json:"country_code"`
	Currency    string    `json:"currency"`
	Timezone    string    `json:"timezone"`
	Language    string    `json:"language"`
	Status      string    `json:"status"`
	Version     int32     `json:"version"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// UserOrganization is one entry of GET /v1/me/organizations.
type UserOrganization struct {
	ID           uuid.UUID `json:"id"`
	Name         string    `json:"name"`
	Slug         string    `json:"slug"`
	Status       string    `json:"status"`
	MembershipID uuid.UUID `json:"membership_id"`
	RoleKey      string    `json:"role_key"`
	RoleName     string    `json:"role_name"`
}

type Member struct {
	ID        uuid.UUID  `json:"id"`
	UserID    uuid.UUID  `json:"user_id"`
	FullName  string     `json:"full_name"`
	Email     string     `json:"email"`
	Status    string     `json:"status"`
	RoleKey   string     `json:"role_key"`
	RoleName  string     `json:"role_name"`
	JoinedAt  *time.Time `json:"joined_at"`
	Version   int32      `json:"version"`
	CreatedAt time.Time  `json:"created_at"`
}

var ErrSlugTaken = apperr.Field("slug", "This address is already taken. Choose another.")

// Industries with templates (B§3, B§43.2). Others may be stored as "other".
var Industries = map[string]bool{
	"real_estate": true, "property_management": true, "insurance": true, "motor": true,
	"solar": true, "education": true, "travel": true, "marketing_agency": true,
	"professional_services": true, "construction": true, "ecommerce": true, "general": true, "other": true,
}
