package organization

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"regexp"
	"strings"
	"time"
	_ "time/tzdata" // timezone validation must not depend on the host image
	"unicode/utf8"

	"github.com/Okemwag/rominopage/backend/db/generated/organizationdb"
	"github.com/Okemwag/rominopage/backend/internal/audit"
	"github.com/Okemwag/rominopage/backend/internal/authorization"
	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/events"
	"github.com/Okemwag/rominopage/backend/internal/platform/ids"
	"github.com/Okemwag/rominopage/backend/internal/platform/jobs"
	"github.com/Okemwag/rominopage/backend/internal/platform/pagination"
	"github.com/Okemwag/rominopage/backend/internal/platform/requestinfo"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Seeder adds default data to a new organization inside its creation
// transaction (default pipeline, lead sources, qualification template).
type Seeder interface {
	SeedOrganization(ctx context.Context, tx pgx.Tx, org Organization, ownerMembershipID uuid.UUID) error
}

type Service struct {
	pool    *pgxpool.Pool
	jobs    jobs.Inserter
	seeders []Seeder
}

func NewService(pool *pgxpool.Pool, inserter jobs.Inserter, seeders ...Seeder) *Service {
	return &Service{pool: pool, jobs: inserter, seeders: seeders}
}

func normalizeEmail(raw string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(raw))
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || !strings.Contains(email[strings.LastIndex(email, "@"):], ".") {
		return "", apperr.Field("email", "Enter a valid email address.")
	}
	return email, nil
}

type CreateInput struct {
	Name        string  `json:"name" validate:"required,max=200"`
	Slug        string  `json:"slug" validate:"omitempty,max=63"`
	Industry    *string `json:"industry"`
	CountryCode string  `json:"country_code" validate:"omitempty,len=2"`
	Currency    string  `json:"currency" validate:"omitempty,len=3"`
	Timezone    string  `json:"timezone" validate:"omitempty,max=64"`
	Language    string  `json:"language" validate:"omitempty,max=8"`
}

var (
	slugPattern     = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	nonSlugChars    = regexp.MustCompile(`[^a-z0-9]+`)
	countryPattern  = regexp.MustCompile(`^[A-Z]{2}$`)
	currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)
	// Top-level web routes; an organization slug must not shadow them.
	reservedSlugs = map[string]bool{"api": true, "app": true, "admin": true, "www": true, "login": true, "signup": true, "settings": true, "v1": true,
		"onboarding": true, "verify-email": true, "forgot-password": true, "reset-password": true, "invitations": true, "mfa": true, "icons": true, "images": true, "fonts": true}
)

// Slugify derives an organization slug from its name.
func Slugify(name string) string {
	s := strings.Trim(nonSlugChars.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if len(s) > 50 {
		s = strings.Trim(s[:50], "-")
	}
	if s == "" {
		s = "org"
	}
	return s
}

func (in *CreateInput) normalize() error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 200 {
		return apperr.Field("name", "Enter your business name.")
	}
	in.Slug = strings.ToLower(strings.TrimSpace(in.Slug))
	if in.Slug != "" && (!slugPattern.MatchString(in.Slug) || reservedSlugs[in.Slug]) {
		return apperr.Field("slug", "Use lowercase letters, numbers and single hyphens.")
	}
	in.CountryCode = strings.ToUpper(defaultStr(in.CountryCode, "KE"))
	in.Currency = strings.ToUpper(defaultStr(in.Currency, "KES"))
	in.Timezone = defaultStr(in.Timezone, "Africa/Nairobi")
	in.Language = defaultStr(in.Language, "en")
	return validateLocale(&in.CountryCode, &in.Currency, &in.Timezone, in.Industry)
}

func validateLocale(country, currency, tz *string, industry *string) error {
	if country != nil && !countryPattern.MatchString(*country) {
		return apperr.Field("country_code", "Use a two-letter ISO country code, such as KE.")
	}
	if currency != nil && !currencyPattern.MatchString(*currency) {
		return apperr.Field("currency", "Use a three-letter ISO currency code, such as KES.")
	}
	if tz != nil {
		if _, err := time.LoadLocation(*tz); err != nil || *tz == "" || *tz == "Local" {
			return apperr.Field("timezone", "Use an IANA timezone, such as Africa/Nairobi.")
		}
	}
	if industry != nil && !Industries[*industry] {
		return apperr.Field("industry", "Choose an industry from the list.")
	}
	return nil
}

