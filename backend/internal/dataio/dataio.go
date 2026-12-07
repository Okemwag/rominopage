// Package dataio imports contacts and leads from CSV/XLSX and exports CRM
// data as CSV (E14a; B§7.2 CON-003/CON-004). Imports and exports run as
// durable jobs under the requesting member's permissions.
package dataio

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/Okemwag/rominopage/backend/db/generated/workdb"
	"github.com/Okemwag/rominopage/backend/internal/audit"
	"github.com/Okemwag/rominopage/backend/internal/authorization"
	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/ids"
	"github.com/Okemwag/rominopage/backend/internal/platform/jobs"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/xuri/excelize/v2"
)

const (
	MaxRows     = 10000
	MaxFileSize = 5 << 20
)

// Field keys a column may map to.
var ContactFields = []string{"first_name", "last_name", "display_name", "phone", "phone_2", "email", "email_2", "whatsapp", "company",
	"job_title", "address", "city", "country_code", "lifecycle_status", "tags", "note"}
var LeadFields = append([]string{"title", "description", "source_type", "priority", "budget", "currency", "product_interest",
	"requirements", "purchase_timeframe"}, ContactFields...)

type Import struct {
	ID                uuid.UUID         `json:"id"`
	EntityType        string            `json:"entity_type"`
	Status            string            `json:"status"`
	Filename          string            `json:"filename"`
	Format            string            `json:"file_format"`
	Mapping           map[string]string `json:"mapping"`
	DuplicateStrategy string            `json:"duplicate_strategy"`
	TotalRows         int32             `json:"total_rows"`
	CreatedRows       int32             `json:"created_rows"`
	UpdatedRows       int32             `json:"updated_rows"`
	SkippedRows       int32             `json:"skipped_rows"`
	FailedRows        int32             `json:"failed_rows"`
	Errors            []RowError        `json:"errors"`
	CreatedAt         time.Time         `json:"created_at"`
	CompletedAt       *time.Time        `json:"completed_at"`
}

type RowError struct {
	Row     int    `json:"row"`
	Message string `json:"message"`
}

// Preview shows headers, sample rows and a suggested mapping.
type Preview struct {
	Headers          []string          `json:"headers"`
	SampleRows       [][]string        `json:"sample_rows"`
	TotalRows        int               `json:"total_rows"`
	SuggestedMapping map[string]string `json:"suggested_mapping"`
	AvailableFields  []string          `json:"available_fields"`
}

// readTable parses CSV or XLSX (first sheet) into rows.
func readTable(filename string, data []byte) ([][]string, string, error) {
	switch strings.ToLower(filepath.Ext(filename)) {
	case ".csv", ".txt":
		r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))))
		r.FieldsPerRecord = -1
		r.LazyQuotes = true
		rows, err := r.ReadAll()
		if err != nil {
			return nil, "", apperr.Field("file", "The CSV file could not be read: "+err.Error())
		}
		return rows, "csv", nil
	case ".xlsx":
		// A small .xlsx can unzip to gigabytes; cap it well above any real
		// 5 MB spreadsheet so a zip bomb can't exhaust the API's memory.
		f, err := excelize.OpenReader(bytes.NewReader(data), excelize.Options{UnzipSizeLimit: 64 << 20, UnzipXMLSizeLimit: 32 << 20})
		if err != nil {
			return nil, "", apperr.Field("file", "The Excel file could not be read.")
		}
		defer f.Close()
		sheets := f.GetSheetList()
		if len(sheets) == 0 {
			return nil, "", apperr.Field("file", "The Excel file has no sheets.")
		}
		rows, err := f.GetRows(sheets[0])
		if err != nil {
			return nil, "", apperr.Field("file", "The first sheet could not be read.")
		}
		return rows, "xlsx", nil
	}
	return nil, "", apperr.Field("file", "Upload a .csv or .xlsx file.")
}

var synonyms = map[string]string{
	"first name": "first_name", "firstname": "first_name", "given name": "first_name",
	"last name": "last_name", "lastname": "last_name", "surname": "last_name",
	"name": "display_name", "full name": "display_name", "customer": "display_name", "contact": "display_name",
	"phone": "phone", "phone number": "phone", "mobile": "phone", "telephone": "phone", "tel": "phone", "whatsapp number": "whatsapp",
	"whatsapp": "whatsapp", "email": "email", "email address": "email", "e-mail": "email",
	"company": "company", "organisation": "company", "organization": "company", "business": "company",
	"title": "title", "job title": "job_title", "position": "job_title", "role": "job_title",
	"address": "address", "city": "city", "town": "city", "location": "city", "country": "country_code",
	"status": "lifecycle_status", "tags": "tags", "labels": "tags", "notes": "note", "note": "note", "comments": "note",
	"interest": "product_interest", "product": "product_interest", "budget": "budget", "source": "source_type", "priority": "priority",
	"requirements": "requirements", "description": "description",
}

