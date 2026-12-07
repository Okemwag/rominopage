package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/Okemwag/rominopage/backend/db/generated/salesdb"
	"github.com/Okemwag/rominopage/backend/internal/audit"
	"github.com/Okemwag/rominopage/backend/internal/authorization"
	"github.com/Okemwag/rominopage/backend/internal/organization"
	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/Okemwag/rominopage/backend/internal/platform/ids"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Stage struct {
	ID             uuid.UUID `json:"id"`
	Name           string    `json:"name"`
	Position       int32     `json:"position"`
	Probability    int16     `json:"probability"`
	Type           string    `json:"stage_type"`
	Color          string    `json:"color"`
	RottingDays    *int32    `json:"rotting_days"`
	RequiredFields []string  `json:"required_fields"`
}

type Config struct {
	WinReasons  []string `json:"win_reasons"`
	LossReasons []string `json:"loss_reasons"`
}

type Pipeline struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	IsDefault   bool      `json:"is_default"`
	IsActive    bool      `json:"is_active"`
	Config
	Stages    []Stage   `json:"stages"`
	Version   int32     `json:"version"`
	CreatedAt time.Time `json:"created_at"`
}

var (
	ErrNotFound      = apperr.NotFound("Pipeline not found.")
	ErrStageNotFound = apperr.NotFound("Stage not found.")
)

var colors = map[string]bool{"gray": true, "red": true, "orange": true, "yellow": true, "green": true, "teal": true, "blue": true, "purple": true, "pink": true}

// RequiredFieldKeys are deal fields a stage may require (PIP-005); custom
// fields use "custom_fields.<key>".
var RequiredFieldKeys = map[string]bool{"value_minor": true, "expected_close_date": true, "company_id": true, "description": true}

type Service struct{ Pool *pgxpool.Pool }

// Seeder creates the industry pipeline for new organizations.
type Seeder struct{}

func (Seeder) SeedOrganization(ctx context.Context, tx pgx.Tx, org organization.Organization, _ uuid.UUID) error {
	industry := ""
	if org.Industry != nil {
		industry = *org.Industry
	}
	_, err := createFromTemplate(ctx, tx, org.ID, TemplateFor(industry), true)
	return err
}

func createFromTemplate(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, t Template, isDefault bool) (uuid.UUID, error) {
	q := salesdb.New(tx)
	cfg, _ := json.Marshal(Config{WinReasons: t.Win, LossReasons: t.Loss})
	p, err := q.InsertPipeline(ctx, salesdb.InsertPipelineParams{ID: ids.New(), OrganizationID: orgID, Name: t.Name, IsDefault: isDefault, Configuration: cfg})
	if err != nil {
		return uuid.Nil, err
	}
	for i, st := range t.Stages {
		if _, err := q.InsertStage(ctx, salesdb.InsertStageParams{ID: ids.New(), OrganizationID: orgID, PipelineID: p.ID, Name: st.Name,
			Position: int32(i), Probability: st.Probability, StageType: st.Type, Color: st.Color, RequiredFields: []byte("[]")}); err != nil {
			return uuid.Nil, err
		}
	}
	return p.ID, nil
}

