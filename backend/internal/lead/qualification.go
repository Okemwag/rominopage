// Package lead owns leads: sources, qualification, scoring, assignment
// history and conversion into deals (M04; B§7.3; A§10).
package lead

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Okemwag/rominopage/backend/db/generated/salesdb"
	"github.com/Okemwag/rominopage/backend/internal/organization"
	"github.com/Okemwag/rominopage/backend/internal/platform/apperr"
	"github.com/Okemwag/rominopage/backend/internal/platform/ids"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// QualificationField is one criterion of a qualification framework.
type QualificationField struct {
	Key                   string   `json:"key"`
	Label                 string   `json:"label"`
	Type                  string   `json:"type"` // boolean | text | number | date | select
	Points                int      `json:"points"`
	RequiredForConversion bool     `json:"required_for_conversion"`
	Options               []string `json:"options,omitempty"`
}

// Qualification is the organization's framework (settings.lead_qualification).
type Qualification struct {
	Framework     string               `json:"framework"`
	Fields        []QualificationField `json:"fields"`
	HotThreshold  int                  `json:"hot_threshold"`
	WarmThreshold int                  `json:"warm_threshold"`
}

func boolField(key, label string, points int, required bool) QualificationField {
	return QualificationField{Key: key, Label: label, Type: "boolean", Points: points, RequiredForConversion: required}
}

// Frameworks are templates by industry (B§7.3, B§21.5 scoring weights).
var Frameworks = map[string]Qualification{
	"bant": {Framework: "bant", HotThreshold: 75, WarmThreshold: 45, Fields: []QualificationField{
		boolField("budget", "Budget confirmed", 25, true),
		boolField("authority", "Decision-maker identified", 20, false),
		boolField("need", "Clear business need", 25, true),
		boolField("timeline", "Purchase within 30 days", 20, false),
		boolField("engagement", "Positive engagement", 10, false),
	}},
	"property_management": {Framework: "property_management", HotThreshold: 75, WarmThreshold: 45, Fields: []QualificationField{
		{Key: "property_location", Label: "Property location", Type: "text", Points: 10, RequiredForConversion: true},
		{Key: "rental_units", Label: "Number of rental units", Type: "number", Points: 20, RequiredForConversion: true},
		{Key: "average_rent", Label: "Average monthly rent (KES)", Type: "number", Points: 10},
		{Key: "current_solution", Label: "Current management process", Type: "text", Points: 10},
		{Key: "challenges", Label: "Current challenges", Type: "text", Points: 15},
		boolField("decision_maker", "Decision-maker available", 20, false),
		{Key: "implementation_date", Label: "Expected start date", Type: "date", Points: 15},
	}},
	"real_estate": {Framework: "real_estate", HotThreshold: 75, WarmThreshold: 45, Fields: []QualificationField{
		{Key: "preferred_location", Label: "Preferred location", Type: "text", Points: 15, RequiredForConversion: true},
		{Key: "property_type", Label: "Property type", Type: "select", Points: 10, Options: []string{"apartment", "house", "land", "commercial"}},
		{Key: "budget_kes", Label: "Budget (KES)", Type: "number", Points: 25, RequiredForConversion: true},
		boolField("financing_ready", "Financing ready", 20, false),
		{Key: "move_date", Label: "Target move date", Type: "date", Points: 15},
		boolField("viewing_booked", "Viewing booked", 15, false),
	}},
	"solar": {Framework: "solar", HotThreshold: 75, WarmThreshold: 45, Fields: []QualificationField{
		{Key: "site_location", Label: "Site location", Type: "text", Points: 15, RequiredForConversion: true},
		{Key: "monthly_bill_kes", Label: "Monthly electricity bill (KES)", Type: "number", Points: 25},
		boolField("owns_property", "Owns the property", 20, true),
		boolField("roof_suitable", "Roof or ground space suitable", 20, false),
		boolField("financing_needed", "Needs financing", 0, false),
		boolField("timeline", "Install within 60 days", 20, false),
	}},
}

// FrameworkForIndustry picks the default framework for a new organization.
func FrameworkForIndustry(industry string) Qualification {
	if q, ok := Frameworks[industry]; ok {
		return q
	}
	return Frameworks["bant"]
}

