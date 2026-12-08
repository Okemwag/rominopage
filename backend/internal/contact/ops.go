package contact

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Okemwag/rominopage/backend/internal/platform/validation"
	"sort"
	"time"

	"github.com/Okemwag/rominopage/backend/db/generated/crmdb"
	"github.com/Okemwag/rominopage/backend/internal/activity"
	"github.com/Okemwag/rominopage/backend/internal/audit"
	"github.com/Okemwag/rominopage/backend/internal/authorization"
	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/events"
	"github.com/Okemwag/rominopage/backend/internal/platform/ids"
	"github.com/Okemwag/rominopage/backend/internal/platform/security"
	"github.com/Okemwag/rominopage/backend/internal/tag"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// AddIdentity attaches a phone, email or provider identity to a contact.
func (s *Service) AddIdentity(ctx context.Context, p authorization.Principal, contactID uuid.UUID, in IdentityInput) (Contact, error) {
	if !identityTypes[in.Type] {
		return Contact{}, apperr.Field("type", "Unknown identity type.")
	}
	var out Contact
	err := database.InTenantTx(ctx, s.pool, p.OrganizationID, func(tx pgx.Tx) error {
		if _, err := access(ctx, tx, p, contactID, authorization.ContactUpdate, true); err != nil {
			return err
		}
		region, err := orgRegion(ctx, tx, p.OrganizationID)
		if err != nil {
			return err
		}
		value, err := NormalizeIdentity(in.Type, in.Value, region)
		if err != nil {
			return err
		}
		q := crmdb.New(tx)
		existing, err := q.ListIdentities(ctx, crmdb.ListIdentitiesParams{OrganizationID: p.OrganizationID, ContactID: contactID})
		if err != nil {
			return err
		}
		hasType := false
		for _, e := range existing {
			hasType = hasType || e.IdentityType == in.Type
		}
		primary := in.IsPrimary || !hasType
		if primary {
			if err := q.ClearPrimaryIdentity(ctx, crmdb.ClearPrimaryIdentityParams{OrganizationID: p.OrganizationID, ContactID: contactID, IdentityType: in.Type}); err != nil {
				return err
			}
		}
		if _, err := q.InsertIdentity(ctx, crmdb.InsertIdentityParams{ID: ids.New(), OrganizationID: p.OrganizationID, ContactID: contactID,
			IdentityType: in.Type, NormalizedValue: value, DisplayValue: in.Value, IsPrimary: primary}); err != nil {
			return err
		}
		if err := activity.Record(ctx, tx, activity.Entry{OrganizationID: p.OrganizationID, ActorID: p.MembershipID, ContactID: contactID,
			Type: "contact.identity_added", Description: "Added " + in.Type}); err != nil {
			return err
		}
		out, err = s.load(ctx, tx, p.OrganizationID, contactID)
		return err
	})
	return out, err
}

func (s *Service) RemoveIdentity(ctx context.Context, p authorization.Principal, contactID, identityID uuid.UUID) error {
	return database.InTenantTx(ctx, s.pool, p.OrganizationID, func(tx pgx.Tx) error {
		if _, err := access(ctx, tx, p, contactID, authorization.ContactUpdate, true); err != nil {
			return err
		}
		q := crmdb.New(tx)
		ident, err := q.GetIdentity(ctx, crmdb.GetIdentityParams{OrganizationID: p.OrganizationID, ContactID: contactID, ID: identityID})
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("Identity not found.")
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM contact_verification_codes WHERE organization_id = $1 AND identity_id = $2", p.OrganizationID, identityID); err != nil {
			return err
		}
		if _, err := q.DeleteIdentity(ctx, crmdb.DeleteIdentityParams{OrganizationID: p.OrganizationID, ContactID: contactID, ID: identityID}); err != nil {
			return err
		}
		if ident.IsPrimary { // promote the oldest remaining identity of that type
			if _, err := tx.Exec(ctx, `UPDATE contact_identities SET is_primary = true WHERE id = (
				SELECT id FROM contact_identities WHERE organization_id = $1 AND contact_id = $2 AND identity_type = $3
				ORDER BY created_at LIMIT 1)`, p.OrganizationID, contactID, ident.IdentityType); err != nil {
				return err
			}
		}
		return activity.Record(ctx, tx, activity.Entry{OrganizationID: p.OrganizationID, ActorID: p.MembershipID, ContactID: contactID,
			Type: "contact.identity_removed", Description: "Removed " + ident.IdentityType})
	})
}

// Consent ------------------------------------------------------------------------

