import "server-only";

import {
    BackgroundJobRecord,
    ProviderConfigRecord,
    ReportSnapshotRecord,
    RominoDatabase,
    WorkspaceState,
} from "@/lib/romino-state";
import {
    DatabaseAdapter,
    WorkspaceRepositoryContract,
} from "@/server/core/contracts";

export class WorkspaceRepository implements WorkspaceRepositoryContract {
    constructor(private readonly database: DatabaseAdapter) {}

    async getWorkspace(): Promise<WorkspaceState> {
        const db = await this.database.read();
        return db.workspace;
    }

    async saveWorkspace(workspace: WorkspaceState) {
        await this.database.transaction((db) => {
            db.workspace = workspace;
        });
    }

    async claimDueBackgroundJobs(actor: string, nowIso: string, lockExpiryMs: number) {
        const now = new Date(nowIso);

        return this.database.transaction((db) => {
            const claimed: string[] = [];

            db.backgroundJobs.forEach((job) => {
                const isDue = new Date(job.nextRunAt).getTime() <= now.getTime();
                const isLockExpired =
                    !job.lockedAt ||
                    new Date(job.lockedAt).getTime() <= now.getTime() - lockExpiryMs;

                if (!isDue || !isLockExpired) {
                    return;
                }

                job.status = "running";
                job.lastStartedAt = nowIso;
                job.lockedAt = nowIso;
                job.lockedBy = actor;
                claimed.push(job.name);
            });

            return claimed;
        });
    }

    async listBackgroundJobs(): Promise<BackgroundJobRecord[]> {
        const db = await this.database.read();
        return db.backgroundJobs;
    }

    async listReportSnapshots(
        reportType: ReportSnapshotRecord["reportType"],
        limit = 8,
    ): Promise<ReportSnapshotRecord[]> {
        const db = await this.database.read();
        return db.reportSnapshots.filter((item) => item.reportType === reportType).slice(0, limit);
    }

    async findProviderConfig(
        targetType: ProviderConfigRecord["targetType"],
        targetId: string,
    ): Promise<ProviderConfigRecord | null> {
        const db = await this.database.read();
        return db.providerConfigs.find(
            (record) => record.targetType === targetType && record.targetId === targetId,
        ) ?? null;
    }

    async transaction<T>(handler: (workspace: WorkspaceState) => Promise<T> | T) {
        return this.database.transaction(async (db) => {
            const result = await handler(db.workspace);
            return {
                workspace: db.workspace,
                result,
            };
        });
    }

    async databaseTransaction<T>(handler: (database: RominoDatabase) => Promise<T> | T) {
        return this.database.transaction(async (db) => {
            const result = await handler(db);
            return {
                workspace: db.workspace,
                result,
            };
        });
    }
}