// lock takes the pipeline row lock so structural changes (and the checks that
// guard them, such as "at least one open stage") can't interleave.
func lock(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID) error {
	_, err := salesdb.New(tx).LockPipeline(ctx, salesdb.LockPipelineParams{OrganizationID: orgID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func (s *Service) load(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID) (Pipeline, error) {
	q := salesdb.New(tx)
	row, err := q.GetPipeline(ctx, salesdb.GetPipelineParams{OrganizationID: orgID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return Pipeline{}, ErrNotFound
	}
	if err != nil {
		return Pipeline{}, err
	}
	stages, err := q.ListStages(ctx, salesdb.ListStagesParams{OrganizationID: orgID, PipelineID: id})
	if err != nil {
		return Pipeline{}, err
	}
	return toPipeline(row, stages), nil
}

func toPipeline(row salesdb.Pipeline, stages []salesdb.PipelineStage) Pipeline {
	p := Pipeline{ID: row.ID, Name: row.Name, Description: row.Description, IsDefault: row.IsDefault, IsActive: row.IsActive,
		Version: row.Version, CreatedAt: row.CreatedAt.Time, Stages: []Stage{}}
	_ = json.Unmarshal(row.Configuration, &p.Config)
	if p.WinReasons == nil {
		p.WinReasons = []string{}
	}
	if p.LossReasons == nil {
		p.LossReasons = []string{}
	}
	for _, st := range stages {
		p.Stages = append(p.Stages, ToStage(st))
	}
	return p
}

// ToStage converts a stage row.
func ToStage(st salesdb.PipelineStage) Stage {
	out := Stage{ID: st.ID, Name: st.Name, Position: st.Position, Probability: st.Probability, Type: st.StageType, Color: st.Color, RequiredFields: []string{}}
	if st.RottingDays.Valid {
		v := st.RottingDays.Int32
		out.RottingDays = &v
	}
	_ = json.Unmarshal(st.RequiredFields, &out.RequiredFields)
	return out
}

func (s *Service) List(ctx context.Context, p authorization.Principal) ([]Pipeline, error) {
	if err := p.Require(authorization.DealRead); err != nil {
		return nil, err
	}
	var out []Pipeline
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		rows, err := salesdb.New(tx).ListPipelines(ctx, p.OrganizationID)
		if err != nil {
			return err
		}
		for _, r := range rows {
			pl, err := s.load(ctx, tx, p.OrganizationID, r.ID)
			if err != nil {
				return err
			}
			out = append(out, pl)
		}
		return nil
	})
	return out, err
}

func (s *Service) Get(ctx context.Context, p authorization.Principal, id uuid.UUID) (Pipeline, error) {
	if err := p.Require(authorization.DealRead); err != nil {
		return Pipeline{}, err
	}
	var out Pipeline
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		var err error
		out, err = s.load(ctx, tx, p.OrganizationID, id)
		return err
	})
	return out, err
}

type CreateInput struct {
	Name        string   `json:"name" validate:"required,max=100"`
	Description string   `json:"description" validate:"max=500"`
	Template    string   `json:"template" validate:"max=50"`
	WinReasons  []string `json:"win_reasons" validate:"max=30,dive,max=100"`
	LossReasons []string `json:"loss_reasons" validate:"max=30,dive,max=100"`
	MakeDefault bool     `json:"make_default"`
}

// Create adds a pipeline from a template (PIP-001).
func (s *Service) Create(ctx context.Context, p authorization.Principal, in CreateInput) (Pipeline, error) {
	if err := p.Require(authorization.PipelineManage); err != nil {
		return Pipeline{}, err
	}
	t := TemplateFor(in.Template)
	t.Name = strings.TrimSpace(in.Name)
	if in.WinReasons != nil {
		t.Win = in.WinReasons
	}
	if in.LossReasons != nil {
		t.Loss = in.LossReasons
	}
	var out Pipeline
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		if in.MakeDefault {
			if err := salesdb.New(tx).ClearDefaultPipeline(ctx, p.OrganizationID); err != nil {
				return err
			}
		}
		id, err := createFromTemplate(ctx, tx, p.OrganizationID, t, in.MakeDefault)
		if err != nil {
			return err
		}
		if in.Description != "" {
			if _, err := tx.Exec(ctx, "UPDATE pipelines SET description = $3 WHERE organization_id = $1 AND id = $2", p.OrganizationID, id, in.Description); err != nil {
				return err
			}
		}
		if out, err = s.load(ctx, tx, p.OrganizationID, id); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{OrganizationID: p.OrganizationID, ActorType: audit.ActorUser, ActorID: p.UserID,
			Action: "pipeline.created", ResourceType: "pipeline", ResourceID: id})
	})
	return out, err
}

type UpdateInput struct {
	ExpectedVersion int32    `json:"expected_version" validate:"required,min=1"`
	Name            *string  `json:"name" validate:"omitempty,max=100"`
	Description     *string  `json:"description" validate:"omitempty,max=500"`
	IsActive        *bool    `json:"is_active"`
	WinReasons      []string `json:"win_reasons" validate:"max=30,dive,max=100"`
	LossReasons     []string `json:"loss_reasons" validate:"max=30,dive,max=100"`
	MakeDefault     bool     `json:"make_default"`
}

