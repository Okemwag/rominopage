import "server-only";

import { AuditLogRecord } from "@/lib/romino-state";
import {
    AuditRepositoryContract,
    DatabaseAdapter,
} from "@/server/core/contracts";

export class AuditRepository implements AuditRepositoryContract {
    constructor(private readonly database: DatabaseAdapter) {}

    async listAuditLogs(): Promise<AuditLogRecord[]> {
        const db = await this.database.read();
        return db.auditLogs;
    }

    async append(record: AuditLogRecord) {
        await this.database.transaction((db) => {
            db.auditLogs = [record, ...db.auditLogs].slice(0, 200);
        });
    }
}
