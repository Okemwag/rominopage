import "server-only";

import {
    AccountRecord,
    AuditLogRecord,
    IdempotencyRecord,
    RominoDatabase,
    WorkspaceState,
    createDefaultDatabase,
} from "@/lib/romino-state";
import { DatabaseAdapter } from "@/server/core/contracts";

type PgRow = Record<string, unknown>;

type PgClient = {
    connect: () => Promise<void>;
    end: () => Promise<void>;
    query: (sql: string, params?: unknown[]) => Promise<{ rows: PgRow[] }>;
};

type PgClientCtor = new (config: {
    connectionString: string;
    ssl?: { rejectUnauthorized: boolean };
}) => PgClient;

function loadPgClient(): PgClientCtor {
    try {
        const runtimeRequire = eval("require") as NodeJS.Require;
        return runtimeRequire("pg").Client as PgClientCtor;
    } catch {
        throw new Error(
            "Postgres adapter selected but the `pg` package is not installed. Add `pg` to dependencies before using DATABASE_PROVIDER=postgres.",
        );
    }
}

function asString(value: unknown, fallback = "") {
    return typeof value === "string" ? value : fallback;
}

function asNumber(value: unknown, fallback = 0) {
    return typeof value === "number"
        ? value
        : typeof value === "string"
        ? Number(value)
        : fallback;
}

function asBoolean(value: unknown, fallback = false) {
    return typeof value === "boolean" ? value : fallback;
}

function parseJson<T>(value: unknown, fallback: T): T {
    if (!value) {
        return fallback;
    }

    if (typeof value === "string") {
        try {
            return JSON.parse(value) as T;
        } catch {
            return fallback;
        }
    }

    return value as T;
}

