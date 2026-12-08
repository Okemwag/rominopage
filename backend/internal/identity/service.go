package identity

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Okemwag/rominopage/backend/db/generated/identitydb"
	"github.com/Okemwag/rominopage/backend/internal/audit"
	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/ids"
	"github.com/Okemwag/rominopage/backend/internal/platform/jobs"
	"github.com/Okemwag/rominopage/backend/internal/platform/requestinfo"
	"github.com/Okemwag/rominopage/backend/internal/platform/security"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Service struct {
	pool       *pgxpool.Pool
	hasher     security.Hasher
	sessionTTL time.Duration
	dummyHash  string
	jobs       jobs.Inserter
}

func NewService(pool *pgxpool.Pool, hasher security.Hasher, sessionTTL time.Duration, inserter jobs.Inserter) (*Service, error) {
	// Verifying against a dummy hash when an email is unknown keeps login
	// timing independent of whether the account exists.
	dummy, err := hasher.Hash("dummy-password-for-timing")
	if err != nil {
		return nil, err
	}
	return &Service{pool: pool, hasher: hasher, sessionTTL: sessionTTL, dummyHash: dummy, jobs: inserter}, nil
}

type RegisterInput struct {
	Email    string `json:"email" validate:"required,max=254"`
	Password string `json:"password" validate:"required"`
	FullName string `json:"full_name" validate:"required,max=200"`
}

type LoginInput struct {
	Email    string `json:"email" validate:"required,max=254"`
	Password string `json:"password" validate:"required,max=1024"`
}

// NormalizeEmail lowercases and validates an address.
func NormalizeEmail(raw string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(raw))
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || !strings.Contains(email[strings.LastIndex(email, "@"):], ".") {
		return "", apperr.Field("email", "Enter a valid email address.")
	}
	return email, nil
}

// Register creates a user and signs them in. The email starts unverified
// (AUTH-003 verification mail is sent once an email provider is configured).
func (s *Service) Register(ctx context.Context, in RegisterInput) (User, string, error) {
	email, err := NormalizeEmail(in.Email)
	if err != nil {
		return User{}, "", err
	}
	name := strings.TrimSpace(in.FullName)
	if name == "" || utf8.RuneCountInString(name) > 200 {
		return User{}, "", apperr.Field("full_name", "Enter your name.")
	}
	if err := security.ValidatePassword(in.Password); err != nil {
		return User{}, "", apperr.Field("password", err.Error())
	}
	hash, err := s.hasher.Hash(in.Password)
	if err != nil {
		return User{}, "", fmt.Errorf("hash password: %w", err)
	}

	userID := ids.New()
	var user User
	var token string
	err = database.InUserTx(ctx, s.pool, userID, func(tx pgx.Tx) error {
		q := identitydb.New(tx)
		taken, err := q.EmailTaken(ctx, email)
		if err != nil {
			return err
		}
		if taken {
			return ErrEmailTaken
		}
		row, err := q.InsertUser(ctx, identitydb.InsertUserParams{
			ID: userID, Email: email, FullName: name, PasswordHash: pgtype.Text{String: hash, Valid: true},
		})
		if err != nil {
			if isUniqueViolation(err) {
				return ErrEmailTaken
			}
			return fmt.Errorf("insert user: %w", err)
		}
		user = toUser(row)
		if token, err = s.createSession(ctx, q, userID); err != nil {
			return err
		}
		if err := s.issueToken(ctx, tx, userID, email, PurposeEmailVerification, nil); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{
			ActorType: audit.ActorUser, ActorID: userID, Action: "user.registered", ResourceType: "user", ResourceID: userID,
		})
	})
	return user, token, err
}

// LoginResult is either a session (Token) or, when two-step verification is
// on, a challenge to complete with an emailed code (MFAChallenge).
type LoginResult struct {
	User         User
	Token        string
	MFAChallenge string
}