func (s *Service) Update(ctx context.Context, p authorization.Principal, id uuid.UUID, in UpdateInput) (Pipeline, error) {
	if err := p.Require(authorization.PipelineManage); err != nil {
		return Pipeline{}, err
	}
	var out Pipeline
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		q := salesdb.New(tx)
		if err := lock(ctx, tx, p.OrganizationID, id); err != nil {
			return err
		}
		cur, err := s.load(ctx, tx, p.OrganizationID, id)
		if err != nil {
			return err
		}
		name, desc, active := cur.Name, cur.Description, cur.IsActive
		if in.Name != nil && strings.TrimSpace(*in.Name) != "" {
			name = strings.TrimSpace(*in.Name)
		}
		if in.Description != nil {
			desc = *in.Description
		}
		if in.IsActive != nil {
			active = *in.IsActive
		}
		cfg := cur.Config
		if in.WinReasons != nil {
			cfg.WinReasons = in.WinReasons
		}
		if in.LossReasons != nil {
			cfg.LossReasons = in.LossReasons
		}
		if in.MakeDefault && !active {
			return apperr.Conflict("An inactive pipeline can't be the default. Activate it first.")
		}
		if cur.IsDefault && !active {
			return apperr.Conflict("The default pipeline can't be deactivated. Make another pipeline the default first.")
		}
		cfgJSON, _ := json.Marshal(cfg)
		if _, err := q.UpdatePipeline(ctx, salesdb.UpdatePipelineParams{OrganizationID: p.OrganizationID, ID: id, Name: name, Description: desc,
			IsActive: active, Configuration: cfgJSON, ExpectedVersion: in.ExpectedVersion}); errors.Is(err, pgx.ErrNoRows) {
			return apperr.VersionConflict
		} else if err != nil {
			return err
		}
		if in.MakeDefault && !cur.IsDefault {
			if err := q.ClearDefaultPipeline(ctx, p.OrganizationID); err != nil {
				return err
			}
			if err := q.SetDefaultPipeline(ctx, salesdb.SetDefaultPipelineParams{OrganizationID: p.OrganizationID, ID: id}); err != nil {
				return err
			}
		}
		out, err = s.load(ctx, tx, p.OrganizationID, id)
		return err
	})
	return out, err
}

func (s *Service) Delete(ctx context.Context, p authorization.Principal, id uuid.UUID) error {
	if err := p.Require(authorization.PipelineManage); err != nil {
		return err
	}
	return database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		q := salesdb.New(tx)
		cur, err := s.load(ctx, tx, p.OrganizationID, id)
		if err != nil {
			return err
		}
		if cur.IsDefault {
			return apperr.Conflict("The default pipeline can't be deleted.")
		}
		n, err := q.CountOpenDealsInPipeline(ctx, salesdb.CountOpenDealsInPipelineParams{OrganizationID: p.OrganizationID, PipelineID: id})
		if err != nil {
			return err
		}
		if n > 0 {
			return apperr.Conflict("Move or close the open deals in this pipeline first.")
		}
		if err := q.DeletePipeline(ctx, salesdb.DeletePipelineParams{OrganizationID: p.OrganizationID, ID: id}); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{OrganizationID: p.OrganizationID, ActorType: audit.ActorUser, ActorID: p.UserID,
			Action: "pipeline.deleted", ResourceType: "pipeline", ResourceID: id})
	})
}

type StageInput struct {
	Name           string   `json:"name" validate:"required,max=100"`
	Probability    int16    `json:"probability" validate:"min=0,max=100"`
	Type           string   `json:"stage_type"`
	Color          string   `json:"color"`
	RottingDays    *int32   `json:"rotting_days" validate:"omitempty,min=1,max=3650"`
	RequiredFields []string `json:"required_fields" validate:"max=20"`
	Position       *int32   `json:"position" validate:"omitempty,min=0"`
}

