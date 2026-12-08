package database

import (
	"context"
	"fmt"

	"github.com/Okemwag/rominopage/backend/db/generated/platformdb"
	"github.com/jackc/pgx/v5/pgxpool"
)

// SchemaContractVersion is the minimum core schema version this binary needs.
// Bump it in the same change as the migration that sets the new version.
const SchemaContractVersion = 14

type Readiness struct {
	queries *platformdb.Queries
}

func NewReadiness(pool *pgxpool.Pool) *Readiness {
	return &Readiness{queries: platformdb.New(pool)}
}

func (r *Readiness) Check(ctx context.Context) error {
	version, err := r.queries.GetSchemaContract(ctx, "core")
	if err != nil {
		return fmt.Errorf("read core schema contract: %w", err)
	}
	// Newer schemas are accepted so expand/contract migrations can run ahead
	// of a rolling deploy.
	if version < SchemaContractVersion {
		return fmt.Errorf("core schema contract version %d is older than required %d", version, SchemaContractVersion)
	}
	return nil
}