// Login verifies credentials and opens a session, or starts an MFA challenge.
func (s *Service) Login(ctx context.Context, in LoginInput) (LoginResult, error) {
	email, err := NormalizeEmail(in.Email)
	if err != nil {
		return LoginResult{}, ErrInvalidCredentials
	}
	var cred credentialRow
	var found bool
	if err := database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		cred, found, err = lookupCredentials(ctx, tx, email)
		return err
	}); err != nil {
		return LoginResult{}, fmt.Errorf("look up credentials: %w", err)
	}
	if !found || cred.PasswordHash == nil {
		_, _, _ = s.hasher.Verify(in.Password, s.dummyHash)
		return LoginResult{}, ErrInvalidCredentials
	}
	ok, rehash, err := s.hasher.Verify(in.Password, *cred.PasswordHash)
	if err != nil {
		return LoginResult{}, fmt.Errorf("verify password: %w", err)
	}
	if !ok {
		return LoginResult{}, ErrInvalidCredentials
	}
	if cred.Status != "active" {
		return LoginResult{}, ErrAccountDisabled
	}

	var res LoginResult
	err = database.InUserTx(ctx, s.pool, cred.ID, func(tx pgx.Tx) error {
		q := identitydb.New(tx)
		if rehash {
			if newHash, err := s.hasher.Hash(in.Password); err == nil {
				if err := q.UpdatePasswordHash(ctx, identitydb.UpdatePasswordHashParams{ID: cred.ID, PasswordHash: pgtype.Text{String: newHash, Valid: true}}); err != nil {
					return err
				}
			}
		}
		row, err := q.GetUser(ctx, cred.ID)
		if err != nil {
			return err
		}
		res.User = toUser(row)
		if row.MfaEnabledAt.Valid {
			challenge, hash, err := security.NewToken()
			if err != nil {
				return err
			}
			res.MFAChallenge = challenge
			return s.issueToken(ctx, tx, cred.ID, row.Email, PurposeMFALogin, hash)
		}
		return s.completeLogin(ctx, tx, cred.ID, &res)
	})
	return res, err
}

// completeLogin records the sign-in and opens a session inside tx.
func (s *Service) completeLogin(ctx context.Context, tx pgx.Tx, userID uuid.UUID, res *LoginResult) error {
	q := identitydb.New(tx)
	if err := q.RecordLogin(ctx, userID); err != nil {
		return err
	}
	token, err := s.createSession(ctx, q, userID)
	if err != nil {
		return err
	}
	res.Token = token
	return audit.Record(ctx, tx, audit.Entry{
		ActorType: audit.ActorUser, ActorID: userID, Action: "user.signed_in", ResourceType: "user", ResourceID: userID,
	})
}

func (s *Service) createSession(ctx context.Context, q *identitydb.Queries, userID uuid.UUID) (string, error) {
	token, hash, err := security.NewToken()
	if err != nil {
		return "", err
	}
	info := requestinfo.From(ctx)
	err = q.InsertSession(ctx, identitydb.InsertSessionParams{
		ID: ids.New(), UserID: userID, TokenHash: hash, UserAgent: info.UserAgent, IpAddress: info.IP,
		ExpiresAt: pgtype.Timestamptz{Time: time.Now().Add(s.sessionTTL), Valid: true},
	})
	if err != nil {
		return "", fmt.Errorf("insert session: %w", err)
	}
	return token, nil
}

// Authenticate resolves a session token. Expiry slides forward at most every
// five minutes to limit writes.
func (s *Service) Authenticate(ctx context.Context, token string) (Authenticated, error) {
	if !security.ValidTokenFormat(token) {
		return Authenticated{}, ErrUnauthenticated
	}
	var row sessionRow
	var found bool
	err := database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		row, found, err = lookupSession(ctx, tx, security.HashToken(token))
		return err
	})
	if err != nil {
		return Authenticated{}, fmt.Errorf("look up session: %w", err)
	}
	if !found || row.RevokedAt != nil || !row.ExpiresAt.After(time.Now()) || row.UserStatus != "active" {
		return Authenticated{}, ErrUnauthenticated
	}
	err = database.InUserTx(ctx, s.pool, row.UserID, func(tx pgx.Tx) error {
		return identitydb.New(tx).TouchSession(ctx, identitydb.TouchSessionParams{
			ID: row.ID, ExpiresAt: pgtype.Timestamptz{Time: time.Now().Add(s.sessionTTL), Valid: true},
		})
	})
	if err != nil {
		return Authenticated{}, fmt.Errorf("touch session: %w", err)
	}
	return Authenticated{UserID: row.UserID, SessionID: row.ID}, nil
}

