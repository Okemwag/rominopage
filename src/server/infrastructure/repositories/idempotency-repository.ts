import "server-only";

import { IdempotencyRecord } from "@/lib/romino-state";
import {
    DatabaseAdapter,
    IdempotencyRepositoryContract,
} from "@/server/core/contracts";

export class IdempotencyRepository implements IdempotencyRepositoryContract {
    constructor(private readonly database: DatabaseAdapter) {}

    async find(scope: string, key: string): Promise<IdempotencyRecord | null> {
        const db = await this.database.read();
        return (
            db.idempotencyKeys.find((record) => record.scope === scope && record.key === key) ??
            null
        );
    }

    async save(record: IdempotencyRecord) {
        await this.database.transaction((db) => {
            const existingIndex = db.idempotencyKeys.findIndex(
                (item) => item.scope === record.scope && item.key === record.key,
            );

            if (existingIndex >= 0) {
                db.idempotencyKeys[existingIndex] = record;
            } else {
                db.idempotencyKeys = [record, ...db.idempotencyKeys].slice(0, 500);
            }
        });
    }
}