func suggest(headers []string, entity string) map[string]string {
	allowed := map[string]bool{}
	for _, f := range fieldsFor(entity) {
		allowed[f] = true
	}
	used := map[string]bool{}
	out := map[string]string{}
	for _, h := range headers {
		key := strings.ToLower(strings.TrimSpace(h))
		field := synonyms[key]
		if field == "" && allowed[strings.ReplaceAll(key, " ", "_")] {
			field = strings.ReplaceAll(key, " ", "_")
		}
		if field == "title" && entity == "contact" {
			field = "job_title"
		}
		if field != "" && allowed[field] && !used[field] {
			out[h], used[field] = field, true
		}
	}
	return out
}

func fieldsFor(entity string) []string {
	if entity == "lead" {
		return LeadFields
	}
	return ContactFields
}

type Service struct {
	Pool *pgxpool.Pool
	Jobs jobs.Inserter
}

func checkEntity(p authorization.Principal, entity string) error {
	switch entity {
	case "contact":
		return p.Require(authorization.ContactCreate)
	case "lead":
		return p.Require(authorization.LeadCreate)
	}
	return apperr.Field("entity_type", "Import contacts or leads.")
}

func (s *Service) Preview(ctx context.Context, p authorization.Principal, entity, filename string, data []byte) (Preview, error) {
	if err := checkEntity(p, entity); err != nil {
		return Preview{}, err
	}
	rows, _, err := readTable(filename, data)
	if err != nil {
		return Preview{}, err
	}
	if len(rows) < 2 {
		return Preview{}, apperr.Field("file", "The file needs a header row and at least one data row.")
	}
	sample := rows[1:]
	if len(sample) > 5 {
		sample = sample[:5]
	}
	return Preview{Headers: rows[0], SampleRows: sample, TotalRows: len(rows) - 1, SuggestedMapping: suggest(rows[0], entity), AvailableFields: fieldsFor(entity)}, nil
}

type StartInput struct {
	EntityType        string
	Filename          string
	Data              []byte
	Mapping           map[string]string
	DuplicateStrategy string
}

// Start stores the file and enqueues processing.
func (s *Service) Start(ctx context.Context, p authorization.Principal, in StartInput) (Import, error) {
	if err := checkEntity(p, in.EntityType); err != nil {
		return Import{}, err
	}
	if in.DuplicateStrategy == "" {
		in.DuplicateStrategy = "skip"
	}
	if in.DuplicateStrategy != "skip" && in.DuplicateStrategy != "update" && in.DuplicateStrategy != "create" {
		return Import{}, apperr.Field("duplicate_strategy", "Use skip, update or create.")
	}
	rows, format, err := readTable(in.Filename, in.Data)
	if err != nil {
		return Import{}, err
	}
	if len(rows) < 2 {
		return Import{}, apperr.Field("file", "The file needs a header row and at least one data row.")
	}
	if len(rows)-1 > MaxRows {
		return Import{}, apperr.Field("file", fmt.Sprintf("Import at most %d rows at a time.", MaxRows))
	}
	allowed := map[string]bool{}
	for _, f := range fieldsFor(in.EntityType) {
		allowed[f] = true
	}
	headers := map[string]bool{}
	for _, h := range rows[0] {
		headers[h] = true
	}
	if len(in.Mapping) == 0 {
		return Import{}, apperr.Field("mapping", "Map at least one column.")
	}
	for col, field := range in.Mapping {
		if !headers[col] {
			return Import{}, apperr.Field("mapping", fmt.Sprintf("Column %q is not in the file.", col))
		}
		if !allowed[field] && !strings.HasPrefix(field, "custom_fields.") {
			return Import{}, apperr.Field("mapping", fmt.Sprintf("Unknown field %q.", field))
		}
	}
	mapping, _ := json.Marshal(in.Mapping)
	var out Import
	err = database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		row, err := workdb.New(tx).InsertImport(ctx, workdb.InsertImportParams{ID: ids.New(), OrganizationID: p.OrganizationID, EntityType: in.EntityType,
			Filename: filepath.Base(in.Filename), FileFormat: format, FileData: in.Data, Mapping: mapping, DuplicateStrategy: in.DuplicateStrategy,
			TotalRows: int32(len(rows) - 1), CreatedBy: p.MembershipID})
		if err != nil {
			return err
		}
		out = importFrom(workdb.DataImport{ID: row.ID, EntityType: row.EntityType, Status: row.Status, Filename: row.Filename, FileFormat: row.FileFormat,
			Mapping: row.Mapping, DuplicateStrategy: row.DuplicateStrategy, TotalRows: row.TotalRows, Errors: row.Errors, CreatedAt: row.CreatedAt})
		if _, err := s.Jobs.InsertTx(ctx, tx, ImportArgs{OrganizationID: p.OrganizationID, ImportID: row.ID, UserID: p.UserID}, nil); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{OrganizationID: p.OrganizationID, ActorType: audit.ActorUser, ActorID: p.UserID,
			Action: "data.import_started", ResourceType: "import", ResourceID: row.ID,
			Changes: map[string]audit.Change{"rows": {After: len(rows) - 1}, "entity_type": {After: in.EntityType}}})
	})
	return out, err
}