func (in *StageInput) normalize() error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Type == "" {
		in.Type = "open"
	}
	if in.Type != "open" && in.Type != "won" && in.Type != "lost" {
		return apperr.Field("stage_type", "Use open, won or lost.")
	}
	if in.Type == "won" {
		in.Probability = 100
	}
	if in.Type == "lost" {
		in.Probability = 0
	}
	if in.Color == "" {
		in.Color = "gray"
	}
	if !colors[in.Color] {
		return apperr.Field("color", "Use gray, red, orange, yellow, green, teal, blue, purple or pink.")
	}
	for _, f := range in.RequiredFields {
		if !RequiredFieldKeys[f] && !strings.HasPrefix(f, "custom_fields.") {
			return apperr.Field("required_fields", "Unknown deal field "+f+".")
		}
	}
	if in.RequiredFields == nil {
		in.RequiredFields = []string{}
	}
	return nil
}

// AddStage appends a stage, or inserts it at position (PIP-002).
func (s *Service) AddStage(ctx context.Context, p authorization.Principal, pipelineID uuid.UUID, in StageInput) (Pipeline, error) {
	if err := p.Require(authorization.PipelineManage); err != nil {
		return Pipeline{}, err
	}
	if err := in.normalize(); err != nil {
		return Pipeline{}, err
	}
	var out Pipeline
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		if err := lock(ctx, tx, p.OrganizationID, pipelineID); err != nil {
			return err
		}
		cur, err := s.load(ctx, tx, p.OrganizationID, pipelineID)
		if err != nil {
			return err
		}
		order := make([]uuid.UUID, 0, len(cur.Stages)+1)
		for _, st := range cur.Stages {
			order = append(order, st.ID)
		}
		req, _ := json.Marshal(in.RequiredFields)
		rot := pgtype.Int4{}
		if in.RottingDays != nil {
			rot = pgtype.Int4{Int32: *in.RottingDays, Valid: true}
		}
		// Insert at a temporary position past the end, then renumber.
		st, err := salesdb.New(tx).InsertStage(ctx, salesdb.InsertStageParams{ID: ids.New(), OrganizationID: p.OrganizationID, PipelineID: pipelineID,
			Name: in.Name, Position: int32(len(order) + 1000), Probability: in.Probability, StageType: in.Type, Color: in.Color, RottingDays: rot, RequiredFields: req})
		if err != nil {
			return err
		}
		pos := len(order)
		if in.Position != nil && int(*in.Position) < pos {
			pos = int(*in.Position)
		}
		order = append(order[:pos], append([]uuid.UUID{st.ID}, order[pos:]...)...)
		if err := renumber(ctx, tx, p.OrganizationID, order); err != nil {
			return err
		}
		out, err = s.load(ctx, tx, p.OrganizationID, pipelineID)
		return err
	})
	return out, err
}

func (s *Service) UpdateStage(ctx context.Context, p authorization.Principal, pipelineID, stageID uuid.UUID, in StageInput) (Pipeline, error) {
	if err := p.Require(authorization.PipelineManage); err != nil {
		return Pipeline{}, err
	}
	if err := in.normalize(); err != nil {
		return Pipeline{}, err
	}
	var out Pipeline
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		q := salesdb.New(tx)
		if err := lock(ctx, tx, p.OrganizationID, pipelineID); err != nil {
			return err
		}
		st, err := q.GetStage(ctx, salesdb.GetStageParams{OrganizationID: p.OrganizationID, ID: stageID})
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && st.PipelineID != pipelineID) {
			return ErrStageNotFound
		}
		if err != nil {
			return err
		}
		if st.StageType == "open" && in.Type != "open" {
			cur, err := s.load(ctx, tx, p.OrganizationID, pipelineID)
			if err != nil {
				return err
			}
			opens := 0
			for _, o := range cur.Stages {
				if o.Type == "open" {
					opens++
				}
			}
			if opens <= 1 {
				return apperr.Conflict("A pipeline needs at least one open stage.")
			}
		}
		if st.StageType != in.Type {
			n, err := q.CountDealsInStage(ctx, salesdb.CountDealsInStageParams{OrganizationID: p.OrganizationID, StageID: stageID})
			if err != nil {
				return err
			}
			if n > 0 {
				return apperr.Conflict("A stage that holds deals can't change between open, won and lost.")
			}
		}
		req, _ := json.Marshal(in.RequiredFields)
		rot := pgtype.Int4{}
		if in.RottingDays != nil {
			rot = pgtype.Int4{Int32: *in.RottingDays, Valid: true}
		}
		if _, err := q.UpdateStage(ctx, salesdb.UpdateStageParams{OrganizationID: p.OrganizationID, ID: stageID, Name: in.Name,
			Probability: in.Probability, StageType: in.Type, Color: in.Color, RottingDays: rot, RequiredFields: req}); err != nil {
			return err
		}
		out, err = s.load(ctx, tx, p.OrganizationID, pipelineID)
		return err
	})
	return out, err
}

