import { buildAutonomousOpportunitySummary, WorkspaceState } from "@/lib/romino-state";
import { AIProviderContract } from "@/server/core/contracts";

export class AIOrchestrator {
    constructor(private readonly provider: AIProviderContract) {}

    async generateOperatorBrief(workspace: WorkspaceState) {
        const topOpportunity = buildAutonomousOpportunitySummary(workspace)[0];

        if (!topOpportunity) {
            return {
                headline: "No urgent intervention is required right now.",
                rationale: "The active queue is clear enough to focus on proactive optimization.",
            };
        }

        return this.provider.summarizePriority({
            customer: topOpportunity.customer,
            signalTitle: topOpportunity.title,
            severity: topOpportunity.priority,
            impact:
                topOpportunity.priority === "Critical"
                    ? 95
                    : topOpportunity.priority === "High"
                    ? 75
                    : 55,
            nextBestAction: topOpportunity.nextBestAction,
        });
    }
}
