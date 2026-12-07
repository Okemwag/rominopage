package organization

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/Okemwag/rominopage/backend/db/generated/auditdb"
	"github.com/Okemwag/rominopage/backend/internal/authorization"
	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/http/respond"
	"github.com/Okemwag/rominopage/backend/internal/platform/pagination"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type AuditLog struct {
	ID           uuid.UUID      `json:"id"`
	ActorType    string         `json:"actor_type"`
	ActorID      *uuid.UUID     `json:"actor_id"`
	ActorName    *string        `json:"actor_name"`
	Action       string         `json:"action"`
	ResourceType string         `json:"resource_type"`
	ResourceID   *uuid.UUID     `json:"resource_id"`
	Changes      map[string]any `json:"changes"`
	RequestID    *string        `json:"request_id"`
	OccurredAt   time.Time      `json:"occurred_at"`
}

// AuditHandler serves GET /audit-logs (audit.read).
type AuditHandler struct {
	Pool     *pgxpool.Pool
	WriteErr func(http.ResponseWriter, *http.Request, error)
}

func (h *AuditHandler) TenantRoutes(r chi.Router) { r.Get("/audit-logs", h.list) }

func (h *AuditHandler) list(w http.ResponseWriter, r *http.Request) {
	p, _ := authorization.PrincipalFrom(r.Context())
	if err := p.Require(authorization.AuditRead); err != nil {
		h.WriteErr(w, r, err)
		return
	}
	q := r.URL.Query()
	page, err := pagination.Parse(q, "audit")
	if err != nil {
		h.WriteErr(w, r, apperr.Field("cursor", err.Error()))
		return
	}
	params := auditdb.ListAuditLogsFilteredParams{OrganizationID: uuid.NullUUID{UUID: p.OrganizationID, Valid: true}, RowLimit: int32(page.Limit + 1)}
	if v := q.Get("action"); v != "" {
		params.Action = pgtype.Text{String: v, Valid: true}
	}
	if v := q.Get("resource_type"); v != "" {
		params.ResourceType = pgtype.Text{String: v, Valid: true}
	}
	if v := q.Get("resource_id"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			h.WriteErr(w, r, apperr.Field("resource_id", "Must be a UUID."))
			return
		}
		params.ResourceID = uuid.NullUUID{UUID: id, Valid: true}
	}
	if page.Cursor != nil {
		params.BeforeOccurredAt = pgtype.Timestamptz{Time: page.Cursor.At, Valid: true}
		params.BeforeID = uuid.NullUUID{UUID: page.Cursor.ID, Valid: true}
	}
	var out []AuditLog
	var next string
	err = database.InTenantTx(r.Context(), h.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		rows, err := auditdb.New(tx).ListAuditLogsFiltered(r.Context(), params)
		if err != nil {
			return err
		}
		if len(rows) > page.Limit {
			last := rows[page.Limit-1]
			next = pagination.Encode(pagination.Cursor{Kind: "audit", At: last.OccurredAt.Time, ID: last.ID})
			rows = rows[:page.Limit]
		}
		for _, row := range rows {
			l := AuditLog{ID: row.ID, ActorType: row.ActorType, Action: row.Action, ResourceType: row.ResourceType, OccurredAt: row.OccurredAt.Time}
			if row.ActorID.Valid {
				l.ActorID = &row.ActorID.UUID
			}
			if row.ActorName.Valid {
				l.ActorName = &row.ActorName.String
			}
			if row.ResourceID.Valid {
				l.ResourceID = &row.ResourceID.UUID
			}
			if row.RequestID.Valid {
				l.RequestID = &row.RequestID.String
			}
			_ = json.Unmarshal(row.Changes, &l.Changes)
			out = append(out, l)
		}
		return nil
	})
	if err != nil {
		h.WriteErr(w, r, err)
		return
	}
	respond.List(w, r, out, respond.Page{NextCursor: next, HasMore: next != "", Limit: page.Limit})
}