func (s *Service) DeleteStage(ctx context.Context, p authorization.Principal, pipelineID, stageID uuid.UUID) (Pipeline, error) {
	if err := p.Require(authorization.PipelineManage); err != nil {
		return Pipeline{}, err
	}
	var out Pipeline
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		q := salesdb.New(tx)
		if err := lock(ctx, tx, p.OrganizationID, pipelineID); err != nil {
			return err
		}
		cur, err := s.load(ctx, tx, p.OrganizationID, pipelineID)
		if err != nil {
			return err
		}
		var order []uuid.UUID
		found, opens := false, 0
		for _, st := range cur.Stages {
			if st.ID == stageID {
				found = true
				continue
			}
			if st.Type == "open" {
				opens++
			}
			order = append(order, st.ID)
		}
		if !found {
			return ErrStageNotFound
		}
		if opens == 0 {
			return apperr.Conflict("A pipeline needs at least one open stage.")
		}
		n, err := q.CountDealsInStage(ctx, salesdb.CountDealsInStageParams{OrganizationID: p.OrganizationID, StageID: stageID})
		if err != nil {
			return err
		}
		if n > 0 {
			return apperr.Conflict("Move the deals out of this stage first.")
		}
		if err := q.DeleteStage(ctx, salesdb.DeleteStageParams{OrganizationID: p.OrganizationID, ID: stageID}); err != nil {
			return err
		}
		if err := renumber(ctx, tx, p.OrganizationID, order); err != nil {
			return err
		}
		out, err = s.load(ctx, tx, p.OrganizationID, pipelineID)
		return err
	})
	return out, err
}

// Reorder sets the stage order; stageIDs must list every stage once.
func (s *Service) Reorder(ctx context.Context, p authorization.Principal, pipelineID uuid.UUID, stageIDs []uuid.UUID) (Pipeline, error) {
	if err := p.Require(authorization.PipelineManage); err != nil {
		return Pipeline{}, err
	}
	var out Pipeline
	err := database.InTenantTx(ctx, s.Pool, p.OrganizationID, func(tx pgx.Tx) error {
		if err := lock(ctx, tx, p.OrganizationID, pipelineID); err != nil {
			return err
		}
		cur, err := s.load(ctx, tx, p.OrganizationID, pipelineID)
		if err != nil {
			return err
		}
		have := map[uuid.UUID]bool{}
		for _, st := range cur.Stages {
			have[st.ID] = true
		}
		if len(stageIDs) != len(have) {
			return apperr.Field("stage_ids", "List every stage exactly once.")
		}
		for _, id := range stageIDs {
			if !have[id] {
				return apperr.Field("stage_ids", "List every stage exactly once.")
			}
			delete(have, id)
		}
		if err := renumber(ctx, tx, p.OrganizationID, stageIDs); err != nil {
			return err
		}
		out, err = s.load(ctx, tx, p.OrganizationID, pipelineID)
		return err
	})
	return out, err
}

// renumber assigns positions 0..n-1 in two passes to avoid unique collisions.
func renumber(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, order []uuid.UUID) error {
	q := salesdb.New(tx)
	for i, id := range order {
		if err := q.SetStagePosition(ctx, salesdb.SetStagePositionParams{OrganizationID: orgID, ID: id, Position: int32(10000 + i)}); err != nil {
			return err
		}
	}
	for i, id := range order {
		if err := q.SetStagePosition(ctx, salesdb.SetStagePositionParams{OrganizationID: orgID, ID: id, Position: int32(i)}); err != nil {
			return err
		}
	}
	return nil
}