func (s *Service) GetImport(ctx context.Context, p authorization.Principal, id uuid.UUID) (Import, error) {
	var out Import
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		row, err := workdb.New(tx).GetImport(ctx, workdb.GetImportParams{OrganizationID: p.OrganizationID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && row.CreatedBy != p.MembershipID && !p.Can(authorization.DataExport)) {
			return apperr.NotFound("Import not found.")
		}
		out = importFrom(row)
		return err
	})
	return out, err
}

func (s *Service) ListImports(ctx context.Context, p authorization.Principal) ([]Import, error) {
	var out []Import
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		rows, err := workdb.New(tx).ListImports(ctx, p.OrganizationID)
		for _, r := range rows {
			if r.CreatedBy != p.MembershipID && !p.Can(authorization.DataExport) {
				continue
			}
			out = append(out, importFrom(workdb.DataImport{ID: r.ID, EntityType: r.EntityType, Status: r.Status, Filename: r.Filename,
				FileFormat: r.FileFormat, Mapping: r.Mapping, DuplicateStrategy: r.DuplicateStrategy, TotalRows: r.TotalRows,
				CreatedRows: r.CreatedRows, UpdatedRows: r.UpdatedRows, SkippedRows: r.SkippedRows, FailedRows: r.FailedRows,
				Errors: r.Errors, CreatedAt: r.CreatedAt, CompletedAt: r.CompletedAt}))
		}
		return err
	})
	return out, err
}

func importFrom(r workdb.DataImport) Import {
	out := Import{ID: r.ID, EntityType: r.EntityType, Status: r.Status, Filename: r.Filename, Format: r.FileFormat, DuplicateStrategy: r.DuplicateStrategy,
		TotalRows: r.TotalRows, CreatedRows: r.CreatedRows, UpdatedRows: r.UpdatedRows, SkippedRows: r.SkippedRows, FailedRows: r.FailedRows,
		CreatedAt: r.CreatedAt.Time, Mapping: map[string]string{}, Errors: []RowError{}}
	_ = json.Unmarshal(r.Mapping, &out.Mapping)
	_ = json.Unmarshal(r.Errors, &out.Errors)
	if r.CompletedAt.Valid {
		t := r.CompletedAt.Time
		out.CompletedAt = &t
	}
	return out
}

// ImportArgs processes one import.
type ImportArgs struct {
	OrganizationID uuid.UUID `json:"organization_id"`
	ImportID       uuid.UUID `json:"import_id"`
	UserID         uuid.UUID `json:"user_id"`
}

func (ImportArgs) Kind() string { return "dataio.import" }
func (ImportArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueImports, MaxAttempts: 3}
}

// csvSafe neutralizes spreadsheet formula injection (B§30.4).
func csvSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func writeCSV(rows [][]string) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString("\xef\xbb\xbf") // UTF-8 BOM so Excel detects the encoding
	w := csv.NewWriter(&buf)
	for _, r := range rows {
		safe := make([]string, len(r))
		for i, v := range r {
			safe[i] = csvSafe(v)
		}
		if err := w.Write(safe); err != nil {
			return nil, err
		}
	}
	w.Flush()
	return buf.Bytes(), w.Error()
}

// ReadUpload extracts the uploaded file from a multipart request.
func ReadUpload(r *http.Request) (string, []byte, error) {
	if err := r.ParseMultipartForm(MaxFileSize); err != nil {
		return "", nil, apperr.Field("file", "Upload a file of at most 5 MB.")
	}
	f, hdr, err := r.FormFile("file")
	if err != nil {
		return "", nil, apperr.Field("file", "Attach the file to import.")
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxFileSize+1))
	if err != nil || len(data) > MaxFileSize {
		return "", nil, apperr.Field("file", "Upload a file of at most 5 MB.")
	}
	return hdr.Filename, data, nil
}