type Consent struct {
	ID            uuid.UUID      `json:"id"`
	Channel       string         `json:"channel"`
	Purpose       string         `json:"purpose"`
	LawfulBasis   string         `json:"lawful_basis"`
	Status        string         `json:"status"`
	Source        string         `json:"source"`
	Evidence      map[string]any `json:"evidence"`
	PolicyVersion *string        `json:"policy_version"`
	RecordedBy    *uuid.UUID     `json:"recorded_by"`
	CapturedAt    time.Time      `json:"captured_at"`
}

type ConsentInput struct {
	Channel       string         `json:"channel" validate:"required,oneof=whatsapp sms email phone"`
	Purpose       string         `json:"purpose" validate:"required,oneof=marketing service transactional"`
	LawfulBasis   string         `json:"lawful_basis" validate:"required,oneof=consent contract legitimate_interest legal_obligation"`
	Status        string         `json:"status" validate:"required,oneof=granted withdrawn"`
	Source        string         `json:"source" validate:"required,max=100"`
	Evidence      map[string]any `json:"evidence"`
	PolicyVersion *string        `json:"policy_version" validate:"omitempty,max=50"`
}

// RecordConsent appends a consent decision (CON-009; B§31.3). History is
// immutable; the latest record per channel and purpose is current.
func (s *Service) RecordConsent(ctx context.Context, p authorization.Principal, contactID uuid.UUID, in ConsentInput) (Consent, error) {
	var out Consent
	err := database.InTenantTx(ctx, s.pool, p.OrganizationID, func(tx pgx.Tx) error {
		if _, err := access(ctx, tx, p, contactID, authorization.ContactUpdate, false); err != nil {
			return err
		}
		ev := in.Evidence
		if ev == nil {
			ev = map[string]any{}
		}
		evJSON, _ := json.Marshal(ev)
		row, err := crmdb.New(tx).InsertConsent(ctx, crmdb.InsertConsentParams{ID: ids.New(), OrganizationID: p.OrganizationID, ContactID: contactID,
			Channel: in.Channel, Purpose: in.Purpose, LawfulBasis: in.LawfulBasis, Status: in.Status, Source: in.Source,
			Evidence: evJSON, PolicyVersion: text(in.PolicyVersion), RecordedBy: p.Actor()})
		if err != nil {
			return err
		}
		out = consentFromRow(row)
		return activity.Record(ctx, tx, activity.Entry{OrganizationID: p.OrganizationID, ActorID: p.MembershipID, ContactID: contactID,
			Type: "contact.consent_" + in.Status, Description: fmt.Sprintf("%s consent for %s %s", in.Purpose, in.Channel, in.Status)})
	})
	return out, err
}

func (s *Service) ListConsents(ctx context.Context, p authorization.Principal, contactID uuid.UUID) ([]Consent, error) {
	var out []Consent
	err := database.InTenantTx(ctx, s.pool, p.OrganizationID, func(tx pgx.Tx) error {
		if _, err := access(ctx, tx, p, contactID, authorization.ContactRead, false); err != nil {
			return err
		}
		rows, err := crmdb.New(tx).ListConsents(ctx, crmdb.ListConsentsParams{OrganizationID: p.OrganizationID, ContactID: contactID})
		for _, r := range rows {
			out = append(out, consentFromRow(r))
		}
		return err
	})
	return out, err
}

func consentFromRow(r crmdb.ConsentRecord) Consent {
	c := Consent{ID: r.ID, Channel: r.Channel, Purpose: r.Purpose, LawfulBasis: r.LawfulBasis, Status: r.Status, Source: r.Source,
		PolicyVersion: textPtr(r.PolicyVersion), RecordedBy: uuidPtr(r.RecordedBy), CapturedAt: r.CapturedAt.Time, Evidence: map[string]any{}}
	_ = json.Unmarshal(r.Evidence, &c.Evidence)
	return c
}

// Tags ------------------------------------------------------------------------------

func (s *Service) AddTag(ctx context.Context, p authorization.Principal, contactID uuid.UUID, name string) (tag.Tag, error) {
	var out tag.Tag
	err := database.InTenantTx(ctx, s.pool, p.OrganizationID, func(tx pgx.Tx) error {
		if _, err := access(ctx, tx, p, contactID, authorization.ContactUpdate, false); err != nil {
			return err
		}
		t, err := tag.Ensure(ctx, tx, p.OrganizationID, name)
		if err != nil {
			return err
		}
		out = t
		if err := crmdb.New(tx).TagContact(ctx, crmdb.TagContactParams{OrganizationID: p.OrganizationID, ContactID: contactID, TagID: t.ID}); err != nil {
			return err
		}
		_, err = events.Append(ctx, tx, events.Event{OrganizationID: p.OrganizationID, Type: "contact.tag_added", AggregateType: "contact",
			AggregateID: contactID, Data: mustJSON(map[string]any{"tag_id": t.ID, "tag": t.Name})})
		return err
	})
	return out, err
}

