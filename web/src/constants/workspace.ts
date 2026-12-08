import {
    BarChart3,
    Briefcase,
    Building2,
    CalendarDays,
    CheckSquare,
    CreditCard,
    FileSpreadsheet,
    FileText,
    Inbox,
    KanbanSquare,
    LayoutDashboard,
    Megaphone,
    Package,
    Plug,
    Settings,
    Users,
    Workflow,
    type LucideIcon,
} from "lucide-react";

export type ModuleStatus = "available" | "planned";

/** Sidebar groups, in display order. */
export type ModuleGroup = "sell" | "grow" | "money" | "workspace";
export const MODULE_GROUPS: { key: ModuleGroup; label: string }[] = [
    { key: "sell", label: "Sell" },
    { key: "grow", label: "Grow" },
    { key: "money", label: "Money" },
    { key: "workspace", label: "Workspace" },
];

export type WorkspaceModule = {
    slug: string;
    label: string;
    icon: LucideIcon;
    /** Delivery phase (SPEC §15, docs/BACKLOG.md). */
    phase: number;
    /** Governing section of the product specification. */
    spec: string;
    summary: string;
    status: ModuleStatus;
    group: ModuleGroup;
};

/** Main navigation, in the order of spec §55.4. */
export const WORKSPACE_MODULES: WorkspaceModule[] = [
    { slug: "dashboard", label: "Dashboard", icon: LayoutDashboard, phase: 1, spec: "§26.1", summary: "Executive overview of leads, pipeline, revenue and response times.", status: "available", group: "sell" },
    { slug: "inbox", label: "Inbox", icon: Inbox, phase: 3, spec: "§12", summary: "Every WhatsApp conversation in one shared inbox, assigned and answered in time.", status: "available", group: "sell" },
    { slug: "contacts", label: "Contacts", icon: Users, phase: 1, spec: "§8", summary: "People you sell to, with identities, consent and full history.", status: "available", group: "sell" },
    { slug: "companies", label: "Companies", icon: Building2, phase: 1, spec: "§9", summary: "Businesses, their decision-makers and company-level revenue.", status: "available", group: "sell" },
    { slug: "leads", label: "Leads", icon: Briefcase, phase: 1, spec: "§10", summary: "Every enquiry from every source, qualified and assigned.", status: "available", group: "sell" },
    { slug: "deals", label: "Deals", icon: KanbanSquare, phase: 1, spec: "§11", summary: "Pipelines, stages, forecasts and win/loss analysis.", status: "available", group: "sell" },
    { slug: "tasks", label: "Tasks", icon: CheckSquare, phase: 1, spec: "§19", summary: "Follow-ups, calls and reminders with due dates.", status: "available", group: "sell" },
    { slug: "calendar", label: "Calendar", icon: CalendarDays, phase: 1, spec: "§19.4", summary: "Appointments, team calendars and booking links.", status: "available", group: "sell" },
    { slug: "automations", label: "Automations", icon: Workflow, phase: 4, spec: "§20", summary: "No-code workflows with durable delays and history.", status: "planned", group: "grow" },
    { slug: "campaigns", label: "Campaigns", icon: Megaphone, phase: 6, spec: "§25", summary: "Segments and consent-checked broadcast campaigns.", status: "planned", group: "grow" },
    { slug: "products", label: "Products", icon: Package, phase: 5, spec: "§22", summary: "Product and service catalogue with price lists.", status: "planned", group: "money" },
    { slug: "quotations", label: "Quotations", icon: FileText, phase: 5, spec: "§23", summary: "Branded quotations with approval and acceptance.", status: "planned", group: "money" },
    { slug: "invoices", label: "Invoices", icon: FileSpreadsheet, phase: 6, spec: "§24", summary: "Invoices, credit notes and outstanding balances.", status: "planned", group: "money" },
    { slug: "payments", label: "Payments", icon: CreditCard, phase: 6, spec: "§24, §53", summary: "M-Pesa and card payments with reconciliation.", status: "planned", group: "money" },
    { slug: "reports", label: "Reports", icon: BarChart3, phase: 4, spec: "§26", summary: "Sales, marketing, communication and team performance.", status: "planned", group: "grow" },
    { slug: "integrations", label: "Integrations", icon: Plug, phase: 2, spec: "§13–17", summary: "WhatsApp Business, Facebook and Instagram lead ads and website forms.", status: "available", group: "grow" },
    { slug: "settings", label: "Settings", icon: Settings, phase: 1, spec: "§7.3", summary: "Organisation, members, roles, teams, pipelines, imports and security.", status: "available", group: "workspace" },
];

export function findModule(slug: string): WorkspaceModule | undefined {
    return WORKSPACE_MODULES.find((m) => m.slug === slug);
}

/** Organization slugs: lowercase letters, digits and single hyphens. */
export function isValidOrganizationSlug(slug: string): boolean {
    return /^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(slug) && slug.length <= 63;
}
