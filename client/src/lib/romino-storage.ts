import "server-only";

import { promises as fs } from "fs";
import path from "path";
import { getDefaultWorkspaceState, RominoDatabase } from "@/lib/romino-state";

export interface RominoStorageAdapter {
    read(): Promise<RominoDatabase>;
    write(database: RominoDatabase): Promise<void>;
    transaction<T>(handler: (database: RominoDatabase) => Promise<T> | T): Promise<T>;
}

const DATA_DIR = path.join(process.cwd(), "data");
const DB_PATH = path.join(DATA_DIR, "romino-db.json");

export class FileRominoStorageAdapter implements RominoStorageAdapter {
    private transactionQueue = Promise.resolve();

    constructor(
        private readonly createInitialDatabase: () => RominoDatabase,
    ) {}

    private async ensureDatabaseFile() {
        await fs.mkdir(DATA_DIR, { recursive: true });

        try {
            await fs.access(DB_PATH);
        } catch {
            await fs.writeFile(
                DB_PATH,
                JSON.stringify(this.createInitialDatabase(), null, 2),
                "utf8",
            );
        }
    }

    async read() {
        await this.ensureDatabaseFile();
        const raw = await fs.readFile(DB_PATH, "utf8");
        const parsed = JSON.parse(raw) as Partial<RominoDatabase>;
        const initial = this.createInitialDatabase();
        const defaultWorkspace = getDefaultWorkspaceState();
        const workspace = parsed.workspace ?? initial.workspace;

        return {
            accounts: parsed.accounts ?? initial.accounts,
            sessions: parsed.sessions ?? initial.sessions,
            auditLogs: parsed.auditLogs ?? initial.auditLogs,
            idempotencyKeys: parsed.idempotencyKeys ?? initial.idempotencyKeys,
            providerConfigs: parsed.providerConfigs ?? [],
            backgroundJobs: (parsed.backgroundJobs ?? initial.backgroundJobs).map((job, index) => ({
                ...initial.backgroundJobs[index % initial.backgroundJobs.length],
                ...job,
                retryCount:
                    typeof job.retryCount === "number"
                        ? job.retryCount
                        : initial.backgroundJobs[index % initial.backgroundJobs.length].retryCount,
            })),
            reportSnapshots: parsed.reportSnapshots ?? initial.reportSnapshots,
            workspace: {
                ...defaultWorkspace,
                ...workspace,
                settings: workspace.settings ?? defaultWorkspace.settings,
                agentInsight: workspace.agentInsight ?? defaultWorkspace.agentInsight,
                users: workspace.users ?? defaultWorkspace.users,
                signals: workspace.signals ?? defaultWorkspace.signals,
                activities: workspace.activities ?? defaultWorkspace.activities,
                notifications: workspace.notifications ?? defaultWorkspace.notifications,
                approvals: (workspace.approvals ?? defaultWorkspace.approvals).map((approval, index) => ({
                    ...defaultWorkspace.approvals[index % defaultWorkspace.approvals.length],
                    ...approval,
                    reminderCount:
                        typeof approval.reminderCount === "number"
                            ? approval.reminderCount
                            : defaultWorkspace.approvals[index % defaultWorkspace.approvals.length].reminderCount,
                })),
                dailyMetrics: workspace.dailyMetrics ?? defaultWorkspace.dailyMetrics,
                integrations: (workspace.integrations ?? defaultWorkspace.integrations).map(
                    (integration, index) => ({
                        ...defaultWorkspace.integrations[index % defaultWorkspace.integrations.length],
                        ...integration,
                    }),
                ),
                playbooks: (workspace.playbooks ?? defaultWorkspace.playbooks).map((playbook, index) => ({
                    ...defaultWorkspace.playbooks[index % defaultWorkspace.playbooks.length],
                    ...playbook,
                    steps: playbook.steps ?? defaultWorkspace.playbooks[index % defaultWorkspace.playbooks.length].steps,
                })),
                connectors: (workspace.connectors ?? defaultWorkspace.connectors).map((connector, index) => ({
                    ...defaultWorkspace.connectors[index % defaultWorkspace.connectors.length],
                    ...connector,
                })),
            },
        };
    }

    async write(database: RominoDatabase) {
        await fs.mkdir(DATA_DIR, { recursive: true });
        await fs.writeFile(DB_PATH, JSON.stringify(database, null, 2), "utf8");
    }

    async transaction<T>(handler: (database: RominoDatabase) => Promise<T> | T) {
        let release!: () => void;
        const previous = this.transactionQueue;
        this.transactionQueue = new Promise<void>((resolve) => {
            release = resolve;
        });

        await previous;

        try {
            const database = await this.read();
            const result = await handler(database);
            await this.write(database);
            return result;
        } finally {
            release();
        }
    }
}