func (s *Service) RemoveTag(ctx context.Context, p authorization.Principal, contactID, tagID uuid.UUID) error {
	return database.InTenantTx(ctx, s.pool, p.OrganizationID, func(tx pgx.Tx) error {
		if _, err := access(ctx, tx, p, contactID, authorization.ContactUpdate, false); err != nil {
			return err
		}
		return crmdb.New(tx).UntagContact(ctx, crmdb.UntagContactParams{OrganizationID: p.OrganizationID, ContactID: contactID, TagID: tagID})
	})
}

// Bulk update (CON-012) ---------------------------------------------------------------

type BulkInput struct {
	ContactIDs        []uuid.UUID `json:"contact_ids" validate:"required,min=1,max=500"`
	OwnerMembershipID *uuid.UUID  `json:"owner_membership_id"`
	LifecycleStatus   *string     `json:"lifecycle_status"`
	AddTags           []string    `json:"add_tags" validate:"max=10"`
	RemoveTagIDs      []uuid.UUID `json:"remove_tag_ids" validate:"max=10"`
}

type BulkResult struct {
	Updated int `json:"updated"`
	Skipped int `json:"skipped"`
}

// BulkUpdate applies the same change to many contacts. Contacts outside the
// caller's scope are skipped, not errors.
func (s *Service) BulkUpdate(ctx context.Context, p authorization.Principal, in BulkInput) (BulkResult, error) {
	if in.LifecycleStatus != nil && !lifecycles[*in.LifecycleStatus] {
		return BulkResult{}, apperr.Field("lifecycle_status", "Unknown lifecycle status.")
	}
	var res BulkResult
	err := database.InTenantTx(ctx, s.pool, p.OrganizationID, func(tx pgx.Tx) error {
		if in.OwnerMembershipID != nil {
			if err := checkOwner(ctx, tx, p, authorization.ContactUpdate, in.OwnerMembershipID, nil); err != nil {
				return err
			}
		}
		var tags []tag.Tag
		for _, n := range in.AddTags {
			t, err := tag.Ensure(ctx, tx, p.OrganizationID, n)
			if err != nil {
				return err
			}
			tags = append(tags, t)
		}
		q := crmdb.New(tx)
		for _, id := range in.ContactIDs {
			row, err := access(ctx, tx, p, id, authorization.ContactUpdate, true)
			if errors.Is(err, ErrNotFound) || (err == nil && row.DeletedAt.Valid) {
				res.Skipped++
				continue
			}
			if err != nil {
				return err
			}
			if in.OwnerMembershipID != nil || in.LifecycleStatus != nil {
				lifecycle := row.LifecycleStatus
				if in.LifecycleStatus != nil {
					lifecycle = *in.LifecycleStatus
				}
				owner := row.OwnerMembershipID
				if in.OwnerMembershipID != nil {
					owner = nullUUID(in.OwnerMembershipID)
				}
				if _, err := q.UpdateContact(ctx, crmdb.UpdateContactParams{OrganizationID: p.OrganizationID, ID: id, ExpectedVersion: row.Version,
					FirstName: row.FirstName, LastName: row.LastName, DisplayName: row.DisplayName, CompanyID: row.CompanyID, JobTitle: row.JobTitle,
					Address: row.Address, City: row.City, CountryCode: row.CountryCode, LifecycleStatus: lifecycle, SourceType: row.SourceType,
					OwnerMembershipID: owner, OwnerTeamID: row.OwnerTeamID, CustomFields: row.CustomFields}); err != nil {
					return err
				}
			}
			for _, t := range tags {
				if err := q.TagContact(ctx, crmdb.TagContactParams{OrganizationID: p.OrganizationID, ContactID: id, TagID: t.ID}); err != nil {
					return err
				}
			}
			for _, tid := range in.RemoveTagIDs {
				if err := q.UntagContact(ctx, crmdb.UntagContactParams{OrganizationID: p.OrganizationID, ContactID: id, TagID: tid}); err != nil {
					return err
				}
			}
			res.Updated++
		}
		return audit.Record(ctx, tx, audit.Entry{OrganizationID: p.OrganizationID, ActorType: audit.ActorUser, ActorID: p.UserID,
			Action: "contact.bulk_updated", ResourceType: "contact", Changes: map[string]audit.Change{"count": {After: res.Updated}}})
	})
	return res, err
}

// Merge (CON-007) -------------------------------------------------------------------------

type MergeInput struct {
	SurvivingContactID uuid.UUID `json:"surviving_contact_id" validate:"required"`
	MergedContactID    uuid.UUID `json:"merged_contact_id" validate:"required"`
}

