export type SignalSeverity = "high" | "medium" | "low";
export type SignalStatus = "resolving" | "resolved" | "monitoring";
export type UserStatus = "active" | "idle" | "at-risk";
export type ActivityType = "resolution" | "prediction" | "optimization" | "action";
export type BehaviorEventType = "hesitation" | "repetition" | "reversal" | "delay" | "success";
export type ProviderAuthMode = "api-key" | "oauth" | "webhook";
export type PlaybookApprovalPolicy = "autonomous" | "manager-approval" | "admin-approval";
export type ApprovalRequestStatus = "pending" | "approved" | "rejected";
export type BackgroundJobStatus = "idle" | "running" | "completed" | "failed";

export type UserRole = "admin" | "operator" | "viewer";

export interface AuthUser {
    id: string;
    name: string;
    email: string;
    role: UserRole;
}

export interface AccountRecord extends AuthUser {
    passwordHash: string;
    createdAt: string;
}

export interface SessionRecord {
    tokenHash: string;
    userId: string;
    expiresAt: string;
    createdAt: string;
}

export interface AuditLogRecord {
    id: string;
    actor: string;
    action: string;
    target: string;
    detail: string;
    createdAt: string;
}

export interface IdempotencyRecord {
    key: string;
    scope: string;
    response: string;
    createdAt: string;
}

export interface BackgroundJobRecord {
    id: string;
    name: string;
    status: BackgroundJobStatus;
    lastStartedAt?: string;
    lastRunAt?: string;
    nextRunAt: string;
    runCount: number;
    retryCount: number;
    lockedAt?: string;
    lockedBy?: string;
    lastError: string;
}

export interface ReportSnapshotRecord {
    id: string;
    reportType: "operations";
    createdAt: string;
    payload: string;
}

export interface ProviderConfigRecord {
    id: string;
    targetType: "integration" | "connector";
    targetId: string;
    authMode: ProviderAuthMode;
    config: Record<string, string>;
    configuredAt: string;
    updatedAt: string;
}

export interface ApprovalRequest {
    id: string;
    playbookId: string;
    playbookName: string;
    status: ApprovalRequestStatus;
    requestedBy: string;
    assignedTo: string;
    escalationTarget: string;
    requestedAt: string;
    dueAt: string;
    escalatesAt: string;
    escalated: boolean;
    lastReminderAt?: string;
    reminderCount: number;
    reviewedBy?: string;
    reviewedAt?: string;
    decisionNote: string;
}

export interface Signal {
    id: string;
    type: "Hesitation" | "Repetition" | "Reversal" | "Delay";
    userId: string;
    location: string;
    severity: SignalSeverity;
    status: SignalStatus;
    time: string;
    confidence: number;
    impact: number;
    recommendation: string;
    customerPain: string;
    nextBestAction: string;
}

export interface WorkspaceUser {
    id: string;
    name: string;
    email: string;
    status: UserStatus;
    satisfaction: number;
    issues: number;
    lastSeen: string;
    segment: string;
    monthlyRevenue: number;
    lifecycleStage: "Onboarding" | "Expansion" | "Renewal";
}

export interface GeneralSettings {
    firstName: string;
    lastName: string;
    email: string;
    company: string;
    workspaceName: string;
    timezone: string;
}

export interface AiSettings {
    autonomousResolution: boolean;
    predictiveAnalysis: boolean;
    realtimeMonitoring: boolean;
    sensitivity: number;
}

export interface NotificationSettings {
    issuePredictions: boolean;
    resolutionUpdates: boolean;
    satisfactionAlerts: boolean;
    weeklyReports: boolean;
}

export interface WorkspaceSettings {
    general: GeneralSettings;
    ai: AiSettings;
    notifications: NotificationSettings;
    team: string[];
}

export interface AgentInsight {
    headline: string;
    summary: string;
    businessImpact: string;
}

export interface Activity {
    id: string;
    type: ActivityType;
    message: string;
    user: string;
    time: string;
    createdAt: string;
}

export interface NotificationItem {
    id: string;
    title: string;
    body: string;
    severity: "info" | "warning" | "critical";
    read: boolean;
    createdAt: string;
}

export interface IntegrationConfig {
    id: string;
    name: string;
    provider: "stripe" | "segment" | "posthog" | "hubspot" | "intercom" | "zendesk";
    category: "billing" | "analytics" | "crm" | "support";
    authMode: ProviderAuthMode;
    configured: boolean;
    configuredAt: string;
    status: "connected" | "disconnected" | "degraded";
    lastSync: string;
    description: string;
    webhookEnabled: boolean;
}

