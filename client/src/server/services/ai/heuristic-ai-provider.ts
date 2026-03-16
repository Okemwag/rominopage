import { AIProviderContract } from "@/server/core/contracts";

export class HeuristicAIProvider implements AIProviderContract {
    async summarizePriority(input: {
        customer: string;
        signalTitle: string;
        severity: string;
        impact: number;
        nextBestAction: string;
    }) {
        return {
            headline: `${input.customer} is showing ${input.severity} risk in ${input.signalTitle}.`,
            rationale: `Expected impact is ${input.impact}. Recommended action: ${input.nextBestAction}`,
        };
    }
}