// SessionActive reports whether a session is still usable: not revoked or
// expired, and its user still active. Long-lived requests (event streams)
// check it periodically, since they authenticated only once.
func (s *Service) SessionActive(ctx context.Context, userID, sessionID uuid.UUID) (bool, error) {
	var ok bool
	err := database.InUserTx(ctx, s.pool, userID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT s.revoked_at IS NULL AND s.expires_at > now() AND u.status = 'active'
			FROM sessions s JOIN users u ON u.id = s.user_id WHERE s.id = $1 AND s.user_id = $2`, sessionID, userID).Scan(&ok)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	})
	return ok, err
}

func (s *Service) Logout(ctx context.Context, a Authenticated) error {
	return database.InUserTx(ctx, s.pool, a.UserID, func(tx pgx.Tx) error {
		if _, err := identitydb.New(tx).RevokeSession(ctx, identitydb.RevokeSessionParams{ID: a.SessionID, UserID: a.UserID}); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{
			ActorType: audit.ActorUser, ActorID: a.UserID, Action: "user.signed_out", ResourceType: "session", ResourceID: a.SessionID,
		})
	})
}

func (s *Service) Me(ctx context.Context, userID uuid.UUID) (User, error) {
	var user User
	err := database.InUserTx(ctx, s.pool, userID, func(tx pgx.Tx) error {
		row, err := identitydb.New(tx).GetUser(ctx, userID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrUnauthenticated
		}
		user = toUser(row)
		return err
	})
	return user, err
}

func (s *Service) ListSessions(ctx context.Context, a Authenticated) ([]Session, error) {
	var out []Session
	err := database.InUserTx(ctx, s.pool, a.UserID, func(tx pgx.Tx) error {
		rows, err := identitydb.New(tx).ListActiveSessions(ctx, a.UserID)
		for _, r := range rows {
			sess := Session{ID: r.ID, UserAgent: r.UserAgent, CreatedAt: r.CreatedAt.Time, LastSeenAt: r.LastSeenAt.Time, ExpiresAt: r.ExpiresAt.Time, Current: r.ID == a.SessionID}
			if r.IpAddress != nil {
				sess.IPAddress = r.IpAddress.String()
			}
			out = append(out, sess)
		}
		return err
	})
	return out, err
}

// RevokeSession signs out one of the user's sessions (AUTH-007).
func (s *Service) RevokeSession(ctx context.Context, a Authenticated, sessionID uuid.UUID) error {
	return database.InUserTx(ctx, s.pool, a.UserID, func(tx pgx.Tx) error {
		n, err := identitydb.New(tx).RevokeSession(ctx, identitydb.RevokeSessionParams{ID: sessionID, UserID: a.UserID})
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrSessionNotFound
		}
		return audit.Record(ctx, tx, audit.Entry{
			ActorType: audit.ActorUser, ActorID: a.UserID, Action: "session.revoked", ResourceType: "session", ResourceID: sessionID,
		})
	})
}

// RevokeOtherSessions signs out every session except the current one (AUTH-008).
func (s *Service) RevokeOtherSessions(ctx context.Context, a Authenticated) (int64, error) {
	var n int64
	err := database.InUserTx(ctx, s.pool, a.UserID, func(tx pgx.Tx) error {
		var err error
		n, err = identitydb.New(tx).RevokeOtherSessions(ctx, identitydb.RevokeOtherSessionsParams{UserID: a.UserID, KeepID: a.SessionID})
		if err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{
			ActorType: audit.ActorUser, ActorID: a.UserID, Action: "session.revoked_others", ResourceType: "user", ResourceID: a.UserID,
		})
	})
	return n, err
}

func toUser(r identitydb.User) User {
	u := User{ID: r.ID, Email: r.Email, FullName: r.FullName, Status: r.Status, CreatedAt: r.CreatedAt.Time, MFAEnabled: r.MfaEnabledAt.Valid}
	if r.EmailVerifiedAt.Valid {
		t := r.EmailVerifiedAt.Time
		u.EmailVerifiedAt = &t
	}
	return u
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
