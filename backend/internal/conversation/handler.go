package conversation

import (
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/Okemwag/rominopage/backend/internal/platform/http/kit"
	"github.com/Okemwag/rominopage/backend/internal/platform/validation"
	"github.com/go-chi/chi/v5"
)

type Handler struct {
	Svc      *Service
	WriteErr kit.ErrorWriter
}

func (h *Handler) TenantRoutes(r chi.Router) {
	r.Get("/conversations", h.list)
	r.Post("/conversations", h.start)
	r.Get("/conversations/counts", h.counts)
	r.Get("/conversations/templates", h.startOptions)
	r.Get("/conversations/{conversation_id}", h.get)
	r.Get("/conversations/{conversation_id}/messages", h.messages)
	r.Post("/conversations/{conversation_id}/messages", h.send)
	r.Get("/conversations/{conversation_id}/messages/{message_id}/media", h.media)
	r.Get("/conversations/{conversation_id}/templates", h.templates)
	r.Post("/conversations/{conversation_id}/assign", h.assign)
	r.Post("/conversations/{conversation_id}/status", h.status)
	r.Post("/conversations/{conversation_id}/read", h.read)
}

func boolParam(r *http.Request, name string) (bool, error) {
	v := r.URL.Query().Get(name)
	if v == "" {
		return false, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false, apperr.Field(name, "Use true or false.")
	}
	return b, nil
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	page, err := kit.Page(r, ListCursor)
	if err != nil {
		h.WriteErr(w, r, err)
		return
	}
	f := ListFilter{View: r.URL.Query().Get("view"), Query: validation.Clip(r.URL.Query().Get("q"), 200)}
	for name, dst := range map[string]*bool{"mine": &f.Mine, "unassigned": &f.Unassigned, "unread": &f.Unread} {
		if *dst, err = boolParam(r, name); err != nil {
			h.WriteErr(w, r, err)
			return
		}
	}
	if f.ContactID, err = kit.QueryID(r, "contact_id"); err != nil {
		h.WriteErr(w, r, err)
		return
	}
	items, next, err := h.Svc.List(r.Context(), kit.Principal(r), f, page)
	kit.List(w, r, h.WriteErr, items, next, page.Limit, err)
}

func (h *Handler) counts(w http.ResponseWriter, r *http.Request) {
	c, err := h.Svc.Counts(r.Context(), kit.Principal(r))
	kit.Reply(w, r, h.WriteErr, http.StatusOK, c, err)
}

func (h *Handler) startOptions(w http.ResponseWriter, r *http.Request) {
	items, err := h.Svc.StartOptions(r.Context(), kit.Principal(r))
	kit.Reply(w, r, h.WriteErr, http.StatusOK, items, err)
}

func (h *Handler) start(w http.ResponseWriter, r *http.Request) {
	if in, ok := kit.Decode[StartInput](w, r, h.WriteErr); ok {
		res, err := h.Svc.Start(r.Context(), kit.Principal(r), in)
		kit.Reply(w, r, h.WriteErr, http.StatusCreated, res, err)
	}
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := kit.PathID(w, r, "conversation_id", ErrNotFound, h.WriteErr)
	if !ok {
		return
	}
	c, err := h.Svc.Get(r.Context(), kit.Principal(r), id)
	kit.Reply(w, r, h.WriteErr, http.StatusOK, c, err)
}

func (h *Handler) messages(w http.ResponseWriter, r *http.Request) {
	id, ok := kit.PathID(w, r, "conversation_id", ErrNotFound, h.WriteErr)
	if !ok {
		return
	}
	page, err := kit.Page(r, MessagesCursor)
	if err != nil {
		h.WriteErr(w, r, err)
		return
	}
	items, next, err := h.Svc.Messages(r.Context(), kit.Principal(r), id, page)
	kit.List(w, r, h.WriteErr, items, next, page.Limit, err)
}

// send accepts JSON (text or template) or multipart (an attachment with an
// optional caption).
func (h *Handler) send(w http.ResponseWriter, r *http.Request) {
	id, ok := kit.PathID(w, r, "conversation_id", ErrNotFound, h.WriteErr)
	if !ok {
		return
	}
	ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if ct != "multipart/form-data" {
		if in, ok := kit.Decode[SendInput](w, r, h.WriteErr); ok {
			m, err := h.Svc.Send(r.Context(), kit.Principal(r), id, in)
			kit.Reply(w, r, h.WriteErr, http.StatusAccepted, m, err)
		}
		return
	}
	in, err := readAttachment(r)
	if err != nil {
		h.WriteErr(w, r, err)
		return
	}
	m, err := h.Svc.Send(r.Context(), kit.Principal(r), id, in)
	kit.Reply(w, r, h.WriteErr, http.StatusAccepted, m, err)
}

