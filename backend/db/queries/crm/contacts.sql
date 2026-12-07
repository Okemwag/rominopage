-- name: InsertContact :one
INSERT INTO contacts (id, organization_id, first_name, last_name, display_name, company_id, job_title, address, city,
    country_code, lifecycle_status, source_type, owner_membership_id, owner_team_id, custom_fields)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
RETURNING *;

-- name: GetContact :one
SELECT * FROM contacts WHERE organization_id = $1 AND id = $2;

-- name: LockContact :one
SELECT * FROM contacts WHERE organization_id = $1 AND id = $2 FOR UPDATE;

-- name: UpdateContact :one
UPDATE contacts SET
    first_name = $3, last_name = $4, display_name = $5, company_id = $6, job_title = $7, address = $8, city = $9,
    country_code = $10, lifecycle_status = $11, source_type = $12, owner_membership_id = $13, owner_team_id = $14,
    custom_fields = $15, version = version + 1, updated_at = now()
WHERE organization_id = $1 AND id = $2 AND version = @expected_version AND deleted_at IS NULL
RETURNING *;

-- name: SetContactDeleted :one
UPDATE contacts SET deleted_at = sqlc.narg('deleted_at'), version = version + 1, updated_at = now()
WHERE organization_id = $1 AND id = $2
RETURNING *;

-- name: MarkContactMerged :exec
UPDATE contacts SET merged_into_id = $3, deleted_at = now(), version = version + 1, updated_at = now()
WHERE organization_id = $1 AND id = $2;

-- name: TouchContactContacted :exec
UPDATE contacts SET last_contacted_at = GREATEST(COALESCE(last_contacted_at, $3), $3), updated_at = now()
WHERE organization_id = $1 AND id = $2;

-- name: EraseContact :exec
UPDATE contacts SET first_name = NULL, last_name = NULL, display_name = 'Erased contact', job_title = NULL,
    address = NULL, city = NULL, custom_fields = '{}'::jsonb, deleted_at = COALESCE(deleted_at, now()),
    version = version + 1, updated_at = now()
WHERE organization_id = $1 AND id = $2;

-- name: ListContacts :many
SELECT c.*, co.name AS company_name,
       COALESCE((SELECT ci.normalized_value FROM contact_identities ci WHERE ci.organization_id = c.organization_id AND ci.contact_id = c.id AND ci.identity_type = 'phone' ORDER BY ci.is_primary DESC, ci.created_at LIMIT 1), '')::text AS primary_phone,
       COALESCE((SELECT ci.normalized_value FROM contact_identities ci WHERE ci.organization_id = c.organization_id AND ci.contact_id = c.id AND ci.identity_type = 'email' ORDER BY ci.is_primary DESC, ci.created_at LIMIT 1), '')::text AS primary_email
FROM contacts c
LEFT JOIN companies co ON co.organization_id = c.organization_id AND co.id = c.company_id
WHERE c.organization_id = @organization_id
  AND (CASE WHEN @deleted::boolean THEN c.deleted_at IS NOT NULL AND c.merged_into_id IS NULL ELSE c.deleted_at IS NULL END)
  AND (@all_visible::boolean OR c.owner_membership_id = ANY(@owner_ids::uuid[]) OR c.owner_team_id = ANY(@team_ids::uuid[]))
  AND (sqlc.narg('q')::text IS NULL
       OR c.display_name ILIKE '%' || sqlc.narg('q')::text || '%'
       OR EXISTS (SELECT 1 FROM contact_identities ci WHERE ci.organization_id = c.organization_id AND ci.contact_id = c.id
                  AND ci.normalized_value ILIKE '%' || sqlc.narg('q_identity')::text || '%'))
  AND (sqlc.narg('owner_membership_id')::uuid IS NULL OR c.owner_membership_id = sqlc.narg('owner_membership_id')::uuid)
  AND (sqlc.narg('lifecycle_status')::text IS NULL OR c.lifecycle_status = sqlc.narg('lifecycle_status')::text)
  AND (sqlc.narg('company_id')::uuid IS NULL OR c.company_id = sqlc.narg('company_id')::uuid)
  AND (sqlc.narg('tag_id')::uuid IS NULL OR EXISTS (SELECT 1 FROM contact_tags ct WHERE ct.organization_id = c.organization_id AND ct.contact_id = c.id AND ct.tag_id = sqlc.narg('tag_id')::uuid))
  AND (sqlc.narg('stale_before')::timestamptz IS NULL OR COALESCE(c.last_contacted_at, c.created_at) < sqlc.narg('stale_before')::timestamptz)
  AND (sqlc.narg('after_created_at')::timestamptz IS NULL
       OR (c.created_at, c.id) < (sqlc.narg('after_created_at')::timestamptz, sqlc.narg('after_id')::uuid))
ORDER BY c.created_at DESC, c.id DESC
LIMIT @row_limit;

-- name: InsertIdentity :one
INSERT INTO contact_identities (id, organization_id, contact_id, identity_type, namespace, normalized_value, display_value, is_primary)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (organization_id, contact_id, identity_type, namespace, normalized_value) DO UPDATE SET display_value = EXCLUDED.display_value
RETURNING *;

-- name: ListIdentities :many
SELECT * FROM contact_identities WHERE organization_id = $1 AND contact_id = $2 ORDER BY identity_type, is_primary DESC, created_at;

-- name: GetIdentity :one
SELECT * FROM contact_identities WHERE organization_id = $1 AND contact_id = $2 AND id = $3;

