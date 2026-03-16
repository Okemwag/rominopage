import { IdempotencyRepositoryContract } from "@/server/core/contracts";

export class IdempotencyService {
    constructor(private readonly repository: IdempotencyRepositoryContract) {}

    async execute<T>(scope: string, key: string | null | undefined, handler: () => Promise<T>) {
        if (!key) {
            return handler();
        }

        const existing = await this.repository.find(scope, key);
        if (existing) {
            return JSON.parse(existing.response) as T;
        }

        const result = await handler();

        await this.repository.save({
            key,
            scope,
            response: JSON.stringify(result),
            createdAt: new Date().toISOString(),
        });

        return result;
    }
}