// Merge folds one contact into another in a single transaction: identities,
// tags, leads, deals, tasks, appointments, notes, activities and consent move
// to the survivor; empty survivor fields are filled; a snapshot is kept.
// Both rows are locked in a fixed order so concurrent merges serialize.
func (s *Service) Merge(ctx context.Context, p authorization.Principal, in MergeInput) (Contact, error) {
	if err := p.Require(authorization.ContactMerge); err != nil {
		return Contact{}, err
	}
	if in.SurvivingContactID == in.MergedContactID {
		return Contact{}, apperr.Field("merged_contact_id", "Choose two different contacts.")
	}
	var out Contact
	err := database.InTenantTx(ctx, s.pool, p.OrganizationID, func(tx pgx.Tx) error {
		first, second := in.SurvivingContactID, in.MergedContactID
		if second.String() < first.String() {
			first, second = second, first
		}
		rows := map[uuid.UUID]crmdb.Contact{}
		for _, id := range []uuid.UUID{first, second} {
			row, err := access(ctx, tx, p, id, authorization.ContactUpdate, true)
			if err != nil {
				return err
			}
			if row.DeletedAt.Valid {
				return apperr.Conflict("Both contacts must be active to merge. One was deleted or already merged.")
			}
			rows[id] = row
		}
		survivor, merged := rows[in.SurvivingContactID], rows[in.MergedContactID]
		q := crmdb.New(tx)
		org, sid, mid := p.OrganizationID, survivor.ID, merged.ID

		mergedFull, err := s.load(ctx, tx, org, mid)
		if err != nil {
			return err
		}
		snapshot, _ := json.Marshal(mergedFull)
		if err := q.InsertMergeHistory(ctx, crmdb.InsertMergeHistoryParams{ID: ids.New(), OrganizationID: org, SurvivingContactID: sid,
			MergedContactID: mid, MergedBy: p.MembershipID, Snapshot: snapshot}); err != nil {
			return err
		}
		if err := q.MoveIdentities(ctx, crmdb.MoveIdentitiesParams{OrganizationID: org, FromContactID: mid, ToContactID: sid}); err != nil {
			return err
		}
		if err := q.DeleteRemainingIdentities(ctx, crmdb.DeleteRemainingIdentitiesParams{OrganizationID: org, ContactID: mid}); err != nil {
			return err
		}
		if err := q.MoveContactTags(ctx, crmdb.MoveContactTagsParams{OrganizationID: org, FromContactID: mid, ToContactID: sid}); err != nil {
			return err
		}
		if err := q.DeleteContactTags(ctx, crmdb.DeleteContactTagsParams{OrganizationID: org, ContactID: mid}); err != nil {
			return err
		}
		for _, stmt := range []string{
			"UPDATE leads SET contact_id = $3, updated_at = now() WHERE organization_id = $1 AND contact_id = $2",
			"UPDATE deals SET contact_id = $3, updated_at = now() WHERE organization_id = $1 AND contact_id = $2",
			"UPDATE tasks SET contact_id = $3, updated_at = now() WHERE organization_id = $1 AND contact_id = $2",
			"UPDATE appointments SET contact_id = $3, updated_at = now() WHERE organization_id = $1 AND contact_id = $2",
			"UPDATE notes SET entity_id = $3 WHERE organization_id = $1 AND entity_type = 'contact' AND entity_id = $2",
			"UPDATE activities SET contact_id = $3 WHERE organization_id = $1 AND contact_id = $2",
			// WhatsApp threads follow the person (and their erasure).
			"UPDATE conversations SET contact_id = $3, version = version + 1, updated_at = now() WHERE organization_id = $1 AND contact_id = $2",
			// Consent history is immutable, so it is copied with provenance.
			`INSERT INTO consent_records (id, organization_id, contact_id, channel, purpose, lawful_basis, status, source, evidence, policy_version, recorded_by, captured_at)
			 SELECT gen_random_uuid(), organization_id, $3, channel, purpose, lawful_basis, status, source,
			        evidence || jsonb_build_object('merged_from_contact_id', $2::uuid), policy_version, recorded_by, captured_at
			 FROM consent_records WHERE organization_id = $1 AND contact_id = $2`,
		} {
			if _, err := tx.Exec(ctx, stmt, org, mid, sid); err != nil {
				return fmt.Errorf("merge: %w", err)
			}
		}
		// Fill empty survivor fields from the merged contact.
		fill := func(a, b pgtype.Text) pgtype.Text {
			if a.Valid {
				return a
			}
			return b
		}
		company := survivor.CompanyID
		if !company.Valid {
			company = merged.CompanyID
		}
		fields := map[string]any{}
		_ = json.Unmarshal(merged.CustomFields, &fields)
		survivorFields := map[string]any{}
		_ = json.Unmarshal(survivor.CustomFields, &survivorFields)
		for k, v := range survivorFields {
			fields[k] = v
		}
		fieldsJSON, _ := json.Marshal(fields)
		updated, err := q.UpdateContact(ctx, crmdb.UpdateContactParams{OrganizationID: org, ID: sid, ExpectedVersion: survivor.Version,
			FirstName: fill(survivor.FirstName, merged.FirstName), LastName: fill(survivor.LastName, merged.LastName), DisplayName: survivor.DisplayName,
			CompanyID: company, JobTitle: fill(survivor.JobTitle, merged.JobTitle), Address: fill(survivor.Address, merged.Address),
			City: fill(survivor.City, merged.City), CountryCode: fill(survivor.CountryCode, merged.CountryCode), LifecycleStatus: survivor.LifecycleStatus,
			SourceType: fill(survivor.SourceType, merged.SourceType), OwnerMembershipID: survivor.OwnerMembershipID, OwnerTeamID: survivor.OwnerTeamID,
			CustomFields: fieldsJSON})
		if err != nil {
			return err
		}
		if err := q.MarkContactMerged(ctx, crmdb.MarkContactMergedParams{OrganizationID: org, ID: mid, MergedIntoID: uuid.NullUUID{UUID: sid, Valid: true}}); err != nil {
			return err
		}
		if err := activity.Record(ctx, tx, activity.Entry{OrganizationID: org, ActorID: p.MembershipID, ContactID: sid,
			Type: "contact.merged", Description: "Merged a duplicate contact into this one", Metadata: map[string]any{"merged_contact_id": mid}}); err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.Entry{OrganizationID: org, ActorType: audit.ActorUser, ActorID: p.UserID,
			Action: "contact.merged", ResourceType: "contact", ResourceID: sid, Changes: map[string]audit.Change{"merged_contact_id": {After: mid}}}); err != nil {
			return err
		}
		if _, err := events.Append(ctx, tx, events.Event{OrganizationID: org, Type: "contact.merged", AggregateType: "contact", AggregateID: sid,
			AggregateVersion: updated.Version, Data: mustJSON(map[string]any{"merged_contact_id": mid})}); err != nil {
			return err
		}
		out, err = s.load(ctx, tx, org, sid)
		return err
	})
	return out, err
}

