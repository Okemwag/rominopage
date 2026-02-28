import { BehaviorEvent } from "@/lib/romino-state";
import { WorkspaceRepositoryContract } from "@/server/core/contracts";
import { AuditService } from "@/server/services/audit-service";
import { AIOrchestrator } from "@/server/services/ai/ai-orchestrator";
import { ingestBehaviorEvent, recalculateAgentInsight, runAutonomousAgent } from "@/lib/romino-agent";

export class EventIngestionService {
    constructor(
        private readonly workspaceRepository: WorkspaceRepositoryContract,
        private readonly auditService: AuditService,
        private readonly aiOrchestrator: AIOrchestrator,
    ) {}

    async ingest(event: BehaviorEvent, options?: { runAutonomously?: boolean }) {
        const { workspace, result: message } = await this.workspaceRepository.transaction(async (workspace) => {
            const result = ingestBehaviorEvent(workspace, event);

            let nextMessage =
                result.action === "success_recorded"
                    ? "Success event recorded."
                    : `Signal ${result.signalId} recorded from behavior event.`;

            if (options?.runAutonomously ?? true) {
                const automation = runAutonomousAgent(workspace);
                if (automation.processed > 0) {
                    nextMessage = `${nextMessage} ${automation.message}`;
                }
            }

            const brief = await this.aiOrchestrator.generateOperatorBrief(workspace);
            recalculateAgentInsight(workspace);
            workspace.agentInsight = {
                ...workspace.agentInsight,
                headline: brief.headline,
                summary: brief.rationale,
            };
            workspace.updatedAt = new Date().toISOString();

            return nextMessage;
        });
        await this.auditService.record({
            actor: "ingest",
            action: "events.ingest",
            target: `${event.userId}:${event.location}`,
            detail: `${event.type} event processed.`,
        });

        return {
            workspace,
            message,
        };
    }
}
