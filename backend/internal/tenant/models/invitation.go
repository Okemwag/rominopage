package models

import (
	"time"

	"github.com/google/uuid"
)

type InvitationStatus string

const (
	InvitationStatusPending InvitationStatus = "pending"
	InvitationStatusAccepted InvitationStatus = "accepted"
	InvitationStatusRevoked  InvitationStatus = "revoked"
)

type Invitation struct {
	ID         uuid.UUID
	TenantID   uuid.UUID
	Email      string
	Role       MembershipRole
	Token      string
	Status     InvitationStatus
	InvitedBy  *uuid.UUID
	CreatedAt  time.Time
	AcceptedAt *time.Time
}

