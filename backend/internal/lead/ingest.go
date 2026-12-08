package lead

import (
	"context"
	"errors"
	"fmt"
	"github.com/Okemwag/rominopage/backend/internal/platform/validation"
	"slices"
	"strings"

	"github.com/Okemwag/rominopage/backend/db/generated/acquisitiondb"
	"github.com/Okemwag/rominopage/backend/internal/authorization"
	"github.com/Okemwag/rominopage/backend/internal/contact"
	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Intake targets a submitted field can map to. Anything else becomes a note
// line on the lead ("Label: value") so nothing the customer typed is lost.
const (
	FieldFirstName    = "first_name"
	FieldLastName     = "last_name"
	FieldFullName     = "full_name"
	FieldEmail        = "email"
	FieldPhone        = "phone"
	FieldJobTitle     = "job_title"
	FieldCity         = "city"
	FieldCompany      = "company"
	FieldMessage      = "message"
	FieldProduct      = "product_interest"
	FieldIgnore       = "ignore"
	customFieldPrefix = "custom:"
)

// IntakeTargets lists the mapping targets the UI offers.
var IntakeTargets = []string{FieldFirstName, FieldLastName, FieldFullName, FieldEmail, FieldPhone, FieldJobTitle,
	FieldCity, FieldCompany, FieldMessage, FieldProduct, FieldIgnore}

// ValidTarget accepts IntakeTargets and custom:<key>.
func ValidTarget(t string) bool {
	if strings.HasPrefix(t, customFieldPrefix) {
		return len(t) > len(customFieldPrefix) && len(t) <= 60
	}
	for _, v := range IntakeTargets {
		if v == t {
			return true
		}
	}
	return false
}

// IntakeField is one submitted answer.
type IntakeField struct {
	Key, Label, Value string
	// Target is where the value goes; empty means a note line.
	Target string
}

// IngestInput is an external submission: a Meta lead form, a website form.
type IngestInput struct {
	// Provider and ExternalID make ingestion idempotent (T003). Both empty
	// means the caller deduplicates.
	Provider, ExternalID string
	Title                string
	SourceType           string
	Fields               []IntakeField
	Attribution          map[string]string
	Tags                 []string
	// Consent, when the submitter agreed to be contacted, is recorded for
	// each channel they gave (email, phone).
	Consent *contact.ConsentInput
}

type IngestResult struct {
	LeadID, ContactID uuid.UUID
	// Duplicate: this external submission was already ingested.
	Duplicate bool
}

// IngestTx turns a submission into a contact (matched by phone or email
// when known) and an auto-assigned lead, inside the caller's tenant
// transaction, acting as the system (ADR 0007 §1).
func (s *Service) IngestTx(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, in IngestInput) (IngestResult, error) {
	q := acquisitiondb.New(tx)
	if in.ExternalID != "" {
		id, err := q.ExternalRef(ctx, acquisitiondb.ExternalRefParams{OrganizationID: orgID, Provider: in.Provider, ExternalID: in.ExternalID})
		if err == nil {
			return IngestResult{LeadID: id, Duplicate: true}, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return IngestResult{}, err
		}
	}
	region, err := contact.OrgRegion(ctx, tx, orgID)
	if err != nil {
		return IngestResult{}, err
	}
	p := authorization.SystemPrincipal(orgID)
	cin, notes, product := intakeContact(in.Fields, region)
	src := in.SourceType
	cin.SourceType = &src
	cin.Tags = in.Tags
	// Two submissions from the same person at once must find, not both
	// create, the contact: serialize intake per email or phone.
	for _, key := range intakeKeys(cin) {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", orgID.String()+"|"+key); err != nil {
			return IngestResult{}, err
		}
	}
	c, created, err := s.Contacts.ResolveOrCreate(ctx, tx, p, cin)
	var ae *apperr.Error
	if errors.As(err, &ae) && ae.Status == 409 {
		// Details match several contacts: keep the lead, flag the duplicate for review.
		cin.AllowDuplicate = true
		var cc contact.Contact
		cc, err = s.Contacts.CreateTx(ctx, tx, p, cin)
		c, created = cc, true
		notes = append(notes, "These details match more than one existing contact; review duplicates.")
	}
	if err != nil {
		return IngestResult{}, fmt.Errorf("intake contact: %w", err)
	}
	_ = created
	if in.Consent != nil {
		var channels []string
		if len(cin.Emails) > 0 {
			channels = append(channels, "email")
		}
		if len(cin.Phones) > 0 {
			channels = append(channels, "phone")
		}
		for _, ch := range channels {
			ci := *in.Consent
			ci.Channel = ch
			if err := s.Contacts.RecordConsentTx(ctx, tx, p, c.ID, ci); err != nil {
				return IngestResult{}, err
			}
		}
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = "New inquiry"
	}
	title = validation.Clip(title, 200)
	lin := CreateInput{Title: title, ContactID: &c.ID, SourceType: in.SourceType, Attribution: in.Attribution, Tags: in.Tags, AutoAssign: true}
	if len(notes) > 0 {
		req := strings.Join(notes, "\n")
		req = validation.Clip(req, 5000)
		lin.Requirements = &req
	}
	if product != "" {
		product = validation.Clip(product, 200)
		lin.ProductInterest = &product
	}
	res, err := s.CreateTx(ctx, tx, p, lin)
	if err != nil {
		return IngestResult{}, err
	}
	// The contact follows its first lead's owner.
	if res.Lead.OwnerMembershipID != nil {
		if err := s.Contacts.AdoptOwnerTx(ctx, tx, p, c.ID, *res.Lead.OwnerMembershipID); err != nil {
			return IngestResult{}, err
		}
	}
	if in.ExternalID != "" {
		n, err := q.InsertExternalRef(ctx, acquisitiondb.InsertExternalRefParams{OrganizationID: orgID, Provider: in.Provider,
			ExternalID: in.ExternalID, LeadID: res.Lead.ID})
		if err != nil {
			return IngestResult{}, err
		}
		if n == 0 {
			// A concurrent delivery won; roll back so only its lead remains.
			return IngestResult{}, ErrIngestRace
		}
	}
	return IngestResult{LeadID: res.Lead.ID, ContactID: c.ID}, nil
}

