// Package pipeline owns sales pipelines and their ordered stages (M05;
// B§7.4; A§11).
package pipeline

// StageTemplate seeds a stage.
type StageTemplate struct {
	Name        string
	Probability int16
	Type        string // open | won | lost
	Color       string
}

type Template struct {
	Name   string
	Stages []StageTemplate
	Win    []string
	Loss   []string
}

func open(name string, p int16, color string) StageTemplate {
	return StageTemplate{name, p, "open", color}
}
func won(name string) StageTemplate  { return StageTemplate{name, 100, "won", "green"} }
func lost(name string) StageTemplate { return StageTemplate{name, 0, "lost", "red"} }

var defaultLoss = []string{"Price too high", "Chose a competitor", "No budget", "No response", "Not a fit", "Timing"}

// Templates by organization industry (B§43.2; A§11.2 default; Rentrow B§45.2).
var Templates = map[string]Template{
	"default": {Name: "Sales pipeline", Stages: []StageTemplate{
		open("New opportunity", 10, "gray"), open("Qualified", 20, "blue"), open("Meeting scheduled", 40, "teal"),
		open("Demonstration completed", 55, "purple"), open("Quotation sent", 70, "orange"), open("Negotiation", 85, "yellow"),
		won("Closed won"), lost("Closed lost")}, Win: []string{"Best value", "Relationship", "Product fit"}, Loss: defaultLoss},
	"real_estate": {Name: "Property sales", Stages: []StageTemplate{
		open("Inquiry", 10, "gray"), open("Qualified", 25, "blue"), open("Viewing scheduled", 45, "teal"),
		open("Offer made", 70, "orange"), open("Closing", 90, "yellow"), won("Sold / let"), lost("Lost")},
		Win: []string{"Right property", "Price agreed"}, Loss: defaultLoss},
	"property_management": {Name: "Landlord acquisition", Stages: []StageTemplate{
		open("New inquiry", 10, "gray"), open("Contacted", 20, "blue"), open("Qualified", 35, "teal"),
		open("Demo scheduled", 50, "purple"), open("Demo completed", 60, "purple"), open("Proposal sent", 75, "orange"),
		open("Negotiation", 85, "yellow"), won("Closed won"), lost("Closed lost")},
		Win: []string{"Saves time", "Better collections", "Referral"}, Loss: defaultLoss},
	"motor": {Name: "Vehicle sales", Stages: []StageTemplate{
		open("Vehicle inquiry", 10, "gray"), open("Financing", 35, "blue"), open("Test drive", 55, "teal"),
		open("Negotiation", 80, "yellow"), won("Purchased"), lost("Lost")},
		Win: []string{"Financing approved", "Right vehicle"}, Loss: append([]string{"Financing declined"}, defaultLoss...)},
	"insurance": {Name: "Policy sales", Stages: []StageTemplate{
		open("Prospect", 10, "gray"), open("Risk assessment", 35, "blue"), open("Quotation", 60, "orange"),
		open("Underwriting", 80, "yellow"), won("Policy issued"), lost("Lost")},
		Win: []string{"Best premium", "Cover fit"}, Loss: defaultLoss},
	"solar": {Name: "Solar installations", Stages: []StageTemplate{
		open("Inquiry", 10, "gray"), open("Site assessment", 30, "blue"), open("Proposal", 55, "orange"),
		open("Installation scheduled", 85, "yellow"), won("Installed"), lost("Lost")},
		Win: []string{"Savings", "Financing available"}, Loss: defaultLoss},
	"education": {Name: "Admissions", Stages: []StageTemplate{
		open("Inquiry", 10, "gray"), open("Application", 40, "blue"), open("Admission offered", 75, "orange"),
		won("Registered"), lost("Did not enrol")}, Win: []string{"Programme fit"}, Loss: defaultLoss},
}

// TemplateFor returns the template for an industry, falling back to default.
func TemplateFor(industry string) Template {
	if t, ok := Templates[industry]; ok {
		return t
	}
	return Templates["default"]
}