export interface PlaybookStep {
    id: string;
    type: "notify" | "message" | "credit" | "assign" | "webhook";
    target: string;
    config: string;
}

export interface Playbook {
    id: string;
    name: string;
    trigger: string;
    enabled: boolean;
    riskLevel: "low" | "medium" | "high";
    approvalPolicy: PlaybookApprovalPolicy;
    successMetric: string;
    lastRun: string;
    steps: PlaybookStep[];
}

export interface ActionConnector {
    id: string;
    name: string;
    provider: "slack" | "email" | "webhook" | "crm";
    authMode: ProviderAuthMode;
    configured: boolean;
    configuredAt: string;
    status: "ready" | "requires-config";
    description: string;
    lastExecuted: string;
    lastDeliveryStatus: "idle" | "pending" | "delivered" | "failed";
    lastDeliveryCheckAt?: string;
    lastExternalId?: string;
}

export interface DailyMetric {
    name: string;
    predicted: number;
    resolutions: number;
    autonomousActions: number;
    satisfactionRate: number;
}

export interface BehaviorEvent {
    userId: string;
    location: string;
    type: BehaviorEventType;
    intensity: number;
    metadata?: Record<string, string | number | boolean>;
}

export interface WorkspaceState {
    users: WorkspaceUser[];
    signals: Signal[];
    settings: WorkspaceSettings;
    activities: Activity[];
    notifications: NotificationItem[];
    integrations: IntegrationConfig[];
    playbooks: Playbook[];
    approvals: ApprovalRequest[];
    connectors: ActionConnector[];
    dailyMetrics: DailyMetric[];
    agentInsight: AgentInsight;
    updatedAt: string;
}

export interface RominoDatabase {
    accounts: AccountRecord[];
    sessions: SessionRecord[];
    workspace: WorkspaceState;
    auditLogs: AuditLogRecord[];
    idempotencyKeys: IdempotencyRecord[];
    providerConfigs: ProviderConfigRecord[];
    backgroundJobs: BackgroundJobRecord[];
    reportSnapshots: ReportSnapshotRecord[];
}

export interface WorkspaceMetrics {
    resolvedSignals: number;
    resolvingSignals: number;
    monitoredUsers: number;
    satisfactionRate: number;
    averageResponseTime: number;
    atRiskUsers: number;
    totalRevenue: number;
    unreadNotifications: number;
}

const defaultUsers: WorkspaceUser[] = [
    { id: "user_8429", name: "Alex Johnson", email: "alex@example.com", status: "active", satisfaction: 96, issues: 2, lastSeen: "2 min ago", segment: "Enterprise", monthlyRevenue: 4200, lifecycleStage: "Renewal" },
    { id: "user_7821", name: "Sarah Chen", email: "sarah@example.com", status: "active", satisfaction: 94, issues: 1, lastSeen: "5 min ago", segment: "Growth", monthlyRevenue: 2800, lifecycleStage: "Expansion" },
    { id: "user_9234", name: "Michael Brown", email: "michael@example.com", status: "active", satisfaction: 98, issues: 0, lastSeen: "8 min ago", segment: "Enterprise", monthlyRevenue: 5300, lifecycleStage: "Renewal" },
    { id: "user_6543", name: "Emma Davis", email: "emma@example.com", status: "idle", satisfaction: 92, issues: 3, lastSeen: "12 min ago", segment: "Mid-Market", monthlyRevenue: 1900, lifecycleStage: "Onboarding" },
    { id: "user_5432", name: "James Wilson", email: "james@example.com", status: "active", satisfaction: 95, issues: 1, lastSeen: "15 min ago", segment: "Growth", monthlyRevenue: 2400, lifecycleStage: "Expansion" },
    { id: "user_4321", name: "Olivia Martinez", email: "olivia@example.com", status: "active", satisfaction: 97, issues: 0, lastSeen: "18 min ago", segment: "Enterprise", monthlyRevenue: 6100, lifecycleStage: "Renewal" },
    { id: "user_3210", name: "William Taylor", email: "william@example.com", status: "at-risk", satisfaction: 89, issues: 4, lastSeen: "22 min ago", segment: "Growth", monthlyRevenue: 1600, lifecycleStage: "Renewal" },
    { id: "user_2109", name: "Sophia Anderson", email: "sophia@example.com", status: "active", satisfaction: 93, issues: 2, lastSeen: "25 min ago", segment: "Mid-Market", monthlyRevenue: 2100, lifecycleStage: "Onboarding" },
];