// Privacy (CON-014) ---------------------------------------------------------------------

// ExportData returns everything held about a contact for a data access
// request, including leads, deals and the timeline.
func (s *Service) ExportData(ctx context.Context, p authorization.Principal, contactID uuid.UUID) (map[string]any, error) {
	if err := p.Require(authorization.DataExport); err != nil {
		return nil, err
	}
	out := map[string]any{"exported_at": time.Now().UTC()}
	err := database.InTenantTx(ctx, s.pool, p.OrganizationID, func(tx pgx.Tx) error {
		if _, err := access(ctx, tx, p, contactID, authorization.ContactRead, false); err != nil {
			return err
		}
		c, err := s.load(ctx, tx, p.OrganizationID, contactID)
		if err != nil {
			return err
		}
		out["contact"] = c
		sections := map[string]string{
			"consents":     "SELECT to_jsonb(r) FROM consent_records r WHERE organization_id = $1 AND contact_id = $2 ORDER BY captured_at",
			"leads":        "SELECT to_jsonb(r) - 'organization_id' FROM leads r WHERE organization_id = $1 AND contact_id = $2 ORDER BY created_at",
			"deals":        "SELECT to_jsonb(r) - 'organization_id' FROM deals r WHERE organization_id = $1 AND contact_id = $2 ORDER BY created_at",
			"tasks":        "SELECT to_jsonb(r) - 'organization_id' FROM tasks r WHERE organization_id = $1 AND contact_id = $2 ORDER BY created_at",
			"appointments": "SELECT to_jsonb(r) - 'organization_id' FROM appointments r WHERE organization_id = $1 AND contact_id = $2 ORDER BY starts_at",
			"notes":        "SELECT jsonb_build_object('body', body, 'created_at', created_at) FROM notes WHERE organization_id = $1 AND entity_type = 'contact' AND entity_id = $2 AND deleted_at IS NULL",
			"activities":   "SELECT jsonb_build_object('type', activity_type, 'description', description, 'occurred_at', occurred_at) FROM activities WHERE organization_id = $1 AND contact_id = $2 ORDER BY occurred_at",
		}
		names := make([]string, 0, len(sections))
		for k := range sections {
			names = append(names, k)
		}
		sort.Strings(names)
		for _, name := range names {
			rows, err := tx.Query(ctx, sections[name], p.OrganizationID, contactID)
			if err != nil {
				return err
			}
			items, err := pgx.CollectRows(rows, pgx.RowTo[map[string]any])
			if err != nil {
				return err
			}
			out[name] = items
		}
		return audit.Record(ctx, tx, audit.Entry{OrganizationID: p.OrganizationID, ActorType: audit.ActorUser, ActorID: p.UserID,
			Action: "contact.data_exported", ResourceType: "contact", ResourceID: contactID})
	})
	return out, err
}

