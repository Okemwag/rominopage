package contact

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Okemwag/rominopage/backend/db/generated/crmdb"
	"github.com/Okemwag/rominopage/backend/internal/activity"
	"github.com/Okemwag/rominopage/backend/internal/audit"
	"github.com/Okemwag/rominopage/backend/internal/authorization"
	"github.com/Okemwag/rominopage/backend/internal/customfield"
	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/events"
	"github.com/Okemwag/rominopage/backend/internal/platform/http/respond"
	"github.com/Okemwag/rominopage/backend/internal/platform/ids"
	"github.com/Okemwag/rominopage/backend/internal/platform/jobs"
	"github.com/Okemwag/rominopage/backend/internal/platform/pagination"
	"github.com/Okemwag/rominopage/backend/internal/platform/requestinfo"
	"github.com/Okemwag/rominopage/backend/internal/tag"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Identity struct {
	ID         uuid.UUID  `json:"id"`
	Type       string     `json:"type"`
	Value      string     `json:"value"`
	Display    string     `json:"display_value"`
	IsPrimary  bool       `json:"is_primary"`
	VerifiedAt *time.Time `json:"verified_at"`
}

type Contact struct {
	ID                uuid.UUID      `json:"id"`
	FirstName         *string        `json:"first_name"`
	LastName          *string        `json:"last_name"`
	DisplayName       string         `json:"display_name"`
	CompanyID         *uuid.UUID     `json:"company_id"`
	CompanyName       *string        `json:"company_name,omitempty"`
	JobTitle          *string        `json:"job_title"`
	Address           *string        `json:"address"`
	City              *string        `json:"city"`
	CountryCode       *string        `json:"country_code"`
	LifecycleStatus   string         `json:"lifecycle_status"`
	SourceType        *string        `json:"source_type"`
	OwnerMembershipID *uuid.UUID     `json:"owner_membership_id"`
	OwnerTeamID       *uuid.UUID     `json:"owner_team_id"`
	CustomFields      map[string]any `json:"custom_fields"`
	LastContactedAt   *time.Time     `json:"last_contacted_at"`
	PrimaryPhone      *string        `json:"primary_phone,omitempty"`
	PrimaryEmail      *string        `json:"primary_email,omitempty"`
	Identities        []Identity     `json:"identities,omitempty"`
	Tags              []tag.Tag      `json:"tags,omitempty"`
	MergedIntoID      *uuid.UUID     `json:"merged_into_id,omitempty"`
	Version           int32          `json:"version"`
	CreatedAt         time.Time      `json:"created_at"`
	UpdatedAt         time.Time      `json:"updated_at"`
	DeletedAt         *time.Time     `json:"deleted_at"`
}

var lifecycles = map[string]bool{"prospect": true, "engaged": true, "qualified": true, "customer": true, "repeat_customer": true, "inactive": true}

var (
	ErrNotFound  = apperr.NotFound("Contact not found.")
	ErrDuplicate = apperr.Conflict("A contact with the same phone number or email already exists.")
)

// Match is an existing contact that shares an identity.
type Match struct {
	ContactID   uuid.UUID `json:"contact_id"`
	DisplayName string    `json:"display_name"`
	Type        string    `json:"type"`
	Value       string    `json:"value"`
}

type Service struct {
	pool *pgxpool.Pool
	jobs jobs.Inserter
	// eraseHooks scrub a contact's data held by other modules (inbox
	// messages), inside the erasure transaction.
	eraseHooks []EraseHook
}

// EraseHook removes a contact's personal data from another module.
type EraseHook func(ctx context.Context, tx pgx.Tx, orgID, contactID uuid.UUID) error

// OnErase registers a hook; call during wiring, before serving requests.
func (s *Service) OnErase(h EraseHook) { s.eraseHooks = append(s.eraseHooks, h) }

func NewService(pool *pgxpool.Pool, inserter jobs.Inserter) *Service {
	return &Service{pool: pool, jobs: inserter}
}

// IdentityInput is one way to reach a contact.
type IdentityInput struct {
	Type      string `json:"type" validate:"required"`
	Value     string `json:"value" validate:"required,max=320"`
	IsPrimary bool   `json:"is_primary"`
}

type CreateInput struct {
	FirstName         *string         `json:"first_name" validate:"omitempty,max=100"`
	LastName          *string         `json:"last_name" validate:"omitempty,max=100"`
	DisplayName       *string         `json:"display_name" validate:"omitempty,max=200"`
	CompanyID         *uuid.UUID      `json:"company_id"`
	JobTitle          *string         `json:"job_title" validate:"omitempty,max=150"`
	Address           *string         `json:"address" validate:"omitempty,max=500"`
	City              *string         `json:"city" validate:"omitempty,max=100"`
	CountryCode       *string         `json:"country_code" validate:"omitempty,len=2"`
	LifecycleStatus   string          `json:"lifecycle_status"`
	SourceType        *string         `json:"source_type" validate:"omitempty,max=50"`
	OwnerMembershipID *uuid.UUID      `json:"owner_membership_id"`
	OwnerTeamID       *uuid.UUID      `json:"owner_team_id"`
	Phones            []string        `json:"phones" validate:"max=10"`
	Emails            []string        `json:"emails" validate:"max=10"`
	WhatsApp          *string         `json:"whatsapp" validate:"omitempty,max=32"`
	Identities        []IdentityInput `json:"identities" validate:"max=20,dive"`
	Tags              []string        `json:"tags" validate:"max=20"`
	CustomFields      map[string]any  `json:"custom_fields"`
	AllowDuplicate    bool            `json:"allow_duplicate"`
}