const defaultSignals: Signal[] = [
    { id: "SIG-001", type: "Hesitation", userId: "user_8429", location: "Checkout Flow", severity: "high", status: "resolving", time: "2 min ago", confidence: 91, impact: 84, recommendation: "Offer one-click checkout and apply a retention credit.", customerPain: "Checkout friction is risking conversion in a high-value renewal account.", nextBestAction: "Deploy a rescue banner with a one-click payment option." },
    { id: "SIG-002", type: "Repetition", userId: "user_7821", location: "Settings Page", severity: "medium", status: "resolved", time: "5 min ago", confidence: 78, impact: 51, recommendation: "Surface inline guidance and skip redundant validation.", customerPain: "Repeated retries suggest confusion and higher onboarding support demand.", nextBestAction: "Promote contextual help and retain previous form values." },
    { id: "SIG-003", type: "Reversal", userId: "user_9234", location: "Payment Form", severity: "high", status: "resolved", time: "8 min ago", confidence: 88, impact: 77, recommendation: "Autofill prior billing details and save cart state.", customerPain: "Billing hesitation threatens expansion revenue.", nextBestAction: "Pre-fill prior payment rails and offer assisted checkout." },
    { id: "SIG-004", type: "Delay", userId: "user_6543", location: "Dashboard", severity: "low", status: "monitoring", time: "12 min ago", confidence: 63, impact: 34, recommendation: "Preload the next panel and simplify the metrics view.", customerPain: "New users are slowing down during activation.", nextBestAction: "Trim dashboard payload and prioritize onboarding milestones." },
    { id: "SIG-005", type: "Hesitation", userId: "user_5432", location: "Profile Edit", severity: "medium", status: "resolved", time: "15 min ago", confidence: 74, impact: 48, recommendation: "Persist drafts and clarify required fields.", customerPain: "Account admins are abandoning edits after minor friction.", nextBestAction: "Autosave draft updates and reduce required fields." },
    { id: "SIG-006", type: "Repetition", userId: "user_4321", location: "Search Bar", severity: "low", status: "resolved", time: "18 min ago", confidence: 58, impact: 22, recommendation: "Promote saved searches in the command bar.", customerPain: "Small repetition patterns create avoidable support questions.", nextBestAction: "Surface saved searches and likely intents in the search UI." },
    { id: "SIG-007", type: "Reversal", userId: "user_3210", location: "Cart Page", severity: "high", status: "resolving", time: "22 min ago", confidence: 93, impact: 89, recommendation: "Trigger a checkout rescue flow and alert success.", customerPain: "A renewal-stage customer is repeatedly backing out of purchase.", nextBestAction: "Launch a concierge checkout flow and notify customer success." },
    { id: "SIG-008", type: "Delay", userId: "user_2109", location: "Login Flow", severity: "medium", status: "monitoring", time: "25 min ago", confidence: 69, impact: 45, recommendation: "Relax MFA retry friction for trusted devices.", customerPain: "Authentication lag is slowing new team adoption.", nextBestAction: "Reduce friction on trusted devices and add recovery hints." },
];

const defaultSettings: WorkspaceSettings = {
    general: {
        firstName: "Romino",
        lastName: "Founder",
        email: "founder@romino.ai",
        company: "Romino",
        workspaceName: "Romino HQ",
        timezone: "UTC-8 (Pacific Time)",
    },
    ai: {
        autonomousResolution: true,
        predictiveAnalysis: true,
        realtimeMonitoring: true,
        sensitivity: 7,
    },
    notifications: {
        issuePredictions: true,
        resolutionUpdates: true,
        satisfactionAlerts: true,
        weeklyReports: true,
    },
    team: ["john@example.com", "sarah@example.com", "mike@example.com"],
};

