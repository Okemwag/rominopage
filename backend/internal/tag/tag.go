// Package tag manages organization tags shared by contacts, leads and deals
// (CON-008).
package tag

import (
	"context"
	"net/http"
	"strings"

	"github.com/Okemwag/rominopage/backend/db/generated/crmdb"
	"github.com/Okemwag/rominopage/backend/internal/authorization"
	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/http/respond"
	"github.com/Okemwag/rominopage/backend/internal/platform/ids"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Tag struct {
	ID    uuid.UUID `json:"id"`
	Name  string    `json:"name"`
	Color string    `json:"color"`
}

var colors = map[string]bool{"gray": true, "red": true, "orange": true, "yellow": true, "green": true, "teal": true, "blue": true, "purple": true, "pink": true}

// Ensure finds or creates a tag by name (case-insensitive) inside tx.
func Ensure(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, name string) (Tag, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 50 {
		return Tag{}, apperr.Field("tags", "Tags must be 1–50 characters.")
	}
	row, err := crmdb.New(tx).UpsertTag(ctx, crmdb.UpsertTagParams{ID: ids.New(), OrganizationID: orgID, Name: name, Color: "gray"})
	return From(row), err
}

func From(r crmdb.Tag) Tag { return Tag{ID: r.ID, Name: r.Name, Color: r.Color} }

func FromRows(rows []crmdb.Tag) []Tag {
	out := make([]Tag, 0, len(rows))
	for _, r := range rows {
		out = append(out, From(r))
	}
	return out
}

type Handler struct {
	Pool     *pgxpool.Pool
	WriteErr func(http.ResponseWriter, *http.Request, error)
}

func (h *Handler) TenantRoutes(r chi.Router) {
	r.Get("/tags", h.list)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	p, _ := authorization.PrincipalFrom(r.Context())
	var out []Tag
	err := database.InTenantTx(r.Context(), h.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		rows, err := crmdb.New(tx).ListTags(r.Context(), p.OrganizationID)
		out = FromRows(rows)
		return err
	})
	if err != nil {
		h.WriteErr(w, r, err)
		return
	}
	respond.List(w, r, out, respond.Page{Limit: len(out)})
}

var _ = colors