// normalizedIdentity is a validated identity ready to store.
type normalizedIdentity struct {
	Type, Value, Display string
	Primary              bool
}

func orgRegion(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) (string, error) {
	var region string
	err := tx.QueryRow(ctx, "SELECT country_code FROM organizations WHERE id = $1", orgID).Scan(&region)
	return region, err
}

func (in *CreateInput) identities(region string) ([]normalizedIdentity, error) {
	var out []normalizedIdentity
	seen := map[string]bool{}
	add := func(kind, raw string, primary bool, field string) error {
		v, err := NormalizeIdentity(kind, raw, region)
		if err != nil {
			var ae *apperr.Error
			if errors.As(err, &ae) && len(ae.Fields) > 0 {
				ae = apperr.Field(field, ae.Fields[0].Message)
				return ae
			}
			return err
		}
		if seen[kind+v] {
			return nil
		}
		seen[kind+v] = true
		out = append(out, normalizedIdentity{Type: kind, Value: v, Display: strings.TrimSpace(raw), Primary: primary})
		return nil
	}
	for i, p := range in.Phones {
		if err := add(TypePhone, p, i == 0, fmt.Sprintf("phones[%d]", i)); err != nil {
			return nil, err
		}
	}
	for i, e := range in.Emails {
		if err := add(TypeEmail, e, i == 0, fmt.Sprintf("emails[%d]", i)); err != nil {
			return nil, err
		}
	}
	if in.WhatsApp != nil && strings.TrimSpace(*in.WhatsApp) != "" {
		if err := add(TypeWhatsApp, *in.WhatsApp, true, "whatsapp"); err != nil {
			return nil, err
		}
	}
	for i, id := range in.Identities {
		if !identityTypes[id.Type] {
			return nil, apperr.Field(fmt.Sprintf("identities[%d].type", i), "Unknown identity type.")
		}
		if err := add(id.Type, id.Value, id.IsPrimary, fmt.Sprintf("identities[%d].value", i)); err != nil {
			return nil, err
		}
	}
	// Exactly one primary per type.
	primary := map[string]bool{}
	for i := range out {
		if out[i].Primary && primary[out[i].Type] {
			out[i].Primary = false
		}
		primary[out[i].Type] = primary[out[i].Type] || out[i].Primary
	}
	for i := range out {
		if !primary[out[i].Type] {
			out[i].Primary, primary[out[i].Type] = true, true
		}
	}
	return out, nil
}

func displayName(first, last, display *string) (string, error) {
	if display != nil && strings.TrimSpace(*display) != "" {
		return strings.TrimSpace(*display), nil
	}
	name := strings.TrimSpace(strings.TrimSpace(deref(first)) + " " + strings.TrimSpace(deref(last)))
	if name == "" {
		return "", apperr.Field("first_name", "Enter a name.")
	}
	if utf8.RuneCountInString(name) > 200 {
		return "", apperr.Field("display_name", "Names must be at most 200 characters.")
	}
	return name, nil
}

// matchIdentities finds existing, non-deleted contacts sharing any identity.
func matchIdentities(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, idents []normalizedIdentity) ([]Match, error) {
	if len(idents) == 0 {
		return nil, nil
	}
	types, namespaces, values := make([]string, len(idents)), make([]string, len(idents)), make([]string, len(idents))
	for i, id := range idents {
		types[i], namespaces[i], values[i] = id.Type, "", id.Value
	}
	rows, err := crmdb.New(tx).MatchIdentities(ctx, crmdb.MatchIdentitiesParams{OrganizationID: orgID, Types: types, Namespaces: namespaces, Values: values})
	if err != nil {
		return nil, err
	}
	out := make([]Match, 0, len(rows))
	for _, r := range rows {
		out = append(out, Match{ContactID: r.ContactID, DisplayName: r.DisplayName, Type: r.IdentityType, Value: r.NormalizedValue})
	}
	return out, nil
}

// checkOwner ensures the principal may assign a record to owner and team:
// anyone may assign to themselves; other members and teams must be within
// the principal's scope for perm, and the owner must be active.
func checkOwner(ctx context.Context, tx pgx.Tx, p authorization.Principal, perm string, owner, team *uuid.UUID) error {
	otherOwner := owner != nil && *owner != p.MembershipID
	if !otherOwner && team == nil {
		return nil
	}
	vis, err := authorization.VisibilityFor(ctx, tx, p, perm)
	if err != nil {
		return err
	}
	if otherOwner {
		if !vis.Allows(nullUUID(owner), uuid.NullUUID{}) {
			return apperr.Forbidden("You can only assign records to members within your scope.")
		}
		var active bool
		err := tx.QueryRow(ctx, "SELECT status = 'active' FROM memberships WHERE organization_id = $1 AND id = $2", p.OrganizationID, *owner).Scan(&active)
		if err != nil || !active {
			return apperr.Field("owner_membership_id", "Choose an active member.")
		}
	}
	if team != nil && !vis.Allows(uuid.NullUUID{}, nullUUID(team)) {
		return apperr.Forbidden("You can only assign records to your own teams.")
	}
	return nil
}