-- name: DeleteIdentity :execrows
DELETE FROM contact_identities WHERE organization_id = $1 AND contact_id = $2 AND id = $3;

-- name: ClearPrimaryIdentity :exec
UPDATE contact_identities SET is_primary = false
WHERE organization_id = $1 AND contact_id = $2 AND identity_type = $3 AND is_primary;

-- name: SetIdentityVerified :exec
UPDATE contact_identities SET verified_at = now() WHERE organization_id = $1 AND id = $2;

-- name: MatchIdentities :many
SELECT DISTINCT ci.contact_id, ci.identity_type, ci.normalized_value, c.display_name
FROM contact_identities ci
JOIN contacts c ON c.organization_id = ci.organization_id AND c.id = ci.contact_id AND c.deleted_at IS NULL
WHERE ci.organization_id = @organization_id
  AND (ci.identity_type, ci.namespace, ci.normalized_value) IN (
      SELECT unnest(@types::text[]), unnest(@namespaces::text[]), unnest(@values::text[]));

-- name: SimilarContacts :many
SELECT c.id, c.display_name, similarity(c.display_name, @name::text)::real AS score
FROM contacts c
WHERE c.organization_id = @organization_id AND c.deleted_at IS NULL AND c.id <> @exclude_id
  AND c.display_name % @name::text
ORDER BY score DESC
LIMIT 10;

-- name: MoveIdentities :exec
UPDATE contact_identities AS src SET contact_id = @to_contact_id, is_primary = false
WHERE src.organization_id = @organization_id AND src.contact_id = @from_contact_id
  AND NOT EXISTS (
      SELECT 1 FROM contact_identities dst
      WHERE dst.organization_id = src.organization_id AND dst.contact_id = @to_contact_id
        AND dst.identity_type = src.identity_type AND dst.namespace = src.namespace AND dst.normalized_value = src.normalized_value);

-- name: DeleteRemainingIdentities :exec
DELETE FROM contact_identities WHERE organization_id = $1 AND contact_id = $2;

-- name: InsertVerificationCode :exec
INSERT INTO contact_verification_codes (id, organization_id, identity_id, code_salt, code_hash, created_by, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: GetVerificationCode :one
SELECT * FROM contact_verification_codes WHERE organization_id = $1 AND id = $2;

-- name: LatestVerificationCode :one
SELECT * FROM contact_verification_codes
WHERE organization_id = $1 AND identity_id = $2 AND consumed_at IS NULL AND expires_at > now()
ORDER BY created_at DESC LIMIT 1;

-- name: SetVerificationCode :exec
UPDATE contact_verification_codes SET code_salt = $3, code_hash = $4, attempts = 0
WHERE organization_id = $1 AND id = $2 AND consumed_at IS NULL;

-- name: ClaimVerificationAttempt :one
-- Atomically spends one guess so parallel requests can't exceed the cap.
UPDATE contact_verification_codes SET attempts = attempts + 1
WHERE organization_id = $1 AND id = $2 AND attempts < sqlc.arg(max_attempts)::int
RETURNING attempts;

-- name: ConsumeVerificationCode :exec
UPDATE contact_verification_codes SET consumed_at = now() WHERE organization_id = $1 AND identity_id = $2 AND consumed_at IS NULL;

-- name: InsertConsent :one
INSERT INTO consent_records (id, organization_id, contact_id, channel, purpose, lawful_basis, status, source, evidence, policy_version, recorded_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
RETURNING *;

-- name: ListConsents :many
SELECT * FROM consent_records WHERE organization_id = $1 AND contact_id = $2 ORDER BY captured_at DESC LIMIT 200;

-- name: InsertMergeHistory :exec
INSERT INTO contact_merge_history (id, organization_id, surviving_contact_id, merged_contact_id, merged_by, snapshot)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: InsertCompany :one
INSERT INTO companies (id, organization_id, name, legal_name, industry, website, email, phone, registration_number, address,
    city, country_code, size_range, owner_membership_id, custom_fields)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
RETURNING *;

-- name: GetCompany :one
SELECT * FROM companies WHERE organization_id = $1 AND id = $2;

-- name: UpdateCompany :one
UPDATE companies SET name = $3, legal_name = $4, industry = $5, website = $6, email = $7, phone = $8,
    registration_number = $9, address = $10, city = $11, country_code = $12, size_range = $13, owner_membership_id = $14,
    custom_fields = $15, version = version + 1, updated_at = now()
WHERE organization_id = $1 AND id = $2 AND version = @expected_version AND deleted_at IS NULL
RETURNING *;

-- name: SetCompanyDeleted :one
UPDATE companies SET deleted_at = sqlc.narg('deleted_at'), version = version + 1, updated_at = now()
WHERE organization_id = $1 AND id = $2 RETURNING *;

-- name: ListCompanies :many
SELECT co.*,
       (SELECT count(*) FROM contacts c WHERE c.organization_id = co.organization_id AND c.company_id = co.id AND c.deleted_at IS NULL)::int AS contact_count
FROM companies co
WHERE co.organization_id = @organization_id
  AND (CASE WHEN @deleted::boolean THEN co.deleted_at IS NOT NULL ELSE co.deleted_at IS NULL END)
  AND (sqlc.narg('q')::text IS NULL OR co.name ILIKE '%' || sqlc.narg('q')::text || '%')
  AND (sqlc.narg('after_created_at')::timestamptz IS NULL
       OR (co.created_at, co.id) < (sqlc.narg('after_created_at')::timestamptz, sqlc.narg('after_id')::uuid))
ORDER BY co.created_at DESC, co.id DESC
LIMIT @row_limit;