const defaultActivities: Activity[] = [
    { id: "ACT-001", type: "resolution", message: "Auto-resolved hesitation in checkout flow", user: "Alex Johnson", time: "2 minutes ago", createdAt: "2026-02-28T12:58:00.000Z" },
    { id: "ACT-002", type: "prediction", message: "Predicted churn risk on a renewal account", user: "William Taylor", time: "5 minutes ago", createdAt: "2026-02-28T12:55:00.000Z" },
    { id: "ACT-003", type: "action", message: "AI agent launched a recovery workflow for a checkout reversal", user: "William Taylor", time: "8 minutes ago", createdAt: "2026-02-28T12:52:00.000Z" },
    { id: "ACT-004", type: "optimization", message: "Satisfaction rate increased after streamlining onboarding", user: "System", time: "12 minutes ago", createdAt: "2026-02-28T12:48:00.000Z" },
];

const defaultNotifications: NotificationItem[] = [
    { id: "NOTIF-001", title: "Critical churn risk detected", body: "William Taylor has 4 open issues and a 93% confidence reversal signal.", severity: "critical", read: false, createdAt: "2026-02-28T12:57:00.000Z" },
    { id: "NOTIF-002", title: "AI agent intervention completed", body: "Checkout hesitation for Alex Johnson was auto-resolved with a guided rescue flow.", severity: "info", read: false, createdAt: "2026-02-28T12:54:00.000Z" },
    { id: "NOTIF-003", title: "Satisfaction warning", body: "Onboarding accounts are trending below target response time.", severity: "warning", read: true, createdAt: "2026-02-28T12:43:00.000Z" },
];

const defaultDailyMetrics: DailyMetric[] = [
    { name: "Mon", predicted: 28, resolutions: 24, autonomousActions: 17, satisfactionRate: 91.2 },
    { name: "Tue", predicted: 34, resolutions: 29, autonomousActions: 21, satisfactionRate: 92.1 },
    { name: "Wed", predicted: 30, resolutions: 27, autonomousActions: 18, satisfactionRate: 92.7 },
    { name: "Thu", predicted: 42, resolutions: 35, autonomousActions: 26, satisfactionRate: 93.1 },
    { name: "Fri", predicted: 45, resolutions: 39, autonomousActions: 31, satisfactionRate: 93.8 },
    { name: "Sat", predicted: 25, resolutions: 21, autonomousActions: 14, satisfactionRate: 94.0 },
    { name: "Sun", predicted: 38, resolutions: 32, autonomousActions: 24, satisfactionRate: 94.4 },
];

const defaultIntegrations: IntegrationConfig[] = [
    { id: "INT-001", name: "Stripe Revenue Events", provider: "stripe", category: "billing", authMode: "api-key", configured: true, configuredAt: "2026-02-28T11:20:00.000Z", status: "connected", lastSync: "4 min ago", description: "Feeds contract value, failed charges, and renewal risk into Romino.", webhookEnabled: true },
    { id: "INT-002", name: "Segment Product Events", provider: "segment", category: "analytics", authMode: "webhook", configured: true, configuredAt: "2026-02-28T11:26:00.000Z", status: "connected", lastSync: "1 min ago", description: "Streams customer behavior events into the signal engine.", webhookEnabled: true },
    { id: "INT-003", name: "HubSpot Accounts", provider: "hubspot", category: "crm", authMode: "oauth", configured: true, configuredAt: "2026-02-28T10:10:00.000Z", status: "degraded", lastSync: "2 hrs ago", description: "Syncs account owner, lifecycle stage, and commercial context.", webhookEnabled: false },
    { id: "INT-004", name: "Zendesk Escalations", provider: "zendesk", category: "support", authMode: "oauth", configured: false, configuredAt: "", status: "disconnected", lastSync: "never", description: "Lets Romino open escalation tickets only when autonomous recovery is not safe.", webhookEnabled: false },
];

const defaultPlaybooks: Playbook[] = [
    {
        id: "PB-001",
        name: "Checkout Rescue",
        trigger: "High-confidence hesitation in checkout for renewal or expansion accounts",
        enabled: true,
        riskLevel: "medium",
        approvalPolicy: "manager-approval",
        successMetric: "Recovered checkout completion",
        lastRun: "8 min ago",
        steps: [
            { id: "PBS-001", type: "message", target: "in_app", config: "Show guided rescue banner with one-click resume." },
            { id: "PBS-002", type: "notify", target: "slack", config: "Alert customer-success owner when value at risk exceeds threshold." },
        ],
    },
    {
        id: "PB-002",
        name: "Renewal Risk Escalation",
        trigger: "High-severity reversal pattern on renewal-stage accounts",
        enabled: true,
        riskLevel: "high",
        approvalPolicy: "admin-approval",
        successMetric: "Churn prevented",
        lastRun: "22 min ago",
        steps: [
            { id: "PBS-003", type: "assign", target: "csm", config: "Assign the account to the owning CSM." },
            { id: "PBS-004", type: "webhook", target: "crm", config: "Push an urgent risk update into the CRM." },
        ],
    },
    {
        id: "PB-003",
        name: "Onboarding Friction Relief",
        trigger: "Repeated delay events in onboarding flows",
        enabled: false,
        riskLevel: "low",
        approvalPolicy: "autonomous",
        successMetric: "Time-to-value reduced",
        lastRun: "never",
        steps: [
            { id: "PBS-005", type: "message", target: "email", config: "Send onboarding rescue tips." },
        ],
    },
];