// CheckOwner is exported for leads, deals and tasks.
func CheckOwner(ctx context.Context, tx pgx.Tx, p authorization.Principal, perm string, owner, team *uuid.UUID) error {
	return checkOwner(ctx, tx, p, perm, owner, team)
}

// Create adds a contact. Shared identities are reported as a conflict unless
// allow_duplicate is set, so unrelated people are never merged silently.
func (s *Service) Create(ctx context.Context, p authorization.Principal, in CreateInput) (Contact, error) {
	if err := p.Require(authorization.ContactCreate); err != nil {
		return Contact{}, err
	}
	var out Contact
	err := database.InTenantTx(ctx, s.pool, p.OrganizationID, func(tx pgx.Tx) error {
		c, err := s.CreateTx(ctx, tx, p, in)
		out = c
		return err
	})
	return out, err
}

// CreateTx is Create inside an existing tenant transaction (used by leads
// and imports).
func (s *Service) CreateTx(ctx context.Context, tx pgx.Tx, p authorization.Principal, in CreateInput) (Contact, error) {
	name, err := displayName(in.FirstName, in.LastName, in.DisplayName)
	if err != nil {
		return Contact{}, err
	}
	if in.LifecycleStatus == "" {
		in.LifecycleStatus = "prospect"
	}
	if !lifecycles[in.LifecycleStatus] {
		return Contact{}, apperr.Field("lifecycle_status", "Unknown lifecycle status.")
	}
	region, err := orgRegion(ctx, tx, p.OrganizationID)
	if err != nil {
		return Contact{}, err
	}
	idents, err := in.identities(region)
	if err != nil {
		return Contact{}, err
	}
	if !in.AllowDuplicate {
		matches, err := matchIdentities(ctx, tx, p.OrganizationID, idents)
		if err != nil {
			return Contact{}, err
		}
		if len(matches) > 0 {
			return Contact{}, duplicateError(ctx, tx, p, matches)
		}
	}
	owner := in.OwnerMembershipID
	if owner == nil && !p.IsSystem() {
		owner = &p.MembershipID
	}
	if err := checkOwner(ctx, tx, p, authorization.ContactUpdate, owner, in.OwnerTeamID); err != nil {
		return Contact{}, err
	}
	fields, err := customfield.Validate(ctx, tx, p.OrganizationID, "contact", in.CustomFields, p.IsSystem())
	if err != nil {
		return Contact{}, err
	}
	fieldsJSON, _ := json.Marshal(fields)
	q := crmdb.New(tx)
	row, err := q.InsertContact(ctx, crmdb.InsertContactParams{
		ID: ids.New(), OrganizationID: p.OrganizationID, FirstName: text(in.FirstName), LastName: text(in.LastName), DisplayName: name,
		CompanyID: nullUUID(in.CompanyID), JobTitle: text(in.JobTitle), Address: text(in.Address), City: text(in.City),
		CountryCode: text(upper(in.CountryCode)), LifecycleStatus: in.LifecycleStatus, SourceType: text(in.SourceType),
		OwnerMembershipID: nullUUID(owner), OwnerTeamID: nullUUID(in.OwnerTeamID), CustomFields: fieldsJSON,
	})
	if err := fkError(err); err != nil {
		return Contact{}, err
	}
	for _, id := range idents {
		if _, err := q.InsertIdentity(ctx, crmdb.InsertIdentityParams{ID: ids.New(), OrganizationID: p.OrganizationID, ContactID: row.ID,
			IdentityType: id.Type, Namespace: "", NormalizedValue: id.Value, DisplayValue: id.Display, IsPrimary: id.Primary}); err != nil {
			return Contact{}, err
		}
	}
	for _, name := range in.Tags {
		t, err := tag.Ensure(ctx, tx, p.OrganizationID, name)
		if err != nil {
			return Contact{}, err
		}
		if err := q.TagContact(ctx, crmdb.TagContactParams{OrganizationID: p.OrganizationID, ContactID: row.ID, TagID: t.ID}); err != nil {
			return Contact{}, err
		}
	}
	if err := activity.Record(ctx, tx, activity.Entry{OrganizationID: p.OrganizationID, ActorID: p.MembershipID, ContactID: row.ID,
		Type: "contact.created", Description: "Contact created"}); err != nil {
		return Contact{}, err
	}
	if _, err := events.Append(ctx, tx, events.Event{OrganizationID: p.OrganizationID, Type: "contact.created", AggregateType: "contact",
		AggregateID: row.ID, AggregateVersion: row.Version, CorrelationID: requestinfo.From(ctx).RequestID}); err != nil {
		return Contact{}, err
	}
	return s.load(ctx, tx, p.OrganizationID, row.ID)
}

