// Package ids generates identifiers. Records use UUIDv7 (spec §35.1) so
// primary keys are time-ordered and index-friendly.
package ids

import "github.com/google/uuid"

// New returns a new UUIDv7. It panics only if the system random source fails,
// which leaves no safe way to continue.
func New() uuid.UUID {
	return uuid.Must(uuid.NewV7())
}
