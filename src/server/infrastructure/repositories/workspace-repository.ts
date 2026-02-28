import "server-only";

import { ProviderConfigRecord, RominoDatabase, WorkspaceState } from "@/lib/romino-state";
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
