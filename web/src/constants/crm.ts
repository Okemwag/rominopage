/** Enumerations mirrored from the backend (lowercase snake_case, SPEC §6). */

export const INDUSTRIES = [
    ["real_estate", "Real estate"], ["property_management", "Property management"], ["insurance", "Insurance"], ["motor", "Motor dealers"],
    ["solar", "Solar"], ["education", "Education"], ["travel", "Travel"], ["marketing_agency", "Marketing agency"],
    ["professional_services", "Professional services"], ["construction", "Construction"], ["ecommerce", "E-commerce"], ["general", "General sales"], ["other", "Other"],
] as const;

export const LEAD_STATUSES = ["new", "assigned", "contacted", "qualifying", "qualified", "unqualified", "converted", "archived"] as const;
/** Manual transitions the API accepts on POST /leads/{id}/status (qualify, convert and archive have their own actions). */
export const LEAD_MANUAL_TARGETS: Record<string, string[]> = {
    new: ["assigned", "contacted", "qualifying", "unqualified"],
    assigned: ["new", "contacted", "qualifying", "unqualified"],
    contacted: ["qualifying", "unqualified"],
    qualifying: ["contacted", "unqualified"],
    qualified: ["qualifying", "unqualified"],
    unqualified: ["contacted", "qualifying"],
};
export const TEMPERATURES = ["hot", "warm", "cold", "unclassified"] as const;
export const PRIORITIES = ["low", "normal", "high", "urgent"] as const;
export const TIMEFRAMES = ["immediate", "within_30_days", "within_90_days", "within_6_months", "later", "unknown"] as const;
export const SOURCE_TYPES = ["manual", "website", "whatsapp", "meta_lead_ads", "instagram_lead_ads", "phone", "email", "sms", "messenger", "instagram_dm", "referral", "walk_in", "import", "api", "qr_code", "other"] as const;
export const LIFECYCLES = ["prospect", "engaged", "qualified", "customer", "repeat_customer", "inactive"] as const;
export const TASK_TYPES = ["call", "whatsapp_follow_up", "email", "meeting", "demonstration", "site_visit", "quotation", "payment_follow_up", "contract", "general"] as const;
export const TASK_STATUSES = ["pending", "in_progress", "completed", "cancelled"] as const;
export const APPOINTMENT_STATUSES = ["scheduled", "completed", "cancelled", "no_show"] as const;
export const CUSTOM_FIELD_TYPES = ["text", "number", "boolean", "date", "select", "multi_select"] as const;
export const CURRENCIES = ["KES", "UGX", "TZS", "RWF", "NGN", "GHS", "ZAR", "USD"] as const;

/** Pipeline stage color names (validated by the API) mapped to the product palette. */
export const STAGE_COLORS: Record<string, string> = {
    gray: "#9ca3af", red: "#ef4444", orange: "#f97316", yellow: "#eab308", green: "#22c55e", teal: "#14b8a6", blue: "#3b82f6", purple: "#a855f7", pink: "#ec4899",
};
export const stageColor = (name: string) => STAGE_COLORS[name] ?? STAGE_COLORS.gray;
