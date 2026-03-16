package service

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"romino-backend/internal/identity/repository"
)

type SessionService struct {
	repo repository.SessionRepository
}

func NewSessionService(db *pgxpool.Pool) *SessionService {
	return &SessionService{
		repo: repository.NewPGSessionRepository(db),
	}
}

func (s *SessionService) ListUserSessions(ctx context.Context, userID uuid.UUID) ([]repository.SessionRecord, error) {
	return s.repo.ListByUser(ctx, userID)
}

func (s *SessionService) RevokeSession(ctx context.Context, userID, sessionID uuid.UUID) error {
	return s.repo.Revoke(ctx, userID, sessionID)
}

func (s *SessionService) RevokeOtherSessions(ctx context.Context, userID, keepID uuid.UUID) error {
	return s.repo.RevokeAllExcept(ctx, userID, keepID)
}

