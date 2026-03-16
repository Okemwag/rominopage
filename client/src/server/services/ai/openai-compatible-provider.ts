import { AIProviderContract } from "@/server/core/contracts";

interface OpenAICompatibleProviderOptions {
    apiKey: string;
    model: string;
    baseUrl?: string;
}

export class OpenAICompatibleProvider implements AIProviderContract {
    constructor(private readonly options: OpenAICompatibleProviderOptions) {}

    async summarizePriority(input: {
        customer: string;
        signalTitle: string;
        severity: string;
        impact: number;
        nextBestAction: string;
    }) {
        const baseUrl = this.options.baseUrl ?? "https://api.openai.com/v1";
        const response = await fetch(`${baseUrl}/chat/completions`, {
            method: "POST",
            headers: {
                "Content-Type": "application/json",
                Authorization: `Bearer ${this.options.apiKey}`,
            },
            body: JSON.stringify({
                model: this.options.model,
                messages: [
                    {
                        role: "system",
                        content:
                            "You are the decision engine for an autonomous customer-success platform. Return a concise operator headline and rationale.",
                    },
                    {
                        role: "user",
                        content: JSON.stringify(input),
                    },
                ],
                response_format: {
                    type: "json_schema",
                    json_schema: {
                        name: "operator_brief",
                        schema: {
                            type: "object",
                            additionalProperties: false,
                            properties: {
                                headline: { type: "string" },
                                rationale: { type: "string" },
                            },
                            required: ["headline", "rationale"],
                        },
                    },
                },
            }),
        });

        if (!response.ok) {
            throw new Error(`AI provider request failed with status ${response.status}.`);
        }

        const payload = (await response.json()) as {
            choices?: Array<{ message?: { content?: string } }>;
        };
        const content = payload.choices?.[0]?.message?.content;

        if (!content) {
            throw new Error("AI provider returned an empty response.");
        }

        const parsed = JSON.parse(content) as { headline: string; rationale: string };
        return {
            headline: parsed.headline,
            rationale: parsed.rationale,
        };
    }
}
