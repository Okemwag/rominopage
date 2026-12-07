package notification

import (
	"net/http"
	"time"

	"github.com/Okemwag/rominopage/backend/db/generated/workdb"
	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/http/kit"
	"github.com/Okemwag/rominopage/backend/internal/platform/http/respond"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Notification struct {
	ID         uuid.UUID  `json:"id"`
	Type       string     `json:"notification_type"`
	Title      string     `json:"title"`
	Body       string     `json:"body"`
	EntityType *string    `json:"entity_type"`
	EntityID   *uuid.UUID `json:"entity_id"`
	ReadAt     *time.Time `json:"read_at"`
	CreatedAt  time.Time  `json:"created_at"`
}

// Handler serves the signed-in member's in-app notifications.
type Handler struct {
	Pool     *pgxpool.Pool
	WriteErr kit.ErrorWriter
}

func (h *Handler) TenantRoutes(r chi.Router) {
	r.Get("/notifications", h.list)
	r.Post("/notifications/{notification_id}/read", h.read)
	r.Post("/notifications/read-all", h.readAll)
}

// NotificationList is the recipient's notifications plus the unread badge count.
type NotificationList struct {
	Items       []Notification `json:"items"`
	UnreadCount int64          `json:"unread_count"`
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	p := kit.Principal(r)
	var out []Notification
	var unread int64
	err := database.InTenantTx(r.Context(), h.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		q := workdb.New(tx)
		rows, err := q.ListNotifications(r.Context(), workdb.ListNotificationsParams{OrganizationID: p.OrganizationID,
			RecipientMembershipID: p.MembershipID, UnreadOnly: r.URL.Query().Get("unread") == "true"})
		if err != nil {
			return err
		}
		for _, n := range rows {
			item := Notification{ID: n.ID, Type: n.NotificationType, Title: n.Title, Body: n.Body, CreatedAt: n.CreatedAt.Time}
			if n.EntityType.Valid {
				item.EntityType = &n.EntityType.String
			}
			if n.EntityID.Valid {
				item.EntityID = &n.EntityID.UUID
			}
			if n.ReadAt.Valid {
				t := n.ReadAt.Time
				item.ReadAt = &t
			}
			out = append(out, item)
		}
		unread, err = q.UnreadNotificationCount(r.Context(), workdb.UnreadNotificationCountParams{OrganizationID: p.OrganizationID, RecipientMembershipID: p.MembershipID})
		return err
	})
	if err != nil {
		h.WriteErr(w, r, err)
		return
	}
	if out == nil {
		out = []Notification{}
	}
	respond.Data(w, r, http.StatusOK, NotificationList{Items: out, UnreadCount: unread})
}

func (h *Handler) read(w http.ResponseWriter, r *http.Request) {
	p := kit.Principal(r)
	id, ok := kit.PathID(w, r, "notification_id", apperr.NotFound("Notification not found."), h.WriteErr)
	if !ok {
		return
	}
	err := database.InTenantTx(r.Context(), h.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		_, err := workdb.New(tx).MarkNotificationRead(r.Context(), workdb.MarkNotificationReadParams{OrganizationID: p.OrganizationID, RecipientMembershipID: p.MembershipID, ID: id})
		return err
	})
	kit.Reply(w, r, h.WriteErr, http.StatusNoContent, nil, err)
}

func (h *Handler) readAll(w http.ResponseWriter, r *http.Request) {
	p := kit.Principal(r)
	err := database.InTenantTx(r.Context(), h.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		return workdb.New(tx).MarkAllNotificationsRead(r.Context(), workdb.MarkAllNotificationsReadParams{OrganizationID: p.OrganizationID, RecipientMembershipID: p.MembershipID})
	})
	kit.Reply(w, r, h.WriteErr, http.StatusNoContent, nil, err)
}