// Erase anonymizes a contact for a deletion request: personal fields,
// identities, tags, notes, form answers and (through hooks) WhatsApp
// messages and attachments are removed; the record ID stays so linked deals
// and financial history remain consistent.
func (s *Service) Erase(ctx context.Context, p authorization.Principal, contactID uuid.UUID) error {
	if err := p.Require(authorization.ContactDelete); err != nil {
		return err
	}
	if err := p.Require(authorization.DataExport); err != nil {
		return err
	}
	return database.InTenantTx(ctx, s.pool, p.OrganizationID, func(tx pgx.Tx) error {
		if _, err := access(ctx, tx, p, contactID, authorization.ContactDelete, true); err != nil {
			return err
		}
		q := crmdb.New(tx)
		for _, stmt := range []string{
			"DELETE FROM contact_verification_codes WHERE organization_id = $1 AND identity_id IN (SELECT id FROM contact_identities WHERE organization_id = $1 AND contact_id = $2)",
			"DELETE FROM contact_identities WHERE organization_id = $1 AND contact_id = $2",
			"DELETE FROM contact_tags WHERE organization_id = $1 AND contact_id = $2",
			// Note text can hold personal data, so it's overwritten, not just hidden.
			"UPDATE notes SET body = '[erased]', deleted_at = COALESCE(deleted_at, now()), updated_at = now() WHERE organization_id = $1 AND entity_type = 'contact' AND entity_id = $2",
			// Merge snapshots copy the merged contact's details.
			`UPDATE contact_merge_history SET snapshot = '{"erased": true}'::jsonb WHERE organization_id = $1 AND (merged_contact_id = $2 OR surviving_contact_id = $2)`,
			// Raw website form answers and where they were sent from.
			"UPDATE form_submissions SET data = '{}'::jsonb, page_url = NULL, referrer = NULL, ip_hash = NULL WHERE organization_id = $1 AND contact_id = $2",
			// Lead notifications quote the lead's title, which names the person.
			`UPDATE notifications SET title = 'Lead update', body = '[erased]'
			 WHERE organization_id = $1 AND entity_type = 'lead'
			   AND entity_id IN (SELECT id FROM leads WHERE organization_id = $1 AND contact_id = $2)`,
		} {
			if _, err := tx.Exec(ctx, stmt, p.OrganizationID, contactID); err != nil {
				return err
			}
		}
		for _, hook := range s.eraseHooks {
			if err := hook(ctx, tx, p.OrganizationID, contactID); err != nil {
				return err
			}
		}
		if err := q.EraseContact(ctx, crmdb.EraseContactParams{OrganizationID: p.OrganizationID, ID: contactID}); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{OrganizationID: p.OrganizationID, ActorType: audit.ActorUser, ActorID: p.UserID,
			Action: "contact.erased", ResourceType: "contact", ResourceID: contactID})
	})
}

// Verification codes for contact email identities ----------------------------------------

const contactCodeTTL = 30 * time.Minute

var ErrNotEmail = apperr.Field("identity_id", "Only email addresses can be verified by code for now.")

// SendVerification emails the contact a code to confirm their address.
func (s *Service) SendVerification(ctx context.Context, p authorization.Principal, contactID, identityID uuid.UUID) error {
	return database.InTenantTx(ctx, s.pool, p.OrganizationID, func(tx pgx.Tx) error {
		if _, err := access(ctx, tx, p, contactID, authorization.ContactUpdate, false); err != nil {
			return err
		}
		q := crmdb.New(tx)
		ident, err := q.GetIdentity(ctx, crmdb.GetIdentityParams{OrganizationID: p.OrganizationID, ContactID: contactID, ID: identityID})
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("Identity not found.")
		}
		if err != nil {
			return err
		}
		if ident.IdentityType != TypeEmail {
			return ErrNotEmail
		}
		if ident.VerifiedAt.Valid {
			return apperr.Conflict("This email address is already verified.")
		}
		if latest, err := q.LatestVerificationCode(ctx, crmdb.LatestVerificationCodeParams{OrganizationID: p.OrganizationID, IdentityID: identityID}); err == nil &&
			time.Since(latest.CreatedAt.Time) < time.Minute {
			return apperr.New(429, "RATE_LIMIT_EXCEEDED", "A code was sent moments ago. Wait a minute before sending another.")
		}
		if err := q.ConsumeVerificationCode(ctx, crmdb.ConsumeVerificationCodeParams{OrganizationID: p.OrganizationID, IdentityID: identityID}); err != nil {
			return err
		}
		codeID := ids.New()
		if err := q.InsertVerificationCode(ctx, crmdb.InsertVerificationCodeParams{ID: codeID, OrganizationID: p.OrganizationID, IdentityID: identityID,
			CodeSalt: []byte{0}, CodeHash: security.HashToken(ids.New().String()), CreatedBy: p.MembershipID,
			ExpiresAt: pgtype.Timestamptz{Time: time.Now().Add(contactCodeTTL), Valid: true}}); err != nil {
			return err
		}
		_, err = s.jobs.InsertTx(ctx, tx, DeliverCodeArgs{OrganizationID: p.OrganizationID, CodeID: codeID}, nil)
		return err
	})
}