func readAttachment(r *http.Request) (SendInput, error) {
	tooBig := apperr.Field("file", "Attachments can be up to 5 MB.")
	if err := r.ParseMultipartForm(MaxAttachmentBytes + (1 << 20)); err != nil {
		return SendInput{}, tooBig
	}
	f, hdr, err := r.FormFile("file")
	if err != nil {
		return SendInput{}, apperr.Field("file", "Attach a file.")
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxAttachmentBytes+1))
	if err != nil || len(data) > MaxAttachmentBytes {
		return SendInput{}, tooBig
	}
	text := r.FormValue("text")
	if len([]rune(text)) > 1024 {
		return SendInput{}, apperr.Field("text", "Captions can be up to 1,024 characters.")
	}
	in := SendInput{ClientMessageID: r.FormValue("client_message_id"), Text: text,
		Attachment: &Attachment{Data: data, MimeType: sniff(data, hdr.Header.Get("Content-Type"), hdr.Filename), Filename: filepath.Base(hdr.Filename)}}
	if n := len(in.ClientMessageID); n != 0 && (n < 8 || n > 100) {
		return SendInput{}, apperr.Field("client_message_id", "Must be 8 to 100 characters.")
	}
	return in, nil
}

// sniff decides the type from the bytes. Office files sniff as zip or
// octet-stream, so for those the declared type (or extension) is kept as
// long as it is an allowed document type.
func sniff(data []byte, declared, filename string) string {
	detected, _, _ := mime.ParseMediaType(http.DetectContentType(data))
	switch detected {
	case "image/jpeg", "image/png", "application/pdf":
		return detected
	}
	declared, _, _ = mime.ParseMediaType(declared)
	if declared == "" || declared == "application/octet-stream" {
		declared = mime.TypeByExtension(strings.ToLower(filepath.Ext(filename)))
		declared, _, _ = mime.ParseMediaType(declared)
	}
	if attachmentTypes[declared] != "document" || declared == "application/pdf" {
		return detected
	}
	switch {
	case declared == "text/plain" && detected == "text/plain":
		return declared
	case declared != "text/plain" && (detected == "application/zip" || detected == "application/octet-stream"):
		return declared
	}
	return detected
}

func (h *Handler) media(w http.ResponseWriter, r *http.Request) {
	id, ok := kit.PathID(w, r, "conversation_id", ErrNotFound, h.WriteErr)
	if !ok {
		return
	}
	msgID, ok := kit.PathID(w, r, "message_id", ErrMessageNotFound, h.WriteErr)
	if !ok {
		return
	}
	f, err := h.Svc.Media(r.Context(), kit.Principal(r), id, msgID)
	if err != nil {
		h.WriteErr(w, r, err)
		return
	}
	defer f.Body.Close()
	disposition := "attachment"
	if strings.HasPrefix(f.MimeType, "image/") || strings.HasPrefix(f.MimeType, "audio/") || strings.HasPrefix(f.MimeType, "video/") {
		disposition = "inline"
	}
	name := f.Filename
	if name == "" {
		name = "attachment"
	}
	w.Header().Set("Content-Type", f.MimeType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": name}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	if f.Size > 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(f.Size, 10))
	}
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, f.Body)
}

func (h *Handler) templates(w http.ResponseWriter, r *http.Request) {
	id, ok := kit.PathID(w, r, "conversation_id", ErrNotFound, h.WriteErr)
	if !ok {
		return
	}
	items, err := h.Svc.Templates(r.Context(), kit.Principal(r), id)
	kit.Reply(w, r, h.WriteErr, http.StatusOK, items, err)
}

func (h *Handler) assign(w http.ResponseWriter, r *http.Request) {
	id, ok := kit.PathID(w, r, "conversation_id", ErrNotFound, h.WriteErr)
	if !ok {
		return
	}
	if in, ok := kit.Decode[AssignInput](w, r, h.WriteErr); ok {
		c, err := h.Svc.Assign(r.Context(), kit.Principal(r), id, in)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, c, err)
	}
}

func (h *Handler) status(w http.ResponseWriter, r *http.Request) {
	id, ok := kit.PathID(w, r, "conversation_id", ErrNotFound, h.WriteErr)
	if !ok {
		return
	}
	if in, ok := kit.Decode[StatusInput](w, r, h.WriteErr); ok {
		c, err := h.Svc.SetStatus(r.Context(), kit.Principal(r), id, in)
		kit.Reply(w, r, h.WriteErr, http.StatusOK, c, err)
	}
}

func (h *Handler) read(w http.ResponseWriter, r *http.Request) {
	id, ok := kit.PathID(w, r, "conversation_id", ErrNotFound, h.WriteErr)
	if !ok {
		return
	}
	kit.Reply(w, r, h.WriteErr, http.StatusNoContent, nil, h.Svc.MarkRead(r.Context(), kit.Principal(r), id))
}