// ResolveOrCreate is identity resolution for inbound leads (B§7.3, T004/T005):
// one existing match is reused; several distinct matches need a person to
// decide; none creates a contact.
func (s *Service) ResolveOrCreate(ctx context.Context, tx pgx.Tx, p authorization.Principal, in CreateInput) (Contact, bool, error) {
	region, err := orgRegion(ctx, tx, p.OrganizationID)
	if err != nil {
		return Contact{}, false, err
	}
	idents, err := in.identities(region)
	if err != nil {
		return Contact{}, false, err
	}
	matches, err := matchIdentities(ctx, tx, p.OrganizationID, idents)
	if err != nil {
		return Contact{}, false, err
	}
	distinct := map[uuid.UUID]bool{}
	for _, m := range matches {
		distinct[m.ContactID] = true
	}
	switch len(distinct) {
	case 0:
		in.AllowDuplicate = true
		c, err := s.CreateTx(ctx, tx, p, in)
		return c, true, err
	case 1:
		c, err := s.load(ctx, tx, p.OrganizationID, matches[0].ContactID)
		return c, false, err
	default:
		return Contact{}, false, ambiguousError(ctx, tx, p, matches)
	}
}

// visibleMatches splits matches into those the caller may read and a count of
// the rest, so conflicts never reveal names or IDs outside the caller's scope
// (SPEC §6: unauthorized records are indistinguishable from missing ones).
func visibleMatches(ctx context.Context, tx pgx.Tx, p authorization.Principal, matches []Match) ([]Match, int, error) {
	var out []Match
	hidden := 0
	for _, m := range matches {
		if _, err := access(ctx, tx, p, m.ContactID, authorization.ContactRead, false); errors.Is(err, ErrNotFound) || errors.Is(err, authorization.ErrForbidden) {
			hidden++
			continue
		} else if err != nil {
			return nil, 0, err
		}
		out = append(out, m)
	}
	return out, hidden, nil
}

func duplicateError(ctx context.Context, tx pgx.Tx, p authorization.Principal, matches []Match) error {
	visible, hidden, err := visibleMatches(ctx, tx, p, matches)
	if err != nil {
		return err
	}
	e := apperr.Conflict("A contact with the same phone number or email already exists. Open it, or create anyway.")
	for _, m := range visible {
		e.Fields = append(e.Fields, respond.FieldError{Field: m.Type, Message: fmt.Sprintf("%s is used by %s (%s)", m.Value, m.DisplayName, m.ContactID)})
	}
	if hidden > 0 {
		e.Fields = append(e.Fields, respond.FieldError{Field: "contact", Message: "Also used by a contact you can't access. Ask its owner or a manager."})
	}
	return e
}

func ambiguousError(ctx context.Context, tx pgx.Tx, p authorization.Principal, matches []Match) error {
	visible, hidden, err := visibleMatches(ctx, tx, p, matches)
	if err != nil {
		return err
	}
	e := apperr.Conflict("These details match more than one contact. Choose the right contact first.")
	for _, m := range visible {
		e.Fields = append(e.Fields, respond.FieldError{Field: "contact_id", Message: fmt.Sprintf("%s (%s) via %s %s", m.DisplayName, m.ContactID, m.Type, m.Value)})
	}
	if hidden > 0 {
		e.Fields = append(e.Fields, respond.FieldError{Field: "contact_id", Message: "Also matches a contact you can't access."})
	}
	return e
}