// Create registers an organization owned by userID (B§7.1 onboarding):
// system roles, the owner membership, an audit record and an
// organization.created event, in one transaction.
func (s *Service) Create(ctx context.Context, userID uuid.UUID, in CreateInput) (Organization, error) {
	if err := in.normalize(); err != nil {
		return Organization{}, err
	}
	explicitSlug := in.Slug != ""
	base := in.Slug
	if !explicitSlug {
		base = Slugify(in.Name)
	}
	orgID := ids.New()
	ctx = database.WithUser(ctx, userID)
	var out Organization
	err := database.InTenantTx(ctx, s.pool, orgID, func(tx pgx.Tx) error {
		q := organizationdb.New(tx)
		slug, err := s.availableSlug(ctx, q, base, explicitSlug)
		if err != nil {
			return err
		}
		row, err := q.InsertOrganization(ctx, organizationdb.InsertOrganizationParams{
			ID: orgID, Name: in.Name, Slug: slug, Industry: textPtr(in.Industry),
			CountryCode: in.CountryCode, Currency: in.Currency, Timezone: in.Timezone, Language: in.Language,
			Settings: defaultSettingsJSON(),
		})
		if err != nil {
			if isUniqueViolation(err) {
				return ErrSlugTaken
			}
			return fmt.Errorf("insert organization: %w", err)
		}
		roles, err := authorization.SeedSystemRoles(ctx, tx, orgID)
		if err != nil {
			return err
		}
		membershipID := ids.New()
		if err := q.InsertMembership(ctx, organizationdb.InsertMembershipParams{
			ID: membershipID, OrganizationID: orgID, UserID: userID, RoleID: roles[authorization.RoleOwner],
			Status: "active", JoinedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true},
		}); err != nil {
			return fmt.Errorf("insert owner membership: %w", err)
		}
		out = toOrganization(row)
		for _, seeder := range s.seeders {
			if err := seeder.SeedOrganization(ctx, tx, out, membershipID); err != nil {
				return fmt.Errorf("seed organization: %w", err)
			}
		}
		if err := audit.Record(ctx, tx, audit.Entry{
			OrganizationID: orgID, ActorType: audit.ActorUser, ActorID: userID,
			Action: "organization.created", ResourceType: "organization", ResourceID: orgID,
		}); err != nil {
			return err
		}
		data, _ := json.Marshal(map[string]any{"owner_user_id": userID, "owner_membership_id": membershipID, "industry": in.Industry})
		_, err = events.Append(ctx, tx, events.Event{
			OrganizationID: orgID, Type: "organization.created", AggregateType: "organization", AggregateID: orgID,
			AggregateVersion: row.Version, CorrelationID: requestinfo.From(ctx).RequestID, Data: data,
		})
		return err
	})
	return out, err
}

func (s *Service) availableSlug(ctx context.Context, q *organizationdb.Queries, base string, explicit bool) (string, error) {
	for i := 0; i < 20; i++ {
		candidate := base
		if i > 0 {
			candidate = fmt.Sprintf("%s-%d", base, i+1)
		}
		if reservedSlugs[candidate] {
			continue
		}
		taken, err := q.SlugTaken(ctx, candidate)
		if err != nil {
			return "", err
		}
		if !taken {
			return candidate, nil
		}
		if explicit {
			return "", ErrSlugTaken
		}
	}
	return "", ErrSlugTaken
}

func (s *Service) Get(ctx context.Context, p authorization.Principal) (Organization, error) {
	var out Organization
	err := database.InTenantTx(ctx, s.pool, p.OrganizationID, func(tx pgx.Tx) error {
		row, err := organizationdb.New(tx).GetOrganization(ctx, p.OrganizationID)
		out = toOrganization(row)
		return err
	})
	return out, err
}

type UpdateInput struct {
	ExpectedVersion int32   `json:"expected_version" validate:"required,min=1"`
	Name            *string `json:"name" validate:"omitempty,max=200"`
	LegalName       *string `json:"legal_name" validate:"omitempty,max=200"`
	Industry        *string `json:"industry"`
	CountryCode     *string `json:"country_code"`
	Currency        *string `json:"currency"`
	Timezone        *string `json:"timezone"`
	Language        *string `json:"language" validate:"omitempty,max=8"`
}

