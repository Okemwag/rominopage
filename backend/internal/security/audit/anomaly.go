package audit

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// RunAnomalyScan performs a basic scan of audit_logs for abuse patterns and
// emits security.alert.* events.
func RunAnomalyScan(ctx context.Context, db *pgxpool.Pool, logger *Logger) error {
	// Example: IPs with more than 20 failed logins in the last 15 minutes.
	const q = `
SELECT ip_address, COUNT(*)
FROM audit_logs
WHERE action = 'auth.login.failed'
  AND created_at >= NOW() - INTERVAL '15 minutes'
GROUP BY ip_address
HAVING COUNT(*) > 20
`

	rows, err := db.Query(ctx, q)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var ip string
		var count int
		if err := rows.Scan(&ip, &count); err != nil {
			return err
		}

		_ = logger.Record(ctx, Event{
			TenantID: uuid.Nil,
			UserID:   nil,
			Action:   "security.alert.login_abuse",
			Resource: ip,
			IP:       ip,
		})
	}

	return rows.Err()
}