// load reads a contact with identities and tags.
func (s *Service) load(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID) (Contact, error) {
	q := crmdb.New(tx)
	row, err := q.GetContact(ctx, crmdb.GetContactParams{OrganizationID: orgID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return Contact{}, ErrNotFound
	}
	if err != nil {
		return Contact{}, err
	}
	c := fromRow(row)
	if row.CompanyID.Valid {
		if co, err := q.GetCompany(ctx, crmdb.GetCompanyParams{OrganizationID: orgID, ID: row.CompanyID.UUID}); err == nil {
			c.CompanyName = &co.Name
		}
	}
	idents, err := q.ListIdentities(ctx, crmdb.ListIdentitiesParams{OrganizationID: orgID, ContactID: id})
	if err != nil {
		return Contact{}, err
	}
	c.Identities = make([]Identity, 0, len(idents))
	for _, i := range idents {
		ident := Identity{ID: i.ID, Type: i.IdentityType, Value: i.NormalizedValue, Display: i.DisplayValue, IsPrimary: i.IsPrimary}
		if i.VerifiedAt.Valid {
			t := i.VerifiedAt.Time
			ident.VerifiedAt = &t
		}
		c.Identities = append(c.Identities, ident)
		if i.IsPrimary && i.IdentityType == TypePhone {
			c.PrimaryPhone = &ident.Value
		}
		if i.IsPrimary && i.IdentityType == TypeEmail {
			c.PrimaryEmail = &ident.Value
		}
	}
	tags, err := q.ContactTags(ctx, crmdb.ContactTagsParams{OrganizationID: orgID, ContactID: id})
	if err != nil {
		return Contact{}, err
	}
	c.Tags = tag.FromRows(tags)
	return c, nil
}

// access loads the contact row and checks record scope for permission.
func access(ctx context.Context, tx pgx.Tx, p authorization.Principal, id uuid.UUID, perm string, lock bool) (crmdb.Contact, error) {
	vis, err := authorization.VisibilityFor(ctx, tx, p, perm)
	if err != nil {
		return crmdb.Contact{}, err
	}
	q := crmdb.New(tx)
	var row crmdb.Contact
	if lock {
		row, err = q.LockContact(ctx, crmdb.LockContactParams{OrganizationID: p.OrganizationID, ID: id})
	} else {
		row, err = q.GetContact(ctx, crmdb.GetContactParams{OrganizationID: p.OrganizationID, ID: id})
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return crmdb.Contact{}, ErrNotFound
	}
	if err == nil && !vis.Allows(row.OwnerMembershipID, row.OwnerTeamID) {
		// Whoever can see a lead or deal can read (and link to) its contact, so
		// an agent assigned a lead can work and convert it (B§7.1).
		if perm != authorization.ContactRead {
			return crmdb.Contact{}, ErrNotFound
		}
		ok, verr := viaLeadOrDeal(ctx, tx, p, id)
		if verr != nil {
			return crmdb.Contact{}, verr
		}
		if !ok {
			return crmdb.Contact{}, ErrNotFound
		}
	}
	return row, err
}

// viaLeadOrDeal reports whether the principal can see an active lead or deal
// for the contact under their lead.read or deal.read scope.
func viaLeadOrDeal(ctx context.Context, tx pgx.Tx, p authorization.Principal, contactID uuid.UUID) (bool, error) {
	for _, c := range []struct{ perm, table string }{{authorization.LeadRead, "leads"}, {authorization.DealRead, "deals"}} {
		vis, err := authorization.VisibilityFor(ctx, tx, p, c.perm)
		if errors.Is(err, authorization.ErrForbidden) {
			continue
		}
		if err != nil {
			return false, err
		}
		var found bool
		// The table name comes from the fixed list above, never from input.
		// nosemgrep: salesflow-sql-string-building
		err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM `+c.table+` WHERE organization_id = $1 AND contact_id = $2 AND deleted_at IS NULL
			AND ($3 OR owner_membership_id = ANY($4::uuid[]) OR owner_team_id = ANY($5::uuid[])))`,
			p.OrganizationID, contactID, vis.All, vis.MembershipIDs, vis.TeamIDs).Scan(&found)
		if err != nil || found {
			return found, err
		}
	}
	return false, nil
}

func (s *Service) Get(ctx context.Context, p authorization.Principal, id uuid.UUID) (Contact, error) {
	var out Contact
	err := database.InTenantTx(ctx, s.pool, p.OrganizationID, func(tx pgx.Tx) error {
		if _, err := access(ctx, tx, p, id, authorization.ContactRead, false); err != nil {
			return err
		}
		c, err := s.load(ctx, tx, p.OrganizationID, id)
		out = c
		return err
	})
	return out, err
}

// AccessibleTx exposes the scope check to other modules (leads, tasks).
func AccessibleTx(ctx context.Context, tx pgx.Tx, p authorization.Principal, id uuid.UUID) (crmdb.Contact, error) {
	row, err := access(ctx, tx, p, id, authorization.ContactRead, false)
	if err == nil && row.DeletedAt.Valid {
		return row, ErrNotFound
	}
	return row, err
}

type ListFilter struct {
	Query           string
	OwnerID         *uuid.UUID
	LifecycleStatus string
	CompanyID       *uuid.UUID
	TagID           *uuid.UUID
	StaleDays       int
	Deleted         bool
}

func (s *Service) List(ctx context.Context, p authorization.Principal, f ListFilter, page pagination.Params) ([]Contact, string, error) {
	var out []Contact
	var next string
	err := database.InTenantTx(ctx, s.pool, p.OrganizationID, func(tx pgx.Tx) error {
		vis, err := authorization.VisibilityFor(ctx, tx, p, authorization.ContactRead)
		if err != nil {
			return err
		}
		params := crmdb.ListContactsParams{OrganizationID: p.OrganizationID, Deleted: f.Deleted, AllVisible: vis.All,
			OwnerIds: vis.Owners(), TeamIds: vis.Teams(), OwnerMembershipID: nullUUID(f.OwnerID), CompanyID: nullUUID(f.CompanyID),
			TagID: nullUUID(f.TagID), RowLimit: int32(page.Limit + 1)}
		if q := strings.TrimSpace(f.Query); q != "" {
			params.Q = pgtype.Text{String: q, Valid: true}
			identityQ := strings.ToLower(q)
			// Mostly-digit queries search the normalized phone without its trunk 0.
			if raw := digitCount(q); raw >= 4 && raw*2 >= len(strings.ReplaceAll(q, " ", "")) {
				identityQ = phoneDigits(q)
			}
			params.QIdentity = pgtype.Text{String: identityQ, Valid: true}
		}
		if f.LifecycleStatus != "" {
			params.LifecycleStatus = pgtype.Text{String: f.LifecycleStatus, Valid: true}
		}
		if f.StaleDays > 0 {
			params.StaleBefore = pgtype.Timestamptz{Time: time.Now().AddDate(0, 0, -f.StaleDays), Valid: true}
		}
		if page.Cursor != nil {
			params.AfterCreatedAt = pgtype.Timestamptz{Time: page.Cursor.At, Valid: true}
			params.AfterID = uuid.NullUUID{UUID: page.Cursor.ID, Valid: true}
		}
		rows, err := crmdb.New(tx).ListContacts(ctx, params)
		if err != nil {
			return err
		}
		if len(rows) > page.Limit {
			last := rows[page.Limit-1]
			next = pagination.Encode(pagination.Cursor{Kind: "contacts", At: last.CreatedAt.Time, ID: last.ID})
			rows = rows[:page.Limit]
		}
		for _, r := range rows {
			c := fromRow(crmdb.Contact{ID: r.ID, OrganizationID: r.OrganizationID, FirstName: r.FirstName, LastName: r.LastName,
				DisplayName: r.DisplayName, CompanyID: r.CompanyID, JobTitle: r.JobTitle, Address: r.Address, City: r.City,
				CountryCode: r.CountryCode, LifecycleStatus: r.LifecycleStatus, SourceType: r.SourceType,
				OwnerMembershipID: r.OwnerMembershipID, OwnerTeamID: r.OwnerTeamID, CustomFields: r.CustomFields,
				LastContactedAt: r.LastContactedAt, MergedIntoID: r.MergedIntoID, Version: r.Version, DeletedAt: r.DeletedAt,
				CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt})
			c.CompanyName = textPtr(r.CompanyName)
			c.PrimaryPhone = nonEmpty(r.PrimaryPhone)
			c.PrimaryEmail = nonEmpty(r.PrimaryEmail)
			out = append(out, c)
		}
		return nil
	})
	return out, next, err
}

type UpdateInput struct {
	ExpectedVersion   int32          `json:"expected_version" validate:"required,min=1"`
	FirstName         *string        `json:"first_name" validate:"omitempty,max=100"`
	LastName          *string        `json:"last_name" validate:"omitempty,max=100"`
	DisplayName       *string        `json:"display_name" validate:"omitempty,max=200"`
	CompanyID         *uuid.UUID     `json:"company_id"`
	ClearCompany      bool           `json:"clear_company"`
	JobTitle          *string        `json:"job_title" validate:"omitempty,max=150"`
	Address           *string        `json:"address" validate:"omitempty,max=500"`
	City              *string        `json:"city" validate:"omitempty,max=100"`
	CountryCode       *string        `json:"country_code" validate:"omitempty,len=2"`
	LifecycleStatus   *string        `json:"lifecycle_status"`
	SourceType        *string        `json:"source_type" validate:"omitempty,max=50"`
	OwnerMembershipID *uuid.UUID     `json:"owner_membership_id"`
	OwnerTeamID       *uuid.UUID     `json:"owner_team_id"`
	ClearTeam         bool           `json:"clear_team"`
	CustomFields      map[string]any `json:"custom_fields"`
}

// Update edits a contact with optimistic locking.
func (s *Service) Update(ctx context.Context, p authorization.Principal, id uuid.UUID, in UpdateInput) (Contact, error) {
	var out Contact
	err := database.InTenantTx(ctx, s.pool, p.OrganizationID, func(tx pgx.Tx) error {
		row, err := access(ctx, tx, p, id, authorization.ContactUpdate, false)
		if err != nil {
			return err
		}
		if row.DeletedAt.Valid {
			return apperr.Conflict("Restore this contact before editing it.")
		}
		before := fromRow(row)
		first, last := pick(in.FirstName, row.FirstName), pick(in.LastName, row.LastName)
		display := in.DisplayName
		if display == nil && in.FirstName == nil && in.LastName == nil {
			display = &row.DisplayName
		}
		name, err := displayName(textPtr(first), textPtr(last), display)
		if err != nil {
			return err
		}
		lifecycle := row.LifecycleStatus
		if in.LifecycleStatus != nil {
			if !lifecycles[*in.LifecycleStatus] {
				return apperr.Field("lifecycle_status", "Unknown lifecycle status.")
			}
			lifecycle = *in.LifecycleStatus
		}
		owner, team := row.OwnerMembershipID, row.OwnerTeamID
		if in.OwnerMembershipID != nil && (!owner.Valid || owner.UUID != *in.OwnerMembershipID) {
			if err := checkOwner(ctx, tx, p, authorization.ContactUpdate, in.OwnerMembershipID, nil); err != nil {
				return err
			}
			owner = nullUUID(in.OwnerMembershipID)
		}
		if in.OwnerTeamID != nil {
			team = nullUUID(in.OwnerTeamID)
		} else if in.ClearTeam {
			team = uuid.NullUUID{}
		}
		company := row.CompanyID
		if in.CompanyID != nil {
			company = nullUUID(in.CompanyID)
		} else if in.ClearCompany {
			company = uuid.NullUUID{}
		}
		fields := customfield.Merge(row.CustomFields, nil)
		if in.CustomFields != nil {
			clean, err := customfield.Validate(ctx, tx, p.OrganizationID, "contact", in.CustomFields, true)
			if err != nil {
				return err
			}
			patch := map[string]any{}
			for k, v := range in.CustomFields {
				if v == nil {
					patch[k] = nil
				} else {
					patch[k] = clean[k]
				}
			}
			fields = customfield.Merge(row.CustomFields, patch)
		}
		fieldsJSON, _ := json.Marshal(fields)
		updated, err := crmdb.New(tx).UpdateContact(ctx, crmdb.UpdateContactParams{
			OrganizationID: p.OrganizationID, ID: id, ExpectedVersion: in.ExpectedVersion,
			FirstName: first, LastName: last, DisplayName: name, CompanyID: company,
			JobTitle: pick(in.JobTitle, row.JobTitle), Address: pick(in.Address, row.Address), City: pick(in.City, row.City),
			CountryCode: pick(upper(in.CountryCode), row.CountryCode), LifecycleStatus: lifecycle,
			SourceType: pick(in.SourceType, row.SourceType), OwnerMembershipID: owner, OwnerTeamID: team, CustomFields: fieldsJSON,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.VersionConflict
		}
		if err := fkError(err); err != nil {
			return err
		}
		after := fromRow(updated)
		changes := diff(before, after)
		if len(changes) > 0 {
			if err := activity.Record(ctx, tx, activity.Entry{OrganizationID: p.OrganizationID, ActorID: p.MembershipID, ContactID: id,
				Type: "contact.updated", Description: "Contact updated", Metadata: map[string]any{"fields": keys(changes)}}); err != nil {
				return err
			}
			if _, err := events.Append(ctx, tx, events.Event{OrganizationID: p.OrganizationID, Type: "contact.updated", AggregateType: "contact",
				AggregateID: id, AggregateVersion: updated.Version, Data: mustJSON(map[string]any{"fields": keys(changes)})}); err != nil {
				return err
			}
		}
		if before.OwnerMembershipID != nil && after.OwnerMembershipID != nil && *before.OwnerMembershipID != *after.OwnerMembershipID {
			if err := audit.Record(ctx, tx, audit.Entry{OrganizationID: p.OrganizationID, ActorType: audit.ActorUser, ActorID: p.UserID,
				Action: "contact.reassigned", ResourceType: "contact", ResourceID: id, Changes: map[string]audit.Change{"owner": changes["owner_membership_id"]}}); err != nil {
				return err
			}
		}
		c, err := s.load(ctx, tx, p.OrganizationID, id)
		out = c
		return err
	})
	return out, err
}

// SetDeleted archives (deleted=true) or restores a contact (CON-001).
func (s *Service) SetDeleted(ctx context.Context, p authorization.Principal, id uuid.UUID, deleted bool) (Contact, error) {
	var out Contact
	err := database.InTenantTx(ctx, s.pool, p.OrganizationID, func(tx pgx.Tx) error {
		if err := p.Require(authorization.ContactDelete); err != nil {
			return err
		}
		row, err := access(ctx, tx, p, id, authorization.ContactDelete, true)
		if err != nil {
			return err
		}
		if row.MergedIntoID.Valid {
			return apperr.Conflict("This contact was merged into another and can't be restored.")
		}
		at := pgtype.Timestamptz{}
		action := "contact.restored"
		if deleted {
			at, action = pgtype.Timestamptz{Time: time.Now(), Valid: true}, "contact.deleted"
		}
		if _, err := crmdb.New(tx).SetContactDeleted(ctx, crmdb.SetContactDeletedParams{OrganizationID: p.OrganizationID, ID: id, DeletedAt: at}); err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Entry{OrganizationID: p.OrganizationID, ActorType: audit.ActorUser, ActorID: p.UserID,
			Action: action, ResourceType: "contact", ResourceID: id}); err != nil {
			return err
		}
		c, err := s.load(ctx, tx, p.OrganizationID, id)
		out = c
		return err
	})
	return out, err
}

// FindMatches reports existing contacts that share the given phones/emails,
// so the UI can warn before creating a duplicate.
func (s *Service) FindMatches(ctx context.Context, p authorization.Principal, phones, emails []string) ([]Match, error) {
	if err := p.Require(authorization.ContactRead); err != nil {
		return nil, err
	}
	var out []Match
	err := database.InTenantTx(ctx, s.pool, p.OrganizationID, func(tx pgx.Tx) error {
		region, err := orgRegion(ctx, tx, p.OrganizationID)
		if err != nil {
			return err
		}
		in := CreateInput{}
		for _, ph := range phones {
			if v, err := NormalizePhone(ph, region); err == nil {
				in.Phones = append(in.Phones, v)
			}
		}
		for _, e := range emails {
			if v, err := NormalizeEmail(e); err == nil {
				in.Emails = append(in.Emails, v)
			}
		}
		idents, err := in.identities(region)
		if err != nil {
			return err
		}
		all, err := matchIdentities(ctx, tx, p.OrganizationID, idents)
		if err != nil {
			return err
		}
		out, _, err = visibleMatches(ctx, tx, p, all)
		return err
	})
	return out, err
}

// Duplicates lists likely duplicates of a contact: shared identities first,
// then similar names (CON-006).
func (s *Service) Duplicates(ctx context.Context, p authorization.Principal, id uuid.UUID) ([]Match, error) {
	var out []Match
	err := database.InTenantTx(ctx, s.pool, p.OrganizationID, func(tx pgx.Tx) error {
		row, err := access(ctx, tx, p, id, authorization.ContactRead, false)
		if err != nil {
			return err
		}
		q := crmdb.New(tx)
		idents, err := q.ListIdentities(ctx, crmdb.ListIdentitiesParams{OrganizationID: p.OrganizationID, ContactID: id})
		if err != nil {
			return err
		}
		var norm []normalizedIdentity
		for _, i := range idents {
			norm = append(norm, normalizedIdentity{Type: i.IdentityType, Value: i.NormalizedValue})
		}
		matches, err := matchIdentities(ctx, tx, p.OrganizationID, norm)
		if err != nil {
			return err
		}
		seen := map[uuid.UUID]bool{id: true}
		for _, m := range matches {
			if !seen[m.ContactID] {
				seen[m.ContactID] = true
				out = append(out, m)
			}
		}
		similar, err := q.SimilarContacts(ctx, crmdb.SimilarContactsParams{OrganizationID: p.OrganizationID, Name: row.DisplayName, ExcludeID: id})
		if err != nil {
			return err
		}
		for _, sc := range similar {
			if !seen[sc.ID] && sc.Score >= 0.5 {
				seen[sc.ID] = true
				out = append(out, Match{ContactID: sc.ID, DisplayName: sc.DisplayName, Type: "name", Value: fmt.Sprintf("%.0f%% similar", sc.Score*100)})
			}
		}
		out, _, err = visibleMatches(ctx, tx, p, out) // only suggest contacts the caller may open
		return err
	})
	return out, err
}

func fromRow(r crmdb.Contact) Contact {
	c := Contact{ID: r.ID, FirstName: textPtr(r.FirstName), LastName: textPtr(r.LastName), DisplayName: r.DisplayName,
		CompanyID: uuidPtr(r.CompanyID), JobTitle: textPtr(r.JobTitle), Address: textPtr(r.Address), City: textPtr(r.City),
		CountryCode: textPtr(r.CountryCode), LifecycleStatus: r.LifecycleStatus, SourceType: textPtr(r.SourceType),
		OwnerMembershipID: uuidPtr(r.OwnerMembershipID), OwnerTeamID: uuidPtr(r.OwnerTeamID), MergedIntoID: uuidPtr(r.MergedIntoID),
		Version: r.Version, CreatedAt: r.CreatedAt.Time, UpdatedAt: r.UpdatedAt.Time, CustomFields: map[string]any{}}
	_ = json.Unmarshal(r.CustomFields, &c.CustomFields)
	if r.LastContactedAt.Valid {
		t := r.LastContactedAt.Time
		c.LastContactedAt = &t
	}
	if r.DeletedAt.Valid {
		t := r.DeletedAt.Time
		c.DeletedAt = &t
	}
	return c
}

func diff(a, b Contact) map[string]audit.Change {
	out := map[string]audit.Change{}
	add := func(k string, x, y any) {
		if fmt.Sprint(x) != fmt.Sprint(y) {
			out[k] = audit.Change{Before: x, After: y}
		}
	}
	add("display_name", a.DisplayName, b.DisplayName)
	add("company_id", uuidStr(a.CompanyID), uuidStr(b.CompanyID))
	add("job_title", deref(a.JobTitle), deref(b.JobTitle))
	add("lifecycle_status", a.LifecycleStatus, b.LifecycleStatus)
	add("owner_membership_id", uuidStr(a.OwnerMembershipID), uuidStr(b.OwnerMembershipID))
	add("owner_team_id", uuidStr(a.OwnerTeamID), uuidStr(b.OwnerTeamID))
	add("city", deref(a.City), deref(b.City))
	add("custom_fields", mustJSONString(a.CustomFields), mustJSONString(b.CustomFields))
	return out
}

func keys(m map[string]audit.Change) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func mustJSON(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

func mustJSONString(v any) string { return string(mustJSON(v)) }

func text(s *string) pgtype.Text {
	if s == nil || strings.TrimSpace(*s) == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: strings.TrimSpace(*s), Valid: true}
}

// pick returns the new value when provided ("" clears), else the old one.
func pick(s *string, old pgtype.Text) pgtype.Text {
	if s == nil {
		return old
	}
	return text(s)
}

func textPtr(t pgtype.Text) *string {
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

func upper(s *string) *string {
	if s == nil {
		return nil
	}
	u := strings.ToUpper(strings.TrimSpace(*s))
	return &u
}

func nullUUID(id *uuid.UUID) uuid.NullUUID {
	if id == nil || *id == uuid.Nil {
		return uuid.NullUUID{}
	}
	return uuid.NullUUID{UUID: *id, Valid: true}
}

func uuidPtr(n uuid.NullUUID) *uuid.UUID {
	if !n.Valid {
		return nil
	}
	id := n.UUID
	return &id
}

func uuidStr(id *uuid.UUID) string {
	if id == nil {
		return ""
	}
	return id.String()
}

// fkError maps foreign-key violations (unknown company, team or owner in this
// organization) to a validation error.
func fkError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		field := "reference"
		switch {
		case strings.Contains(pgErr.ConstraintName, "company"):
			field = "company_id"
		case strings.Contains(pgErr.ConstraintName, "team"):
			field = "owner_team_id"
		case strings.Contains(pgErr.ConstraintName, "owner"), strings.Contains(pgErr.ConstraintName, "membership"):
			field = "owner_membership_id"
		}
		return apperr.Field(field, "Not found in this organization.")
	}
	return err
}

// FKError is exported for modules that reference contacts.
func FKError(err error) error { return fkError(err) }

func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