// Update edits organization settings with optimistic locking.
func (s *Service) Update(ctx context.Context, p authorization.Principal, in UpdateInput) (Organization, error) {
	if err := p.Require(authorization.OrganizationManage); err != nil {
		return Organization{}, err
	}
	if in.Name != nil {
		n := strings.TrimSpace(*in.Name)
		if n == "" {
			return Organization{}, apperr.Field("name", "Enter your business name.")
		}
		in.Name = &n
	}
	if in.CountryCode != nil {
		v := strings.ToUpper(*in.CountryCode)
		in.CountryCode = &v
	}
	if in.Currency != nil {
		v := strings.ToUpper(*in.Currency)
		in.Currency = &v
	}
	if err := validateLocale(in.CountryCode, in.Currency, in.Timezone, in.Industry); err != nil {
		return Organization{}, err
	}
	var out Organization
	err := database.InTenantTx(ctx, s.pool, p.OrganizationID, func(tx pgx.Tx) error {
		q := organizationdb.New(tx)
		before, err := q.GetOrganization(ctx, p.OrganizationID)
		if err != nil {
			return err
		}
		row, err := q.UpdateOrganization(ctx, organizationdb.UpdateOrganizationParams{
			ID: p.OrganizationID, ExpectedVersion: in.ExpectedVersion,
			Name: textPtr(in.Name), LegalName: textPtr(in.LegalName), Industry: textPtr(in.Industry),
			CountryCode: textPtr(in.CountryCode), Currency: textPtr(in.Currency), Timezone: textPtr(in.Timezone), Language: textPtr(in.Language),
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.VersionConflict
		}
		if err != nil {
			return fmt.Errorf("update organization: %w", err)
		}
		out = toOrganization(row)
		return audit.Record(ctx, tx, audit.Entry{
			OrganizationID: p.OrganizationID, ActorType: audit.ActorUser, ActorID: p.UserID,
			Action: "organization.updated", ResourceType: "organization", ResourceID: p.OrganizationID,
			Changes: diff(toOrganization(before), out),
		})
	})
	return out, err
}

func (s *Service) ListForUser(ctx context.Context, userID uuid.UUID) ([]UserOrganization, error) {
	var out []UserOrganization
	err := database.InUserTx(ctx, s.pool, userID, func(tx pgx.Tx) error {
		rows, err := organizationdb.New(tx).ListUserOrganizations(ctx, userID)
		for _, r := range rows {
			out = append(out, UserOrganization{ID: r.ID, Name: r.Name, Slug: r.Slug, Status: r.Status, MembershipID: r.MembershipID, RoleKey: r.RoleKey, RoleName: r.RoleName})
		}
		return err
	})
	return out, err
}

const membersCursor = "members"

func (s *Service) ListMembers(ctx context.Context, p authorization.Principal, page pagination.Params) ([]Member, string, error) {
	if err := p.Require(authorization.MemberRead); err != nil {
		return nil, "", err
	}
	params := organizationdb.ListMembersParams{OrganizationID: p.OrganizationID, RowLimit: int32(page.Limit + 1)}
	if page.Cursor != nil {
		params.AfterCreatedAt = pgtype.Timestamptz{Time: page.Cursor.At, Valid: true}
		params.AfterID = uuid.NullUUID{UUID: page.Cursor.ID, Valid: true}
	}
	var out []Member
	var next string
	err := database.InTenantTx(ctx, s.pool, p.OrganizationID, func(tx pgx.Tx) error {
		rows, err := organizationdb.New(tx).ListMembers(ctx, params)
		if err != nil {
			return err
		}
		if len(rows) > page.Limit {
			last := rows[page.Limit-1]
			next = pagination.Encode(pagination.Cursor{Kind: membersCursor, At: last.CreatedAt.Time, ID: last.ID})
			rows = rows[:page.Limit]
		}
		for _, r := range rows {
			m := Member{ID: r.ID, UserID: r.UserID, FullName: r.FullName, Email: r.Email, Status: r.Status, RoleKey: r.RoleKey, RoleName: r.RoleName, CreatedAt: r.CreatedAt.Time, Version: r.Version}
			if r.JoinedAt.Valid {
				t := r.JoinedAt.Time
				m.JoinedAt = &t
			}
			out = append(out, m)
		}
		return nil
	})
	return out, next, err
}

func toOrganization(r organizationdb.Organization) Organization {
	return Organization{
		ID: r.ID, Name: r.Name, Slug: r.Slug, LegalName: strPtr(r.LegalName), Industry: strPtr(r.Industry),
		CountryCode: r.CountryCode, Currency: r.Currency, Timezone: r.Timezone, Language: r.Language,
		Status: r.Status, Version: r.Version, CreatedAt: r.CreatedAt.Time, UpdatedAt: r.UpdatedAt.Time,
	}
}

func diff(before, after Organization) map[string]audit.Change {
	out := map[string]audit.Change{}
	add := func(field string, b, a any) {
		if fmt.Sprint(b) != fmt.Sprint(a) {
			out[field] = audit.Change{Before: b, After: a}
		}
	}
	add("name", before.Name, after.Name)
	add("legal_name", deref(before.LegalName), deref(after.LegalName))
	add("industry", deref(before.Industry), deref(after.Industry))
	add("country_code", before.CountryCode, after.CountryCode)
	add("currency", before.Currency, after.Currency)
	add("timezone", before.Timezone, after.Timezone)
	add("language", before.Language, after.Language)
	return out
}

func textPtr(s *string) pgtype.Text {
	if s == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *s, Valid: true}
}

func strPtr(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	s := t.String
	return &s
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func defaultStr(v, d string) string {
	if strings.TrimSpace(v) == "" {
		return d
	}
	return strings.TrimSpace(v)
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func isForeignKeyViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503"
}