// ConfirmVerification checks the code the contact read back and marks the
// address verified.
func (s *Service) ConfirmVerification(ctx context.Context, p authorization.Principal, contactID, identityID uuid.UUID, code string) (Contact, error) {
	var out Contact
	var codeErr error
	err := database.InTenantTx(ctx, s.pool, p.OrganizationID, func(tx pgx.Tx) error {
		if _, err := access(ctx, tx, p, contactID, authorization.ContactUpdate, false); err != nil {
			return err
		}
		q := crmdb.New(tx)
		if _, err := q.GetIdentity(ctx, crmdb.GetIdentityParams{OrganizationID: p.OrganizationID, ContactID: contactID, ID: identityID}); err != nil {
			return apperr.NotFound("Identity not found.")
		}
		row, err := q.LatestVerificationCode(ctx, crmdb.LatestVerificationCodeParams{OrganizationID: p.OrganizationID, IdentityID: identityID})
		if errors.Is(err, pgx.ErrNoRows) {
			codeErr = apperr.Field("code", "That code is incorrect or has expired. Send a new one.")
			return nil
		}
		if err != nil {
			return err
		}
		// Spend the guess atomically so parallel requests can't exceed the cap.
		if _, err := q.ClaimVerificationAttempt(ctx, crmdb.ClaimVerificationAttemptParams{OrganizationID: p.OrganizationID, ID: row.ID, MaxAttempts: security.MaxOTPAttempts}); errors.Is(err, pgx.ErrNoRows) {
			codeErr = apperr.New(429, "RATE_LIMIT_EXCEEDED", "Too many incorrect codes. Send a new one.")
			return nil
		} else if err != nil {
			return err
		}
		if len(row.CodeSalt) < 16 || !security.VerifyOTP(row.CodeSalt, row.CodeHash, code) {
			codeErr = apperr.Field("code", "That code is incorrect or has expired.")
			return nil // keep the attempt
		}
		if err := q.ConsumeVerificationCode(ctx, crmdb.ConsumeVerificationCodeParams{OrganizationID: p.OrganizationID, IdentityID: identityID}); err != nil {
			return err
		}
		if err := q.SetIdentityVerified(ctx, crmdb.SetIdentityVerifiedParams{OrganizationID: p.OrganizationID, ID: identityID}); err != nil {
			return err
		}
		if err := activity.Record(ctx, tx, activity.Entry{OrganizationID: p.OrganizationID, ActorID: p.MembershipID, ContactID: contactID,
			Type: "contact.email_verified", Description: "Email address verified by code"}); err != nil {
			return err
		}
		out, err = s.load(ctx, tx, p.OrganizationID, contactID)
		return err
	})
	if err == nil && codeErr != nil {
		return Contact{}, codeErr
	}
	return out, err
}

// MatchesTx returns contacts sharing any identity in the input (imports).
func (s *Service) MatchesTx(ctx context.Context, tx pgx.Tx, p authorization.Principal, in CreateInput) ([]Match, error) {
	region, err := orgRegion(ctx, tx, p.OrganizationID)
	if err != nil {
		return nil, err
	}
	idents, err := in.identities(region)
	if err != nil {
		return nil, err
	}
	return matchIdentities(ctx, tx, p.OrganizationID, idents)
}

