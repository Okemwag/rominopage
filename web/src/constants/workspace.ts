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
};

/** Main navigation, in the order of spec §55.4. */
export const WORKSPACE_MODULES: WorkspaceModule[] = [
    { slug: "dashboard", label: "Dashboard", icon: LayoutDashboard, phase: 1, spec: "§26.1", summary: "Executive overview of leads, pipeline, revenue and response times.", status: "available" },
    { slug: "inbox", label: "Inbox", icon: Inbox, phase: 3, spec: "§12", summary: "Shared inbox for WhatsApp, Messenger, Instagram, email and SMS.", status: "planned" },
    { slug: "contacts", label: "Contacts", icon: Users, phase: 1, spec: "§8", summary: "People you sell to, with identities, consent and full history.", status: "available" },
    { slug: "companies", label: "Companies", icon: Building2, phase: 1, spec: "§9", summary: "Businesses, their decision-makers and company-level revenue.", status: "available" },
    { slug: "leads", label: "Leads", icon: Briefcase, phase: 1, spec: "§10", summary: "Every enquiry from every source, qualified and assigned.", status: "available" },
    { slug: "deals", label: "Deals", icon: KanbanSquare, phase: 1, spec: "§11", summary: "Pipelines, stages, forecasts and win/loss analysis.", status: "available" },
    { slug: "tasks", label: "Tasks", icon: CheckSquare, phase: 1, spec: "§19", summary: "Follow-ups, calls and reminders with due dates.", status: "available" },
    { slug: "calendar", label: "Calendar", icon: CalendarDays, phase: 1, spec: "§19.4", summary: "Appointments, team calendars and booking links.", status: "available" },
    { slug: "automations", label: "Automations", icon: Workflow, phase: 4, spec: "§20", summary: "No-code workflows with durable delays and history.", status: "planned" },
    { slug: "campaigns", label: "Campaigns", icon: Megaphone, phase: 6, spec: "§25", summary: "Segments and consent-checked broadcast campaigns.", status: "planned" },
    { slug: "products", label: "Products", icon: Package, phase: 5, spec: "§22", summary: "Product and service catalogue with price lists.", status: "planned" },
    { slug: "quotations", label: "Quotations", icon: FileText, phase: 5, spec: "§23", summary: "Branded quotations with approval and acceptance.", status: "planned" },
    { slug: "invoices", label: "Invoices", icon: FileSpreadsheet, phase: 6, spec: "§24", summary: "Invoices, credit notes and outstanding balances.", status: "planned" },
    { slug: "payments", label: "Payments", icon: CreditCard, phase: 6, spec: "§24, §53", summary: "M-Pesa and card payments with reconciliation.", status: "planned" },
    { slug: "reports", label: "Reports", icon: BarChart3, phase: 4, spec: "§26", summary: "Sales, marketing, communication and team performance.", status: "planned" },
    { slug: "integrations", label: "Integrations", icon: Plug, phase: 2, spec: "§13–17", summary: "Connect WhatsApp, Meta, email, SMS and payments.", status: "planned" },
    { slug: "settings", label: "Settings", icon: Settings, phase: 1, spec: "§7.3", summary: "Organisation, members, roles, teams, pipelines, imports and security.", status: "available" },
];

export function findModule(slug: string): WorkspaceModule | undefined {
    return WORKSPACE_MODULES.find((m) => m.slug === slug);
}

/** Organization slugs: lowercase letters, digits and single hyphens. */
export function isValidOrganizationSlug(slug: string): boolean {
    return /^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(slug) && slug.length <= 63;
}
