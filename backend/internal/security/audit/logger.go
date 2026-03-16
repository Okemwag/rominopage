package audit

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Logger struct {
	db *pgxpool.Pool
}

type Event struct {
	TenantID uuid.UUID
	UserID   *uuid.UUID
	Action   string
	Resource string
	IP       string
}

func NewLogger(db *pgxpool.Pool) *Logger {
	return &Logger{db: db}
}

func (l *Logger) Record(ctx context.Context, e Event) error {
	const q = `
INSERT INTO audit_logs (id, tenant_id, user_id, action, resource, ip_address)
VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''))
`
	var userID uuid.UUID
	if e.UserID != nil {
		userID = *e.UserID
	}
	_, err := l.db.Exec(ctx, q, uuid.New(), e.TenantID, userID, e.Action, e.Resource, e.IP)
	return err
}