const defaultConnectors: ActionConnector[] = [
    { id: "CON-001", name: "Slack Escalation Bot", provider: "slack", authMode: "webhook", configured: true, configuredAt: "2026-02-28T11:15:00.000Z", status: "ready", description: "Posts escalation summaries into the customer-success channel.", lastExecuted: "12 min ago", lastDeliveryStatus: "delivered", lastDeliveryCheckAt: "2026-02-28T12:48:00.000Z", lastExternalId: "slack-evt-001" },
    { id: "CON-002", name: "Transactional Email", provider: "email", authMode: "api-key", configured: true, configuredAt: "2026-02-28T11:18:00.000Z", status: "ready", description: "Sends customer recovery emails and operator alerts.", lastExecuted: "5 min ago", lastDeliveryStatus: "pending", lastDeliveryCheckAt: "2026-02-28T12:55:00.000Z", lastExternalId: "" },
    { id: "CON-003", name: "Outbound Webhooks", provider: "webhook", authMode: "webhook", configured: true, configuredAt: "2026-02-28T11:22:00.000Z", status: "ready", description: "Triggers external recovery workflows and internal automation.", lastExecuted: "8 min ago", lastDeliveryStatus: "pending", lastDeliveryCheckAt: "2026-02-28T12:52:00.000Z", lastExternalId: "" },
    { id: "CON-004", name: "CRM Task Sync", provider: "crm", authMode: "oauth", configured: false, configuredAt: "", status: "requires-config", description: "Creates follow-up tasks and updates commercial records.", lastExecuted: "never", lastDeliveryStatus: "idle", lastDeliveryCheckAt: "", lastExternalId: "" },
];

const defaultApprovals: ApprovalRequest[] = [
    {
        id: "APR-001",
        playbookId: "PB-002",
        playbookName: "Renewal Risk Escalation",
        status: "pending",
        requestedBy: "romino.ai",
        assignedTo: "founder@romino.ai",
        escalationTarget: "founder@romino.ai",
        requestedAt: "2026-02-28T12:51:00.000Z",
        dueAt: "2026-02-28T13:06:00.000Z",
        escalatesAt: "2026-02-28T13:16:00.000Z",
        escalated: false,
        reminderCount: 0,
        decisionNote: "High-risk workflow requires admin approval before CRM escalation.",
    },
];

const defaultAgentInsight: AgentInsight = {
    headline: "Autonomous recovery should prioritize revenue at risk, not raw ticket volume.",
    summary: "Romino should focus on signals with high churn probability, high confidence, and meaningful contract value. That is where autonomous action compounds retention and lowers support cost at the same time.",
    businessImpact: "The current queue contains one high-risk renewal account worth $1.6k MRR and two expansion accounts showing early friction. Resolving those flows first protects near-term revenue and gives success teams fewer escalations.",
};

export function getDefaultWorkspaceState(): WorkspaceState {
    return structuredClone({
        users: defaultUsers,
        signals: defaultSignals,
        settings: defaultSettings,
        activities: defaultActivities,
        notifications: defaultNotifications,
        integrations: defaultIntegrations,
        playbooks: defaultPlaybooks,
        approvals: defaultApprovals,
        connectors: defaultConnectors,
        dailyMetrics: defaultDailyMetrics,
        agentInsight: defaultAgentInsight,
        updatedAt: new Date().toISOString(),
    });
}

export function findUserById(users: WorkspaceUser[], userId: string) {
    return users.find((user) => user.id === userId);
}

export function normalizeName(name: string) {
    return name.trim().replace(/\s+/g, " ");
}

export function createAccountId() {
    return `user_${Math.random().toString(36).slice(2, 8)}`;
}

