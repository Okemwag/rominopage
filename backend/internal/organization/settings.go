package organization

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"time"

	"github.com/Okemwag/rominopage/backend/db/generated/organizationdb"
	"github.com/Okemwag/rominopage/backend/internal/audit"
	"github.com/Okemwag/rominopage/backend/internal/authorization"
	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/Okemwag/rominopage/backend/internal/platform/database"
	"github.com/jackc/pgx/v5"
)

// DayHours is one day's opening window in the organization's timezone.
type DayHours struct {
	Open  string `json:"open"`
	Close string `json:"close"`
}

// Settings is the organization-owned part of organizations.settings. Other
// modules (lead qualification) store their own keys alongside.
type Settings struct {
	BusinessHours map[string]*DayHours `json:"business_hours"`
	Holidays      []string             `json:"holidays"`
}

var weekdays = []string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"}

var hhmm = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)

// DefaultSettings: Monday–Friday 08:00–17:00, Saturday 09:00–13:00.
func DefaultSettings() Settings {
	week := &DayHours{Open: "08:00", Close: "17:00"}
	return Settings{
		BusinessHours: map[string]*DayHours{"mon": week, "tue": week, "wed": week, "thu": week, "fri": week,
			"sat": {Open: "09:00", Close: "13:00"}, "sun": nil},
		Holidays: []string{},
	}
}

func (s Settings) validate() error {
	for day, h := range s.BusinessHours {
		known := false
		for _, d := range weekdays {
			known = known || d == day
		}
		if !known {
			return apperr.Field("business_hours", "Use the day keys mon, tue, wed, thu, fri, sat and sun.")
		}
		if h != nil && (!hhmm.MatchString(h.Open) || !hhmm.MatchString(h.Close) || h.Open >= h.Close) {
			return apperr.Field("business_hours", "Each day needs open and close times like 08:00 and 17:00, with open before close.")
		}
	}
	if len(s.Holidays) > 100 {
		return apperr.Field("holidays", "Up to 100 holidays.")
	}
	for _, d := range s.Holidays {
		if _, err := time.Parse("2006-01-02", d); err != nil {
			return apperr.Field("holidays", "Use dates like 2026-12-25.")
		}
	}
	return nil
}

func (s *Service) GetSettings(ctx context.Context, p authorization.Principal) (Settings, int32, error) {
	var out Settings
	var version int32
	err := database.InTenantTx(ctx, s.pool, p.OrganizationID, func(tx pgx.Tx) error {
		org, err := organizationdb.New(tx).GetOrganization(ctx, p.OrganizationID)
		if err != nil {
			return err
		}
		version = org.Version
		out = DefaultSettings()
		return json.Unmarshal(org.Settings, &out)
	})
	return out, version, err
}

type UpdateSettingsInput struct {
	ExpectedVersion int32                `json:"expected_version" validate:"required,min=1"`
	BusinessHours   map[string]*DayHours `json:"business_hours"`
	Holidays        []string             `json:"holidays"`
}

// UpdateSettings changes business hours and holidays (organization.manage),
// preserving keys owned by other modules.
func (s *Service) UpdateSettings(ctx context.Context, p authorization.Principal, in UpdateSettingsInput) (Settings, error) {
	if err := p.Require(authorization.OrganizationManage); err != nil {
		return Settings{}, err
	}
	var out Settings
	err := database.InTenantTx(ctx, s.pool, p.OrganizationID, func(tx pgx.Tx) error {
		q := organizationdb.New(tx)
		org, err := q.GetOrganization(ctx, p.OrganizationID)
		if err != nil {
			return err
		}
		raw := map[string]json.RawMessage{}
		if err := json.Unmarshal(org.Settings, &raw); err != nil {
			return err
		}
		current := DefaultSettings()
		_ = json.Unmarshal(org.Settings, &current)
		if in.BusinessHours != nil {
			current.BusinessHours = in.BusinessHours
		}
		if in.Holidays != nil {
			current.Holidays = in.Holidays
		}
		if err := current.validate(); err != nil {
			return err
		}
		raw["business_hours"], _ = json.Marshal(current.BusinessHours)
		raw["holidays"], _ = json.Marshal(current.Holidays)
		merged, _ := json.Marshal(raw)
		if _, err := q.UpdateSettings(ctx, organizationdb.UpdateSettingsParams{ID: p.OrganizationID, Settings: merged, ExpectedVersion: in.ExpectedVersion}); errors.Is(err, pgx.ErrNoRows) {
			return apperr.VersionConflict
		} else if err != nil {
			return err
		}
		out = current
		return audit.Record(ctx, tx, audit.Entry{OrganizationID: p.OrganizationID, ActorType: audit.ActorUser, ActorID: p.UserID,
			Action: "organization.settings_updated", ResourceType: "organization", ResourceID: p.OrganizationID})
	})
	return out, err
}

func defaultSettingsJSON() []byte {
	b, _ := json.Marshal(DefaultSettings())
	return b
}