function escapeLiteral(value: string) {
    return value.replace(/'/g, "''");
}

export class PostgresDatabaseAdapter implements DatabaseAdapter {
    constructor(
        private readonly connectionString: string,
        private readonly defaultPasswordHash: string,
    ) {}

    private async withClient<T>(handler: (client: PgClient) => Promise<T>) {
        const Client = loadPgClient();
        const client = new Client({
            connectionString: this.connectionString,
            ssl: process.env.NODE_ENV === "production" ? { rejectUnauthorized: false } : undefined,
        });

        await client.connect();
        try {
            return await handler(client);
        } finally {
            await client.end();
        }
    }

    private async ensureSchema(client: PgClient) {
        await client.query(`
            create table if not exists accounts (
                id text primary key,
                name text not null,
                email text not null unique,
                role text not null,
                password_hash text not null,
                created_at timestamptz not null default now()
            );

            create table if not exists sessions (
                token_hash text primary key,
                user_id text not null references accounts(id) on delete cascade,
                created_at timestamptz not null default now(),
                expires_at timestamptz not null
            );

            create table if not exists workspace_settings (
                id boolean primary key default true,
                first_name text not null,
                last_name text not null,
                email text not null,
                company text not null,
                workspace_name text not null,
                timezone text not null,
                autonomous_resolution boolean not null,
                predictive_analysis boolean not null,
                realtime_monitoring boolean not null,
                sensitivity integer not null,
                issue_predictions boolean not null,
                resolution_updates boolean not null,
                satisfaction_alerts boolean not null,
                weekly_reports boolean not null,
                updated_at timestamptz not null default now(),
                constraint workspace_settings_singleton check (id = true)
            );

            create table if not exists team_members (
                email text primary key,
                created_at timestamptz not null default now()
            );

            create table if not exists workspace_users (
                id text primary key,
                name text not null,
                email text not null unique,
                status text not null,
                satisfaction integer not null,
                issues integer not null,
                last_seen text not null,
                segment text not null,
                monthly_revenue integer not null,
                lifecycle_stage text not null
            );

            create table if not exists signals (
                id text primary key,
                user_id text not null references workspace_users(id) on delete cascade,
                type text not null,
                location text not null,
                severity text not null,
                status text not null,
                relative_time text not null,
                confidence integer not null,
                impact integer not null,
                recommendation text not null,
                customer_pain text not null,
                next_best_action text not null,
                created_at timestamptz not null default now(),
                updated_at timestamptz not null default now()
            );

            create table if not exists activities (
                id text primary key,
                type text not null,
                message text not null,
                actor text not null,
                relative_time text not null,
                created_at timestamptz not null default now()
            );

            create table if not exists notifications (
                id text primary key,
                title text not null,
                body text not null,
                severity text not null,
                is_read boolean not null default false,
                created_at timestamptz not null default now()
            );

            create table if not exists integrations (
                id text primary key,
                name text not null,
                provider text not null,
                category text not null,
                auth_mode text not null,
                configured boolean not null,
                configured_at timestamptz,
                status text not null,
                last_sync text not null,
                description text not null,
                webhook_enabled boolean not null
            );

            create table if not exists playbooks (
                id text primary key,
                name text not null,
                trigger text not null,
                enabled boolean not null,
                risk_level text not null,
                approval_policy text not null,
                success_metric text not null,
                last_run text not null
            );

            create table if not exists playbook_steps (
                id text primary key,
                playbook_id text not null references playbooks(id) on delete cascade,
                type text not null,
                target text not null,
                config text not null
            );

            create table if not exists connectors (
                id text primary key,
                name text not null,
                provider text not null,
                auth_mode text not null,
                configured boolean not null,
                configured_at timestamptz,
                status text not null,
                description text not null,
                last_executed text not null,
                last_delivery_status text not null default 'idle',
                last_delivery_check_at timestamptz,
                last_external_id text
            );

            create table if not exists approval_requests (
                id text primary key,
                playbook_id text not null,
                playbook_name text not null,
                status text not null,
                requested_by text not null,
                assigned_to text not null,
                escalation_target text not null,
                requested_at timestamptz not null,
                due_at timestamptz not null,
                escalates_at timestamptz not null,
                escalated boolean not null default false,
                last_reminder_at timestamptz,
                reminder_count integer not null default 0,
                reviewed_by text,
                reviewed_at timestamptz,
                decision_note text not null
            );

            create table if not exists provider_configs (
                id text primary key,
                target_type text not null,
                target_id text not null,
                auth_mode text not null,
                config jsonb not null,
                configured_at timestamptz not null,
                updated_at timestamptz not null
            );

            create table if not exists background_jobs (
                id text primary key,
                name text not null,
                status text not null,
                last_started_at timestamptz,
                last_run_at timestamptz,
                next_run_at timestamptz not null,
                run_count integer not null default 0,
                retry_count integer not null default 0,
                locked_at timestamptz,
                locked_by text,
                last_error text not null default ''
            );

            create table if not exists report_snapshots (
                id text primary key,
                report_type text not null,
                created_at timestamptz not null,
                payload jsonb not null
            );

            create table if not exists daily_metrics (
                name text primary key,
                predicted integer not null,
                resolutions integer not null,
                autonomous_actions integer not null,
                satisfaction_rate numeric(5,2) not null
            );

            create table if not exists agent_insight (
                id boolean primary key default true,
                headline text not null,
                summary text not null,
                business_impact text not null,
                updated_at timestamptz not null default now(),
                constraint agent_insight_singleton check (id = true)
            );

            create table if not exists audit_logs (
                id text primary key,
                actor text not null,
                action text not null,
                target text not null,
                detail text not null,
                created_at timestamptz not null default now()
            );

            create table if not exists idempotency_keys (
                key text not null,
                scope text not null,
                response jsonb not null,
                created_at timestamptz not null default now(),
                primary key (scope, key)
            );
        `);

        await client.query(`
            alter table integrations add column if not exists auth_mode text;
            alter table integrations add column if not exists configured boolean default false;
            alter table integrations add column if not exists configured_at timestamptz;
            alter table playbooks add column if not exists approval_policy text;
            alter table connectors add column if not exists auth_mode text;
            alter table connectors add column if not exists configured boolean default false;
            alter table connectors add column if not exists configured_at timestamptz;
            alter table connectors add column if not exists last_delivery_status text default 'idle';
            alter table connectors add column if not exists last_delivery_check_at timestamptz;
            alter table connectors add column if not exists last_external_id text;
            alter table approval_requests add column if not exists assigned_to text default '';
            alter table approval_requests add column if not exists escalation_target text default '';
            alter table approval_requests add column if not exists due_at timestamptz;
            alter table approval_requests add column if not exists escalates_at timestamptz;
            alter table approval_requests add column if not exists escalated boolean default false;
            alter table approval_requests add column if not exists last_reminder_at timestamptz;
            alter table approval_requests add column if not exists reminder_count integer default 0;
            alter table background_jobs add column if not exists last_started_at timestamptz;
            alter table background_jobs add column if not exists retry_count integer default 0;
            alter table background_jobs add column if not exists locked_at timestamptz;
            alter table background_jobs add column if not exists locked_by text;
        `);

        const existing = await client.query("select id from accounts limit 1");
        if (existing.rows.length === 0) {
            const database = createDefaultDatabase(this.defaultPasswordHash);
            await this.writeDatabaseState(client, database);
        }
    }

    private async readWorkspaceState(client: PgClient): Promise<WorkspaceState> {
        const settingsRow = (
            await client.query("select * from workspace_settings where id = true")
        ).rows[0];
        const teamRows = (await client.query("select * from team_members order by created_at asc")).rows;
        const userRows = (await client.query("select * from workspace_users order by id asc")).rows;
        const signalRows = (await client.query("select * from signals order by created_at desc")).rows;
        const activityRows = (await client.query("select * from activities order by created_at desc")).rows;
        const notificationRows = (await client.query("select * from notifications order by created_at desc")).rows;
        const integrationRows = (await client.query("select * from integrations order by id asc")).rows;
        const playbookRows = (await client.query("select * from playbooks order by id asc")).rows;
        const playbookStepRows = (await client.query("select * from playbook_steps order by id asc")).rows;
        const connectorRows = (await client.query("select * from connectors order by id asc")).rows;
        const approvalRows = (await client.query("select * from approval_requests order by requested_at desc")).rows;
        const metricRows = (await client.query("select * from daily_metrics order by name asc")).rows;
        const insightRow = (await client.query("select * from agent_insight where id = true")).rows[0];

        return {
            users: userRows.map((row) => ({
                id: asString(row.id),
                name: asString(row.name),
                email: asString(row.email),
                status: asString(row.status, "active") as WorkspaceState["users"][number]["status"],
                satisfaction: asNumber(row.satisfaction),
                issues: asNumber(row.issues),
                lastSeen: asString(row.last_seen),
                segment: asString(row.segment),
                monthlyRevenue: asNumber(row.monthly_revenue),
                lifecycleStage: asString(
                    row.lifecycle_stage,
                    "Onboarding",
                ) as WorkspaceState["users"][number]["lifecycleStage"],
            })),
            signals: signalRows.map((row) => ({
                id: asString(row.id),
                userId: asString(row.user_id),
                type: asString(row.type, "Delay") as WorkspaceState["signals"][number]["type"],
                location: asString(row.location),
                severity: asString(
                    row.severity,
                    "low",
                ) as WorkspaceState["signals"][number]["severity"],
                status: asString(
                    row.status,
                    "monitoring",
                ) as WorkspaceState["signals"][number]["status"],
                time: asString(row.relative_time),
                confidence: asNumber(row.confidence),
                impact: asNumber(row.impact),
                recommendation: asString(row.recommendation),
                customerPain: asString(row.customer_pain),
                nextBestAction: asString(row.next_best_action),
            })),
            settings: {
                general: {
                    firstName: asString(settingsRow?.first_name, "Romino"),
                    lastName: asString(settingsRow?.last_name, "Founder"),
                    email: asString(settingsRow?.email, "founder@romino.ai"),
                    company: asString(settingsRow?.company, "Romino"),
                    workspaceName: asString(settingsRow?.workspace_name, "Romino HQ"),
                    timezone: asString(settingsRow?.timezone, "UTC-8 (Pacific Time)"),
                },
                ai: {
                    autonomousResolution: asBoolean(settingsRow?.autonomous_resolution, true),
                    predictiveAnalysis: asBoolean(settingsRow?.predictive_analysis, true),
                    realtimeMonitoring: asBoolean(settingsRow?.realtime_monitoring, true),
                    sensitivity: asNumber(settingsRow?.sensitivity, 7),
                },
                notifications: {
                    issuePredictions: asBoolean(settingsRow?.issue_predictions, true),
                    resolutionUpdates: asBoolean(settingsRow?.resolution_updates, true),
                    satisfactionAlerts: asBoolean(settingsRow?.satisfaction_alerts, true),
                    weeklyReports: asBoolean(settingsRow?.weekly_reports, true),
                },
                team: teamRows.map((row) => asString(row.email)),
            },
            activities: activityRows.map((row) => ({
                id: asString(row.id),
                type: asString(row.type, "action") as WorkspaceState["activities"][number]["type"],
                message: asString(row.message),
                user: asString(row.actor),
                time: asString(row.relative_time),
                createdAt: new Date(row.created_at as string).toISOString(),
            })),
            notifications: notificationRows.map((row) => ({
                id: asString(row.id),
                title: asString(row.title),
                body: asString(row.body),
                severity: asString(
                    row.severity,
                    "info",
                ) as WorkspaceState["notifications"][number]["severity"],
                read: asBoolean(row.is_read),
                createdAt: new Date(row.created_at as string).toISOString(),
            })),
            integrations: integrationRows.map((row) => ({
                id: asString(row.id),
                name: asString(row.name),
                provider: asString(row.provider, "segment") as WorkspaceState["integrations"][number]["provider"],
                category: asString(row.category, "analytics") as WorkspaceState["integrations"][number]["category"],
                authMode: asString(row.auth_mode, "api-key") as WorkspaceState["integrations"][number]["authMode"],
                configured: asBoolean(row.configured),
                configuredAt: row.configured_at ? new Date(row.configured_at as string).toISOString() : "",
                status: asString(row.status, "disconnected") as WorkspaceState["integrations"][number]["status"],
                lastSync: asString(row.last_sync),
                description: asString(row.description),
                webhookEnabled: asBoolean(row.webhook_enabled),
            })),
            playbooks: playbookRows.map((row) => ({
                id: asString(row.id),
                name: asString(row.name),
                trigger: asString(row.trigger),
                enabled: asBoolean(row.enabled),
                riskLevel: asString(row.risk_level, "low") as WorkspaceState["playbooks"][number]["riskLevel"],
                approvalPolicy: asString(
                    row.approval_policy,
                    "autonomous",
                ) as WorkspaceState["playbooks"][number]["approvalPolicy"],
                successMetric: asString(row.success_metric),
                lastRun: asString(row.last_run),
                steps: playbookStepRows
                    .filter((step) => asString(step.playbook_id) === asString(row.id))
                    .map((step) => ({
                        id: asString(step.id),
                        type: asString(step.type, "notify") as WorkspaceState["playbooks"][number]["steps"][number]["type"],
                        target: asString(step.target),
                        config: asString(step.config),
                    })),
            })),
            approvals: approvalRows.map((row) => ({
                id: asString(row.id),
                playbookId: asString(row.playbook_id),
                playbookName: asString(row.playbook_name),
                status: asString(row.status, "pending") as WorkspaceState["approvals"][number]["status"],
                requestedBy: asString(row.requested_by),
                assignedTo: asString(row.assigned_to),
                escalationTarget: asString(row.escalation_target),
                requestedAt: new Date(row.requested_at as string).toISOString(),
                dueAt: row.due_at ? new Date(row.due_at as string).toISOString() : new Date(row.requested_at as string).toISOString(),
                escalatesAt: row.escalates_at
                    ? new Date(row.escalates_at as string).toISOString()
                    : new Date(row.requested_at as string).toISOString(),
                escalated: asBoolean(row.escalated),
                lastReminderAt: row.last_reminder_at
                    ? new Date(row.last_reminder_at as string).toISOString()
                    : undefined,
                reminderCount: asNumber(row.reminder_count),
                reviewedBy: row.reviewed_by ? asString(row.reviewed_by) : undefined,
                reviewedAt: row.reviewed_at ? new Date(row.reviewed_at as string).toISOString() : undefined,
                decisionNote: asString(row.decision_note),
            })),
            connectors: connectorRows.map((row) => ({
                id: asString(row.id),
                name: asString(row.name),
                provider: asString(row.provider, "webhook") as WorkspaceState["connectors"][number]["provider"],
                authMode: asString(row.auth_mode, "webhook") as WorkspaceState["connectors"][number]["authMode"],
                configured: asBoolean(row.configured),
                configuredAt: row.configured_at ? new Date(row.configured_at as string).toISOString() : "",
                status: asString(row.status, "requires-config") as WorkspaceState["connectors"][number]["status"],
                description: asString(row.description),
                lastExecuted: asString(row.last_executed),
                lastDeliveryStatus: asString(
                    row.last_delivery_status,
                    "idle",
                ) as WorkspaceState["connectors"][number]["lastDeliveryStatus"],
                lastDeliveryCheckAt: row.last_delivery_check_at
                    ? new Date(row.last_delivery_check_at as string).toISOString()
                    : undefined,
                lastExternalId: row.last_external_id ? asString(row.last_external_id) : undefined,
            })),
            dailyMetrics: metricRows.map((row) => ({
                name: asString(row.name),
                predicted: asNumber(row.predicted),
                resolutions: asNumber(row.resolutions),
                autonomousActions: asNumber(row.autonomous_actions),
                satisfactionRate: asNumber(row.satisfaction_rate),
            })),
            agentInsight: {
                headline: asString(insightRow?.headline),
                summary: asString(insightRow?.summary),
                businessImpact: asString(insightRow?.business_impact),
            },
            updatedAt: settingsRow?.updated_at
                ? new Date(settingsRow.updated_at as string).toISOString()
                : new Date().toISOString(),
        };
    }

    private async readDatabaseState(client: PgClient): Promise<RominoDatabase> {
        const accountRows = (await client.query("select * from accounts order by created_at asc")).rows;
        const sessionRows = (await client.query("select * from sessions order by created_at asc")).rows;
        const auditRows = (await client.query("select * from audit_logs order by created_at desc")).rows;
        const idempotencyRows = (
            await client.query("select * from idempotency_keys order by created_at desc")
        ).rows;
        const providerConfigRows = (
            await client.query("select * from provider_configs order by configured_at desc")
        ).rows;
        const backgroundJobRows = (
            await client.query("select * from background_jobs order by name asc")
        ).rows;
        const reportSnapshotRows = (
            await client.query("select * from report_snapshots order by created_at desc")
        ).rows;

        return {
            accounts: accountRows.map((row) => ({
                id: asString(row.id),
                name: asString(row.name),
                email: asString(row.email),
                role: asString(row.role, "operator") as AccountRecord["role"],
                passwordHash: asString(row.password_hash),
                createdAt: new Date(row.created_at as string).toISOString(),
            })),
            sessions: sessionRows.map((row) => ({
                tokenHash: asString(row.token_hash),
                userId: asString(row.user_id),
                createdAt: new Date(row.created_at as string).toISOString(),
                expiresAt: new Date(row.expires_at as string).toISOString(),
            })),
            workspace: await this.readWorkspaceState(client),
            auditLogs: auditRows.map((row) => ({
                id: asString(row.id),
                actor: asString(row.actor),
                action: asString(row.action),
                target: asString(row.target),
                detail: asString(row.detail),
                createdAt: new Date(row.created_at as string).toISOString(),
            })),
            idempotencyKeys: idempotencyRows.map((row) => ({
                key: asString(row.key),
                scope: asString(row.scope),
                response:
                    typeof row.response === "string"
                        ? row.response
                        : JSON.stringify(row.response),
                createdAt: new Date(row.created_at as string).toISOString(),
            })),
            providerConfigs: providerConfigRows.map((row) => ({
                id: asString(row.id),
                targetType: asString(row.target_type, "integration") as RominoDatabase["providerConfigs"][number]["targetType"],
                targetId: asString(row.target_id),
                authMode: asString(row.auth_mode, "api-key") as RominoDatabase["providerConfigs"][number]["authMode"],
                config: parseJson(row.config, {}),
                configuredAt: new Date(row.configured_at as string).toISOString(),
                updatedAt: new Date(row.updated_at as string).toISOString(),
            })),
            backgroundJobs: backgroundJobRows.map((row) => ({
                id: asString(row.id),
                name: asString(row.name),
                status: asString(row.status, "idle") as RominoDatabase["backgroundJobs"][number]["status"],
                lastStartedAt: row.last_started_at ? new Date(row.last_started_at as string).toISOString() : undefined,
                lastRunAt: row.last_run_at ? new Date(row.last_run_at as string).toISOString() : undefined,
                nextRunAt: new Date(row.next_run_at as string).toISOString(),
                runCount: asNumber(row.run_count),
                retryCount: asNumber(row.retry_count),
                lockedAt: row.locked_at ? new Date(row.locked_at as string).toISOString() : undefined,
                lockedBy: row.locked_by ? asString(row.locked_by) : undefined,
                lastError: asString(row.last_error),
            })),
            reportSnapshots: reportSnapshotRows.map((row) => ({
                id: asString(row.id),
                reportType: asString(row.report_type, "operations") as RominoDatabase["reportSnapshots"][number]["reportType"],
                createdAt: new Date(row.created_at as string).toISOString(),
                payload:
                    typeof row.payload === "string"
                        ? row.payload
                        : JSON.stringify(row.payload),
            })),
        };
    }

    private async truncateWritableTables(client: PgClient) {
        await client.query(`
            delete from sessions;
            delete from team_members;
            delete from signals;
            delete from workspace_users;
            delete from activities;
            delete from notifications;
            delete from playbook_steps;
            delete from playbooks;
            delete from integrations;
            delete from approval_requests;
            delete from connectors;
            delete from provider_configs;
            delete from background_jobs;
            delete from report_snapshots;
            delete from daily_metrics;
            delete from agent_insight;
            delete from workspace_settings;
            delete from audit_logs;
            delete from idempotency_keys;
            delete from accounts;
        `);
    }

    private async writeDatabaseState(client: PgClient, database: RominoDatabase) {
        await this.truncateWritableTables(client);

        for (const account of database.accounts) {
            await client.query(
                `
                    insert into accounts (id, name, email, role, password_hash, created_at)
                    values ($1, $2, $3, $4, $5, $6)
                `,
                [
                    account.id,
                    account.name,
                    account.email,
                    account.role,
                    account.passwordHash,
                    account.createdAt,
                ],
            );
        }

        for (const session of database.sessions) {
            await client.query(
                `
                    insert into sessions (token_hash, user_id, created_at, expires_at)
                    values ($1, $2, $3, $4)
                `,
                [session.tokenHash, session.userId, session.createdAt, session.expiresAt],
            );
        }

        const { workspace } = database;
        await client.query(
            `
                insert into workspace_settings (
                    id, first_name, last_name, email, company, workspace_name, timezone,
                    autonomous_resolution, predictive_analysis, realtime_monitoring, sensitivity,
                    issue_predictions, resolution_updates, satisfaction_alerts, weekly_reports, updated_at
                )
                values (
                    true, $1, $2, $3, $4, $5, $6,
                    $7, $8, $9, $10,
                    $11, $12, $13, $14, $15
                )
            `,
            [
                workspace.settings.general.firstName,
                workspace.settings.general.lastName,
                workspace.settings.general.email,
                workspace.settings.general.company,
                workspace.settings.general.workspaceName,
                workspace.settings.general.timezone,
                workspace.settings.ai.autonomousResolution,
                workspace.settings.ai.predictiveAnalysis,
                workspace.settings.ai.realtimeMonitoring,
                workspace.settings.ai.sensitivity,
                workspace.settings.notifications.issuePredictions,
                workspace.settings.notifications.resolutionUpdates,
                workspace.settings.notifications.satisfactionAlerts,
                workspace.settings.notifications.weeklyReports,
                workspace.updatedAt,
            ],
        );

        for (const email of workspace.settings.team) {
            await client.query(
                "insert into team_members (email) values ($1)",
                [email],
            );
        }

        for (const user of workspace.users) {
            await client.query(
                `
                    insert into workspace_users (
                        id, name, email, status, satisfaction, issues, last_seen,
                        segment, monthly_revenue, lifecycle_stage
                    )
                    values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
                `,
                [
                    user.id,
                    user.name,
                    user.email,
                    user.status,
                    user.satisfaction,
                    user.issues,
                    user.lastSeen,
                    user.segment,
                    user.monthlyRevenue,
                    user.lifecycleStage,
                ],
            );
        }

        for (const signal of workspace.signals) {
            await client.query(
                `
                    insert into signals (
                        id, user_id, type, location, severity, status, relative_time,
                        confidence, impact, recommendation, customer_pain, next_best_action
                    )
                    values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
                `,
                [
                    signal.id,
                    signal.userId,
                    signal.type,
                    signal.location,
                    signal.severity,
                    signal.status,
                    signal.time,
                    signal.confidence,
                    signal.impact,
                    signal.recommendation,
                    signal.customerPain,
                    signal.nextBestAction,
                ],
            );
        }

        for (const activity of workspace.activities) {
            await client.query(
                `
                    insert into activities (id, type, message, actor, relative_time, created_at)
                    values ($1, $2, $3, $4, $5, $6)
                `,
                [
                    activity.id,
                    activity.type,
                    activity.message,
                    activity.user,
                    activity.time,
                    activity.createdAt,
                ],
            );
        }

        for (const notification of workspace.notifications) {
            await client.query(
                `
                    insert into notifications (id, title, body, severity, is_read, created_at)
                    values ($1, $2, $3, $4, $5, $6)
                `,
                [
                    notification.id,
                    notification.title,
                    notification.body,
                    notification.severity,
                    notification.read,
                    notification.createdAt,
                ],
            );
        }

        for (const integration of workspace.integrations) {
            await client.query(
                `
                    insert into integrations (
                        id, name, provider, category, auth_mode, configured, configured_at, status, last_sync, description, webhook_enabled
                    )
                    values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
                `,
                [
                    integration.id,
                    integration.name,
                    integration.provider,
                    integration.category,
                    integration.authMode,
                    integration.configured,
                    integration.configuredAt || null,
                    integration.status,
                    integration.lastSync,
                    integration.description,
                    integration.webhookEnabled,
                ],
            );
        }

        for (const playbook of workspace.playbooks) {
            await client.query(
                `
                    insert into playbooks (
                        id, name, trigger, enabled, risk_level, approval_policy, success_metric, last_run
                    )
                    values ($1, $2, $3, $4, $5, $6, $7, $8)
                `,
                [
                    playbook.id,
                    playbook.name,
                    playbook.trigger,
                    playbook.enabled,
                    playbook.riskLevel,
                    playbook.approvalPolicy,
                    playbook.successMetric,
                    playbook.lastRun,
                ],
            );

            for (const step of playbook.steps) {
                await client.query(
                    `
                        insert into playbook_steps (id, playbook_id, type, target, config)
                        values ($1, $2, $3, $4, $5)
                    `,
                    [step.id, playbook.id, step.type, step.target, step.config],
                );
            }
        }

        for (const approval of workspace.approvals) {
            await client.query(
                `
                    insert into approval_requests (
                        id, playbook_id, playbook_name, status, requested_by, assigned_to,
                        escalation_target, requested_at, due_at, escalates_at, escalated,
                        last_reminder_at, reminder_count, reviewed_by, reviewed_at, decision_note
                    )
                    values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
                `,
                [
                    approval.id,
                    approval.playbookId,
                    approval.playbookName,
                    approval.status,
                    approval.requestedBy,
                    approval.assignedTo,
                    approval.escalationTarget,
                    approval.requestedAt,
                    approval.dueAt,
                    approval.escalatesAt,
                    approval.escalated,
                    approval.lastReminderAt ?? null,
                    approval.reminderCount,
                    approval.reviewedBy ?? null,
                    approval.reviewedAt ?? null,
                    approval.decisionNote,
                ],
            );
        }

        for (const connector of workspace.connectors) {
            await client.query(
                `
                    insert into connectors (
                        id, name, provider, auth_mode, configured, configured_at, status, description,
                        last_executed, last_delivery_status, last_delivery_check_at, last_external_id
                    )
                    values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
                `,
                [
                    connector.id,
                    connector.name,
                    connector.provider,
                    connector.authMode,
                    connector.configured,
                    connector.configuredAt || null,
                    connector.status,
                    connector.description,
                    connector.lastExecuted,
                    connector.lastDeliveryStatus,
                    connector.lastDeliveryCheckAt || null,
                    connector.lastExternalId || null,
                ],
            );
        }

        for (const config of database.providerConfigs) {
            await client.query(
                `
                    insert into provider_configs (
                        id, target_type, target_id, auth_mode, config, configured_at, updated_at
                    )
                    values ($1, $2, $3, $4, $5::jsonb, $6, $7)
                `,
                [
                    config.id,
                    config.targetType,
                    config.targetId,
                    config.authMode,
                    JSON.stringify(config.config),
                    config.configuredAt,
                    config.updatedAt,
                ],
            );
        }

        for (const job of database.backgroundJobs) {
            await client.query(
                `
                    insert into background_jobs (
                        id, name, status, last_started_at, last_run_at, next_run_at,
                        run_count, retry_count, locked_at, locked_by, last_error
                    )
                    values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
                `,
                [
                    job.id,
                    job.name,
                    job.status,
                    job.lastStartedAt ?? null,
                    job.lastRunAt ?? null,
                    job.nextRunAt,
                    job.runCount,
                    job.retryCount,
                    job.lockedAt ?? null,
                    job.lockedBy ?? null,
                    job.lastError,
                ],
            );
        }

        for (const snapshot of database.reportSnapshots) {
            await client.query(
                `
                    insert into report_snapshots (id, report_type, created_at, payload)
                    values ($1, $2, $3, $4::jsonb)
                `,
                [snapshot.id, snapshot.reportType, snapshot.createdAt, snapshot.payload],
            );
        }

        for (const metric of workspace.dailyMetrics) {
            await client.query(
                `
                    insert into daily_metrics (
                        name, predicted, resolutions, autonomous_actions, satisfaction_rate
                    )
                    values ($1, $2, $3, $4, $5)
                `,
                [
                    metric.name,
                    metric.predicted,
                    metric.resolutions,
                    metric.autonomousActions,
                    metric.satisfactionRate,
                ],
            );
        }

        await client.query(
            `
                insert into agent_insight (id, headline, summary, business_impact, updated_at)
                values (true, $1, $2, $3, $4)
            `,
            [
                workspace.agentInsight.headline,
                workspace.agentInsight.summary,
                workspace.agentInsight.businessImpact,
                workspace.updatedAt,
            ],
        );

        for (const audit of database.auditLogs) {
            await client.query(
                `
                    insert into audit_logs (id, actor, action, target, detail, created_at)
                    values ($1, $2, $3, $4, $5, $6)
                `,
                [
                    audit.id,
                    audit.actor,
                    audit.action,
                    audit.target,
                    audit.detail,
                    audit.createdAt,
                ],
            );
        }

        for (const record of database.idempotencyKeys) {
            await client.query(
                `
                    insert into idempotency_keys (key, scope, response, created_at)
                    values ($1, $2, $3::jsonb, $4)
                `,
                [record.key, record.scope, record.response, record.createdAt],
            );
        }
    }

    async read(): Promise<RominoDatabase> {
        return this.withClient(async (client) => {
            await this.ensureSchema(client);
            return this.readDatabaseState(client);
        });
    }

    async write(database: RominoDatabase): Promise<void> {
        await this.withClient(async (client) => {
            await client.query("begin");
            try {
                await this.ensureSchema(client);
                await this.writeDatabaseState(client, database);
                await client.query("commit");
            } catch (error) {
                await client.query("rollback");
                throw error;
            }
        });
    }

    async transaction<T>(handler: (database: RominoDatabase) => Promise<T> | T): Promise<T> {
        return this.withClient(async (client) => {
            await client.query("begin");
            try {
                await this.ensureSchema(client);

                await client.query("lock table accounts in share row exclusive mode");
                await client.query("lock table sessions in share row exclusive mode");
                await client.query("lock table workspace_settings in share row exclusive mode");
                await client.query("lock table team_members in share row exclusive mode");
                await client.query("lock table workspace_users in share row exclusive mode");
                await client.query("lock table signals in share row exclusive mode");
                await client.query("lock table activities in share row exclusive mode");
                await client.query("lock table notifications in share row exclusive mode");
                await client.query("lock table integrations in share row exclusive mode");
                await client.query("lock table playbooks in share row exclusive mode");
                await client.query("lock table playbook_steps in share row exclusive mode");
                await client.query("lock table approval_requests in share row exclusive mode");
                await client.query("lock table connectors in share row exclusive mode");
                await client.query("lock table provider_configs in share row exclusive mode");
                await client.query("lock table background_jobs in share row exclusive mode");
                await client.query("lock table report_snapshots in share row exclusive mode");
                await client.query("lock table daily_metrics in share row exclusive mode");
                await client.query("lock table agent_insight in share row exclusive mode");
                await client.query("lock table audit_logs in share row exclusive mode");
                await client.query("lock table idempotency_keys in share row exclusive mode");

                const database = await this.readDatabaseState(client);
                const output = await handler(database);
                await this.writeDatabaseState(client, database);
                await client.query("commit");
                return output;
            } catch (error) {
                await client.query("rollback");
                throw error;
            }
        });
    }
}