// ErrIngestRace: another worker ingested the same submission first. The
// caller's transaction must roll back; a retry then sees the reference.
var ErrIngestRace = errors.New("lead: submission ingested concurrently")

// intakeContact builds contact details from mapped fields. Values that fail
// validation (a malformed phone, say) become notes instead of failing.
func intakeContact(fields []IntakeField, region string) (contact.CreateInput, []string, string) {
	var in contact.CreateInput
	var notes []string
	var product string
	set := func(dst **string, v string, max int) {
		if *dst == nil && v != "" {
			v = validation.Clip(v, max)
			*dst = &v
		}
	}
	for _, f := range fields {
		v := strings.TrimSpace(f.Value)
		if v == "" || f.Target == FieldIgnore {
			continue
		}
		label := f.Label
		if label == "" {
			label = f.Key
		}
		switch f.Target {
		case FieldFirstName:
			set(&in.FirstName, v, 100)
		case FieldLastName:
			set(&in.LastName, v, 100)
		case FieldFullName:
			if in.FirstName == nil && in.LastName == nil {
				first, last, _ := strings.Cut(v, " ")
				set(&in.FirstName, first, 100)
				set(&in.LastName, strings.TrimSpace(last), 100)
			}
			set(&in.DisplayName, v, 200)
		case FieldEmail:
			if e, err := contact.NormalizeEmail(v); err == nil && len(in.Emails) < 10 {
				in.Emails = append(in.Emails, e)
			} else {
				notes = append(notes, label+": "+v)
			}
		case FieldPhone:
			if ph, err := contact.NormalizePhone(v, region); err == nil && len(in.Phones) < 10 {
				in.Phones = append(in.Phones, ph)
			} else {
				notes = append(notes, label+": "+v)
			}
		case FieldJobTitle:
			set(&in.JobTitle, v, 150)
		case FieldCity:
			set(&in.City, v, 100)
		case FieldProduct:
			if product == "" {
				product = v
			}
		case FieldMessage:
			notes = append(notes, v)
		default: // company, custom:<key>, unmapped
			notes = append(notes, label+": "+v)
		}
	}
	if in.FirstName == nil && in.LastName == nil && in.DisplayName == nil {
		switch {
		case len(in.Emails) > 0:
			in.DisplayName = &in.Emails[0]
		case len(in.Phones) > 0:
			in.DisplayName = &in.Phones[0]
		default:
			n := "Unknown visitor"
			in.DisplayName = &n
		}
	}
	return in, notes, product
}

// GuessTarget maps common field names (Meta's standard questions, typical
// website form names) to intake targets.
func GuessTarget(key string) string {
	k := strings.ToLower(strings.TrimSpace(key))
	k = strings.NewReplacer("-", "_", " ", "_").Replace(k)
	switch k {
	case "first_name", "firstname", "fname":
		return FieldFirstName
	case "last_name", "lastname", "surname", "lname":
		return FieldLastName
	case "full_name", "fullname", "name", "your_name":
		return FieldFullName
	case "email", "email_address", "e_mail", "work_email":
		return FieldEmail
	case "phone", "phone_number", "mobile", "mobile_number", "telephone", "tel", "whatsapp", "whatsapp_number":
		return FieldPhone
	case "job_title", "title", "position", "role":
		return FieldJobTitle
	case "city", "town", "location":
		return FieldCity
	case "company", "company_name", "business", "business_name", "organization", "organisation":
		return FieldCompany
	case "message", "comments", "comment", "notes", "enquiry", "inquiry", "details":
		return FieldMessage
	case "product", "product_interest", "service", "interested_in":
		return FieldProduct
	}
	return ""
}

// intakeKeys are the identities a contact will be matched on, sorted so
// concurrent intakes take their locks in the same order.
func intakeKeys(in contact.CreateInput) []string {
	var keys []string
	for _, e := range in.Emails {
		keys = append(keys, "e:"+strings.ToLower(strings.TrimSpace(e)))
	}
	for _, ph := range in.Phones {
		digits := strings.Map(func(r rune) rune {
			if r >= '0' && r <= '9' {
				return r
			}
			return -1
		}, ph)
		// The subscriber number, so 0722… and +254722… share a lock.
		if len(digits) > 9 {
			digits = digits[len(digits)-9:]
		}
		keys = append(keys, "p:"+digits)
	}
	slices.Sort(keys)
	return slices.Compact(keys)
}
