package schema

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// BehavioralEvent is the core event type flowing through Romino.
// It is intentionally minimal and transport-agnostic so it can be serialized
// via JSON, Kafka, gRPC, or written to Postgres without additional mapping.
type BehavioralEvent struct {
	EventID     uuid.UUID       `json:"event_id"`
	TenantID    uuid.UUID       `json:"tenant_id"`
	UserID      uuid.UUID       `json:"user_id"`
	SessionID   uuid.UUID       `json:"session_id"`
	EventType   string          `json:"event_type"`
	ProductArea string          `json:"product_area"`
	Action      string          `json:"action"`
	Outcome     string          `json:"outcome"`
	LatencyMs   int             `json:"latency_ms"`
	ErrorCode   string          `json:"error_code,omitempty"`
	Metadata    json.RawMessage `json:"metadata,omitempty"`
	Timestamp   time.Time       `json:"timestamp"`
}

