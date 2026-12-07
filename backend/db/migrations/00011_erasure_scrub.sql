-- +goose Up
-- Erasure (SPEC §7, B§6.8) must also scrub merge snapshots, which keep the
-- merged contact's details. History stays append-only for everything else:
-- only the snapshot column becomes updatable.
GRANT UPDATE (snapshot) ON contact_merge_history TO salesflow_app;

UPDATE schema_contracts SET version = 11, updated_at = now() WHERE name = 'core';

-- +goose Down
UPDATE schema_contracts SET version = 10, updated_at = now() WHERE name = 'core';
REVOKE UPDATE (snapshot) ON contact_merge_history FROM salesflow_app;