// FillTx updates an existing contact from import data: provided fields
// overwrite, new identities and tags are added, nothing is removed.
func (s *Service) FillTx(ctx context.Context, tx pgx.Tx, p authorization.Principal, id uuid.UUID, in CreateInput) error {
	row, err := access(ctx, tx, p, id, authorization.ContactUpdate, true)
	if err != nil {
		return err
	}
	region, err := orgRegion(ctx, tx, p.OrganizationID)
	if err != nil {
		return err
	}
	idents, err := in.identities(region)
	if err != nil {
		return err
	}
	q := crmdb.New(tx)
	first, last := pick(in.FirstName, row.FirstName), pick(in.LastName, row.LastName)
	name := row.DisplayName
	if in.DisplayName != nil || in.FirstName != nil || in.LastName != nil {
		if name, err = displayName(textPtr(first), textPtr(last), in.DisplayName); err != nil {
			return err
		}
	}
	lifecycle := row.LifecycleStatus
	if in.LifecycleStatus != "" && lifecycles[in.LifecycleStatus] {
		lifecycle = in.LifecycleStatus
	}
	company := row.CompanyID
	if in.CompanyID != nil {
		company = nullUUID(in.CompanyID)
	}
	if _, err := q.UpdateContact(ctx, crmdb.UpdateContactParams{OrganizationID: p.OrganizationID, ID: id, ExpectedVersion: row.Version,
		FirstName: first, LastName: last, DisplayName: name, CompanyID: company, JobTitle: pick(in.JobTitle, row.JobTitle),
		Address: pick(in.Address, row.Address), City: pick(in.City, row.City), CountryCode: pick(upper(in.CountryCode), row.CountryCode),
		LifecycleStatus: lifecycle, SourceType: row.SourceType, OwnerMembershipID: row.OwnerMembershipID, OwnerTeamID: row.OwnerTeamID,
		CustomFields: row.CustomFields}); err != nil {
		return err
	}
	for _, ident := range idents {
		if _, err := q.InsertIdentity(ctx, crmdb.InsertIdentityParams{ID: ids.New(), OrganizationID: p.OrganizationID, ContactID: id,
			IdentityType: ident.Type, NormalizedValue: ident.Value, DisplayValue: ident.Display}); err != nil {
			return err
		}
	}
	for _, name := range in.Tags {
		t, err := tag.Ensure(ctx, tx, p.OrganizationID, name)
		if err != nil {
			return err
		}
		if err := q.TagContact(ctx, crmdb.TagContactParams{OrganizationID: p.OrganizationID, ContactID: id, TagID: t.ID}); err != nil {
			return err
		}
	}
	return activity.Record(ctx, tx, activity.Entry{OrganizationID: p.OrganizationID, ActorID: p.MembershipID, ContactID: id,
		Type: "contact.updated", Description: "Updated by import"})
}

// AdoptOwnerTx gives an unowned contact an owner (intake: the contact follows
// its first lead's owner). Contacts that already have an owner are left alone.
func (s *Service) AdoptOwnerTx(ctx context.Context, tx pgx.Tx, p authorization.Principal, contactID, ownerID uuid.UUID) error {
	var version int32
	err := tx.QueryRow(ctx, `UPDATE contacts SET owner_membership_id = $3, version = version + 1, updated_at = now()
		WHERE organization_id = $1 AND id = $2 AND owner_membership_id IS NULL AND deleted_at IS NULL RETURNING version`,
		p.OrganizationID, contactID, ownerID).Scan(&version)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.Entry{OrganizationID: p.OrganizationID, ActorType: audit.ActorSystem, Action: "contact.owner_assigned",
		ResourceType: "contact", ResourceID: contactID, Changes: map[string]audit.Change{"owner_membership_id": {After: ownerID.String()}}}); err != nil {
		return err
	}
	_, err = events.Append(ctx, tx, events.Event{OrganizationID: p.OrganizationID, Type: "contact.updated", AggregateType: "contact",
		AggregateID: contactID, AggregateVersion: version, Data: mustJSON(map[string]any{"owner_membership_id": ownerID})})
	return err
}

// RecordConsentTx appends a consent record inside the caller's transaction.
// Intake uses it for consent given on a form; the caller has authorized.
func (s *Service) RecordConsentTx(ctx context.Context, tx pgx.Tx, p authorization.Principal, contactID uuid.UUID, in ConsentInput) error {
	if err := validation.Struct(in); err != nil {
		return err
	}
	ev := in.Evidence
	if ev == nil {
		ev = map[string]any{}
	}
	evJSON, _ := json.Marshal(ev)
	if _, err := crmdb.New(tx).InsertConsent(ctx, crmdb.InsertConsentParams{ID: ids.New(), OrganizationID: p.OrganizationID, ContactID: contactID,
		Channel: in.Channel, Purpose: in.Purpose, LawfulBasis: in.LawfulBasis, Status: in.Status, Source: in.Source,
		Evidence: evJSON, PolicyVersion: text(in.PolicyVersion), RecordedBy: p.Actor()}); err != nil {
		return err
	}
	return activity.Record(ctx, tx, activity.Entry{OrganizationID: p.OrganizationID, ContactID: contactID,
		Type: "contact.consent_" + in.Status, Description: fmt.Sprintf("%s consent for %s %s", in.Purpose, in.Channel, in.Status)})
}
