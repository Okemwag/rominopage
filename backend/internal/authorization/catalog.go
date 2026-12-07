// Package authorization owns roles, permission grants and access checks
// (SPEC §3, B§5, B§30.3). Permission codes are "resource.action"; each grant
// carries a record scope (own, team or all).
package authorization

import "sort"

// Scope limits which records a grant applies to.
type Scope string

const (
	ScopeOwn  Scope = "own"
	ScopeTeam Scope = "team"
	ScopeAll  Scope = "all"
)

// Permission codes. Must match the permissions table seeded in migration
// 00003 (enforced by an integration test).
const (
	OrganizationManage  = "organization.manage"
	BillingManage       = "billing.manage"
	MemberRead          = "member.read"
	MemberManage        = "member.manage"
	TeamManage          = "team.manage"
	RoleManage          = "role.manage"
	AuditRead           = "audit.read"
	IntegrationManage   = "integration.manage"
	DataExport          = "data.export"
	ContactRead         = "contact.read"
	ContactCreate       = "contact.create"
	ContactUpdate       = "contact.update"
	ContactDelete       = "contact.delete"
	ContactMerge        = "contact.merge"
	LeadRead            = "lead.read"
	LeadCreate          = "lead.create"
	LeadUpdate          = "lead.update"
	LeadAssign          = "lead.assign"
	LeadConvert         = "lead.convert"
	PipelineManage      = "pipeline.manage"
	DealRead            = "deal.read"
	DealCreate          = "deal.create"
	DealUpdate          = "deal.update"
	DealClose           = "deal.close"
	DealApproveDiscount = "deal.approve_discount"
	TaskRead            = "task.read"
	TaskManage          = "task.manage"
	ConversationRead    = "conversation.read"
	ConversationReply   = "conversation.reply"
	ConversationAssign  = "conversation.assign"
	QuotationCreate     = "quotation.create"
	QuotationApprove    = "quotation.approve"
	InvoiceIssue        = "invoice.issue"
	PaymentReconcile    = "payment.reconcile"
	PaymentRefund       = "payment.refund"
	ReportRead          = "report.read"
	ReportFinancial     = "report.financial"
	WorkflowManage      = "workflow.manage"
	CampaignManage      = "campaign.manage"
)

// AllPermissions lists every permission code, sorted.
func AllPermissions() []string {
	all := []string{
		OrganizationManage, BillingManage, MemberRead, MemberManage, TeamManage, RoleManage,
		AuditRead, IntegrationManage, DataExport,
		ContactRead, ContactCreate, ContactUpdate, ContactDelete, ContactMerge,
		LeadRead, LeadCreate, LeadUpdate, LeadAssign, LeadConvert,
		PipelineManage, DealRead, DealCreate, DealUpdate, DealClose, DealApproveDiscount,
		TaskRead, TaskManage, ConversationRead, ConversationReply, ConversationAssign,
		QuotationCreate, QuotationApprove, InvoiceIssue, PaymentReconcile, PaymentRefund,
		ReportRead, ReportFinancial, WorkflowManage, CampaignManage,
	}
	sort.Strings(all)
	return all
}

// SystemRole is a role every organization receives at creation.
type SystemRole struct {
	Key, Name, Description string
	Grants                 map[string]Scope
}

const (
	RoleOwner     = "owner"
	RoleAdmin     = "admin"
	RoleManager   = "manager"
	RoleAgent     = "agent"
	RoleMarketing = "marketing"
	RoleFinance   = "finance"
	RoleViewer    = "viewer"
)

func grant(scope Scope, codes ...string) map[string]Scope {
	m := make(map[string]Scope, len(codes))
	for _, c := range codes {
		m[c] = scope
	}
	return m
}

func merge(ms ...map[string]Scope) map[string]Scope {
	out := map[string]Scope{}
	for _, m := range ms {
		for k, v := range m {
			out[k] = v
		}
	}
	return out
}

// SystemRoles returns the default roles from the B§5.9 matrix. "Configurable"
// and "delegated" cells are left out; owners grant them through custom roles.
func SystemRoles() []SystemRole {
	all := AllPermissions()
	adminCodes := make([]string, 0, len(all))
	for _, c := range all {
		if c != BillingManage && c != DataExport {
			adminCodes = append(adminCodes, c)
		}
	}
	return []SystemRole{
		{RoleOwner, "Owner", "Full control, including billing and ownership.", grant(ScopeAll, all...)},
		{RoleAdmin, "Administrator", "Manages users, configuration and integrations.", grant(ScopeAll, adminCodes...)},
		{RoleManager, "Sales manager", "Runs a sales team: assigns leads, reviews pipelines and approves discounts.", merge(
			grant(ScopeAll, MemberRead, ReportRead, QuotationCreate, QuotationApprove),
			grant(ScopeTeam, TeamManage, ContactRead, ContactCreate, ContactUpdate,
				LeadRead, LeadCreate, LeadUpdate, LeadAssign, LeadConvert,
				DealRead, DealCreate, DealUpdate, DealClose, DealApproveDiscount,
				TaskRead, TaskManage, ConversationRead, ConversationReply, ConversationAssign),
		)},
		{RoleAgent, "Sales representative", "Works assigned leads, deals and conversations.", merge(
			grant(ScopeAll, MemberRead, QuotationCreate),
			grant(ScopeOwn, ContactRead, ContactCreate, ContactUpdate, LeadRead, LeadCreate, LeadUpdate, LeadConvert,
				DealRead, DealCreate, DealUpdate, TaskRead, TaskManage, ConversationRead, ConversationReply, ReportRead),
		)},
		{RoleMarketing, "Marketing manager", "Manages lead sources, campaigns and attribution.", grant(ScopeAll,
			MemberRead, ContactRead, LeadRead, LeadCreate, ReportRead, CampaignManage)},
		{RoleFinance, "Finance officer", "Manages quotations, invoices and payments.", grant(ScopeAll,
			MemberRead, ContactRead, DealRead, QuotationCreate, QuotationApprove, InvoiceIssue,
			PaymentReconcile, PaymentRefund, ReportRead, ReportFinancial)},
		{RoleViewer, "Viewer", "Read-only access.", grant(ScopeAll,
			MemberRead, ContactRead, LeadRead, DealRead, TaskRead, ReportRead)},
	}
}