func (q Qualification) validate() error {
	if q.HotThreshold <= q.WarmThreshold || q.WarmThreshold < 0 || q.HotThreshold > 100 {
		return apperr.Field("hot_threshold", "Use thresholds with 0 ≤ warm < hot ≤ 100.")
	}
	if len(q.Fields) == 0 || len(q.Fields) > 30 {
		return apperr.Field("fields", "Use between 1 and 30 criteria.")
	}
	seen := map[string]bool{}
	for _, f := range q.Fields {
		if f.Key == "" || seen[f.Key] || len(f.Key) > 50 {
			return apperr.Field("fields", "Each criterion needs a unique key.")
		}
		seen[f.Key] = true
		switch f.Type {
		case "boolean", "text", "number", "date", "select":
		default:
			return apperr.Field("fields", fmt.Sprintf("Unknown type %q for %s.", f.Type, f.Key))
		}
		if f.Points < 0 || f.Points > 100 {
			return apperr.Field("fields", "Points must be between 0 and 100.")
		}
	}
	return nil
}

// satisfied reports whether a qualification answer earns its points.
func satisfied(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case float64:
		return t > 0
	case string:
		return strings.TrimSpace(t) != ""
	case nil:
		return false
	default:
		return true
	}
}

// Score computes the deterministic rules-based score and temperature
// (B§7.12 lead scoring model).
func (q Qualification) Score(data map[string]any) (int16, string) {
	if len(data) == 0 {
		return 0, "unclassified"
	}
	total := 0
	for _, f := range q.Fields {
		if satisfied(data[f.Key]) {
			total += f.Points
		}
	}
	if total > 100 {
		total = 100
	}
	switch {
	case total >= q.HotThreshold:
		return int16(total), "hot"
	case total >= q.WarmThreshold:
		return int16(total), "warm"
	default:
		return int16(total), "cold"
	}
}

// Clean validates qualification answers against the framework.
func (q Qualification) Clean(data map[string]any) (map[string]any, error) {
	fields := map[string]QualificationField{}
	for _, f := range q.Fields {
		fields[f.Key] = f
	}
	out := map[string]any{}
	for k, v := range data {
		f, ok := fields[k]
		if !ok {
			return nil, apperr.Field("qualification_data."+k, "Not part of this organization's qualification criteria.")
		}
		if v == nil {
			continue
		}
		ok = false
		switch f.Type {
		case "boolean":
			_, ok = v.(bool)
		case "number":
			_, ok = v.(float64)
		case "text", "date":
			s, isStr := v.(string)
			ok = isStr && len(s) <= 1000
		case "select":
			s, isStr := v.(string)
			for _, o := range f.Options {
				ok = ok || (isStr && o == s)
			}
		}
		if !ok {
			return nil, apperr.Field("qualification_data."+k, "Wrong type for "+f.Label+".")
		}
		out[k] = v
	}
	return out, nil
}

// missingForConversion lists required criteria without a satisfying answer.
func (q Qualification) missingForConversion(data map[string]any) []string {
	var missing []string
	for _, f := range q.Fields {
		if f.RequiredForConversion && !satisfied(data[f.Key]) {
			missing = append(missing, f.Label)
		}
	}
	return missing
}

const settingsKey = "lead_qualification"

// loadQualification reads the organization's framework (default BANT).
func loadQualification(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) (Qualification, int32, error) {
	var raw []byte
	var version int32
	if err := tx.QueryRow(ctx, "SELECT settings -> 'lead_qualification', version FROM organizations WHERE id = $1", orgID).Scan(&raw, &version); err != nil {
		return Qualification{}, 0, err
	}
	q := Frameworks["bant"]
	if len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &q); err != nil {
			return Qualification{}, 0, err
		}
	}
	return q, version, nil
}

// Default lead sources every organization starts with.
var defaultSources = []struct{ Name, Type string }{
	{"Manual entry", "manual"}, {"Walk-in", "walk_in"}, {"Phone call", "phone"}, {"WhatsApp", "whatsapp"},
	{"Referral", "referral"}, {"Website", "website"}, {"Facebook lead ads", "meta_lead_ads"},
	{"Instagram lead ads", "instagram_lead_ads"}, {"Email", "email"}, {"Import", "import"},
}

// Seeder adds default lead sources and the industry qualification framework.
type Seeder struct{}

func (Seeder) SeedOrganization(ctx context.Context, tx pgx.Tx, org organization.Organization, _ uuid.UUID) error {
	q := salesdb.New(tx)
	for _, s := range defaultSources {
		if _, err := q.InsertLeadSource(ctx, salesdb.InsertLeadSourceParams{ID: ids.New(), OrganizationID: org.ID, Name: s.Name, SourceType: s.Type, IsSystem: true}); err != nil {
			return err
		}
	}
	industry := ""
	if org.Industry != nil {
		industry = *org.Industry
	}
	framework, _ := json.Marshal(FrameworkForIndustry(industry))
	_, err := tx.Exec(ctx, "UPDATE organizations SET settings = jsonb_set(settings, '{lead_qualification}', $2::jsonb) WHERE id = $1", org.ID, framework)
	return err
}
