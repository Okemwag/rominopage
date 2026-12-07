package dataio

import (
	"encoding/json"
	"net/http"

	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/Okemwag/rominopage/backend/internal/platform/http/kit"
	"github.com/go-chi/chi/v5"
)

type Handler struct {
	Svc      *Service
	WriteErr kit.ErrorWriter
}

func (h *Handler) TenantRoutes(r chi.Router) {
	r.Post("/imports/preview", h.preview)
	r.Post("/imports", h.start)
	r.Get("/imports", h.list)
	r.Get("/imports/{import_id}", h.get)
	r.Post("/exports", h.startExport)
	r.Get("/exports", h.listExports)
	r.Get("/exports/{export_id}/download", h.download)
}

func (h *Handler) preview(w http.ResponseWriter, r *http.Request) {
	name, data, err := ReadUpload(r)
	if err != nil {
		h.WriteErr(w, r, err)
		return
	}
	p, err := h.Svc.Preview(r.Context(), kit.Principal(r), r.FormValue("entity_type"), name, data)
	kit.Reply(w, r, h.WriteErr, http.StatusOK, p, err)
}

func (h *Handler) start(w http.ResponseWriter, r *http.Request) {
	name, data, err := ReadUpload(r)
	if err != nil {
		h.WriteErr(w, r, err)
		return
	}
	mapping := map[string]string{}
	if err := json.Unmarshal([]byte(r.FormValue("mapping")), &mapping); err != nil {
		h.WriteErr(w, r, apperr.Field("mapping", "Send the column mapping as a JSON object."))
		return
	}
	imp, err := h.Svc.Start(r.Context(), kit.Principal(r), StartInput{EntityType: r.FormValue("entity_type"), Filename: name, Data: data,
		Mapping: mapping, DuplicateStrategy: r.FormValue("duplicate_strategy")})
	kit.Reply(w, r, h.WriteErr, http.StatusAccepted, imp, err)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	items, err := h.Svc.ListImports(r.Context(), kit.Principal(r))
	kit.List(w, r, h.WriteErr, items, "", len(items), err)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	if id, ok := kit.PathID(w, r, "import_id", apperr.NotFound("Import not found."), h.WriteErr); ok {
		imp, err := h.Svc.GetImport(r.Context(), kit.Principal(r), id)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, imp, err)
	}
}

func (h *Handler) startExport(w http.ResponseWriter, r *http.Request) {
	if in, ok := kit.Decode[struct {
		EntityType string `json:"entity_type" validate:"required"`
	}](w, r, h.WriteErr); ok {
		e, err := h.Svc.StartExport(r.Context(), kit.Principal(r), in.EntityType)
		kit.Reply(w, r, h.WriteErr, http.StatusAccepted, e, err)
	}
}

func (h *Handler) listExports(w http.ResponseWriter, r *http.Request) {
	items, err := h.Svc.ListExports(r.Context(), kit.Principal(r))
	kit.List(w, r, h.WriteErr, items, "", len(items), err)
}

func (h *Handler) download(w http.ResponseWriter, r *http.Request) {
	id, ok := kit.PathID(w, r, "export_id", apperr.NotFound("Export not found."), h.WriteErr)
	if !ok {
		return
	}
	name, data, err := h.Svc.Download(r.Context(), kit.Principal(r), id)
	if err != nil {
		h.WriteErr(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
