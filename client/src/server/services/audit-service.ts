import { AuditRepositoryContract } from "@/server/core/contracts";

export class AuditService {
    constructor(private readonly auditRepository: AuditRepositoryContract) {}

    async listRecent(limit = 50) {
        const logs = await this.auditRepository.listAuditLogs();
        return logs.slice(0, limit);
    }

    async record(input: {
        actor: string;
        action: string;
        target: string;
        detail: string;
    }) {
        await this.auditRepository.append({
            id: `AUD-${Math.random().toString(16).slice(2, 8).toUpperCase()}`,
            actor: input.actor,
            action: input.action,
            target: input.target,
            detail: input.detail,
            createdAt: new Date().toISOString(),
        });
    }
}