export function deriveWorkspaceMetrics(state: WorkspaceState): WorkspaceMetrics {
    const resolvedSignals = state.signals.filter((signal) => signal.status === "resolved").length;
    const resolvingSignals = state.signals.filter((signal) => signal.status === "resolving").length;
    const monitoredUsers = state.users.length;
    const satisfactionRate =
        state.users.reduce((total, user) => total + user.satisfaction, 0) / Math.max(state.users.length, 1);
    const averageResponseTime = Math.max(1.2, 4.8 - state.settings.ai.sensitivity * 0.25);
    const atRiskUsers = state.users.filter((user) => user.status === "at-risk").length;
    const totalRevenue = state.users.reduce((total, user) => total + user.monthlyRevenue, 0);
    const unreadNotifications = state.notifications.filter((item) => !item.read).length;

    return {
        resolvedSignals,
        resolvingSignals,
        monitoredUsers,
        satisfactionRate: Number(satisfactionRate.toFixed(1)),
        averageResponseTime: Number(averageResponseTime.toFixed(1)),
        atRiskUsers,
        totalRevenue,
        unreadNotifications,
    };
}

export function buildIssueBreakdown(state: WorkspaceState) {
    const buckets = new Map<string, { type: string; count: number; resolved: number; status: "resolved" | "active" | "pending" }>();

    state.signals.forEach((signal) => {
        const current = buckets.get(signal.type) ?? {
            type: signal.type,
            count: 0,
            resolved: 0,
            status: "pending" as const,
        };

        current.count += 1;

        if (signal.status === "resolved") {
            current.resolved += 1;
        }

        if (signal.status === "resolving") {
            current.status = "active";
        } else if (current.status !== "active" && signal.status === "resolved") {
            current.status = "resolved";
        }

        buckets.set(signal.type, current);
    });

    return Array.from(buckets.values());
}

export function rankSignals(state: WorkspaceState) {
    return [...state.signals].sort((left, right) => {
        const leftWeight = left.impact + left.confidence + (left.severity === "high" ? 25 : left.severity === "medium" ? 10 : 0);
        const rightWeight = right.impact + right.confidence + (right.severity === "high" ? 25 : right.severity === "medium" ? 10 : 0);
        return rightWeight - leftWeight;
    });
}

export function buildAutonomousOpportunitySummary(state: WorkspaceState) {
    const topSignals = rankSignals(state).filter((signal) => signal.status !== "resolved").slice(0, 3);

    return topSignals.map((signal) => {
        const user = findUserById(state.users, signal.userId);
        return {
            signalId: signal.id,
            title: `${signal.type} in ${signal.location}`,
            customer: user?.name ?? signal.userId,
            priority:
                signal.severity === "high"
                    ? "Critical"
                    : signal.severity === "medium"
                    ? "High"
                    : "Medium",
            nextBestAction: signal.nextBestAction,
        };
    });
}

export function createDefaultDatabase(defaultPasswordHash: string): RominoDatabase {
    const now = new Date().toISOString();
    return {
        accounts: [
            {
                id: "user_founder",
                name: "Romino Founder",
                email: "founder@romino.ai",
                role: "admin",
                passwordHash: defaultPasswordHash,
                createdAt: new Date().toISOString(),
            },
        ],
        sessions: [],
        workspace: getDefaultWorkspaceState(),
        auditLogs: [],
        idempotencyKeys: [],
        providerConfigs: [],
        backgroundJobs: [
            {
                id: "JOB-OPS-SWEEP",
                name: "operations.sweep",
                status: "idle",
                lastStartedAt: undefined,
                nextRunAt: new Date(Date.now() + 15 * 60 * 1000).toISOString(),
                runCount: 0,
                retryCount: 0,
                lockedAt: undefined,
                lockedBy: undefined,
                lastError: "",
            },
            {
                id: "JOB-CONN-RECON",
                name: "connector.reconcile",
                status: "idle",
                lastStartedAt: undefined,
                nextRunAt: new Date(Date.now() + 10 * 60 * 1000).toISOString(),
                runCount: 0,
                retryCount: 0,
                lockedAt: undefined,
                lockedBy: undefined,
                lastError: "",
            },
        ],
        reportSnapshots: [
            {
                id: "RPT-OPS-INITIAL",
                reportType: "operations",
                createdAt: now,
                payload: JSON.stringify({
                    generatedAt: now,
                    source: "bootstrap",
                }),
            },
        ],
    };
}
