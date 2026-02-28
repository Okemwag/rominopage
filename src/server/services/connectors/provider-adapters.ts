import { ActionConnector, ProviderConfigRecord } from "@/lib/romino-state";

export interface ConnectorExecutionResult {
    mode: "live" | "dry-run";
    detail: string;
    externalId?: string;
}

interface DispatchInput {
    endpoint?: string;
    payload: Record<string, unknown>;
    headers: Record<string, string>;
    dryRunDetail: string;
}

export interface ConnectorProviderAdapterContract {
    readonly provider: ActionConnector["provider"];
    execute(
        connector: ActionConnector,
        actor: string,
        config: ProviderConfigRecord | null,
    ): Promise<ConnectorExecutionResult>;
}

function buildHeaders(config: ProviderConfigRecord | null) {
    const headers: Record<string, string> = {
        "Content-Type": "application/json",
    };
    const token = config?.config.apiKey ?? config?.config.token ?? "";

    if (token) {
        headers.Authorization = `Bearer ${token}`;
    }

    return headers;
}

abstract class BaseHttpConnectorAdapter implements ConnectorProviderAdapterContract {
    abstract readonly provider: ActionConnector["provider"];

    protected abstract buildRequest(
        connector: ActionConnector,
        actor: string,
        config: ProviderConfigRecord | null,
    ): DispatchInput;

    protected async dispatch(input: DispatchInput): Promise<ConnectorExecutionResult> {
        if (!input.endpoint) {
            return {
                mode: "dry-run",
                detail: input.dryRunDetail,
            };
        }

        let attempt = 0;
        let lastStatus: number | null = null;

        while (attempt < 3) {
            attempt += 1;

            try {
                const response = await fetch(input.endpoint, {
                    method: "POST",
                    headers: {
                        ...input.headers,
                        "x-romino-attempt": String(attempt),
                    },
                    body: JSON.stringify(input.payload),
                });

                if (response.ok) {
                    return {
                        mode: "live",
                        detail:
                            attempt === 1
                                ? "Connector executed against its external endpoint."
                                : `Connector executed against its external endpoint after ${attempt} attempts.`,
                        externalId:
                            response.headers.get("x-request-id") ??
                            response.headers.get("x-correlation-id") ??
                            undefined,
                    };
                }

                lastStatus = response.status;
                if (response.status < 500) {
                    break;
                }
            } catch {
                lastStatus = null;
            }
        }

        if (lastStatus) {
            return {
                mode: "dry-run",
                detail: `Endpoint responded with ${lastStatus}; retained as a simulated execution.`,
            };
        }

        return {
            mode: "dry-run",
            detail: "Endpoint unreachable after retries; retained as a simulated execution.",
        };
    }

    async execute(
        connector: ActionConnector,
        actor: string,
        config: ProviderConfigRecord | null,
    ) {
        return this.dispatch(this.buildRequest(connector, actor, config));
    }
}

export class SlackConnectorAdapter extends BaseHttpConnectorAdapter {
    readonly provider = "slack" as const;

    protected buildRequest(
        connector: ActionConnector,
        actor: string,
        config: ProviderConfigRecord | null,
    ): DispatchInput {
        return {
            endpoint: config?.config.webhookUrl ?? process.env.SLACK_WEBHOOK_URL,
            headers: {
                ...buildHeaders(config),
                "x-romino-connector": connector.id,
                "x-romino-provider-mode": process.env.SLACK_PROVIDER_MODE || "webhook",
            },
            payload: {
                text: `[Romino] ${actor} triggered ${connector.name}.`,
                blocks: [
                    {
                        type: "section",
                        text: {
                            type: "mrkdwn",
                            text: `*Romino execution*\nConnector: ${connector.name}\nActor: ${actor}`,
                        },
                    },
                ],
                metadata: {
                    event_type: "romino.connector.execution",
                    event_payload: {
                        connectorId: connector.id,
                        connectorName: connector.name,
                        actor,
                        timestamp: new Date().toISOString(),
                    },
                },
            },
            dryRunDetail: "Slack adapter not configured; execution recorded in dry-run mode.",
        };
    }
}

export class EmailConnectorAdapter extends BaseHttpConnectorAdapter {
    readonly provider = "email" as const;

    protected buildRequest(
        connector: ActionConnector,
        actor: string,
        config: ProviderConfigRecord | null,
    ): DispatchInput {
        return {
            endpoint: config?.config.endpointUrl ?? process.env.EMAIL_CONNECTOR_ENDPOINT,
            headers: {
                ...buildHeaders(config),
                "x-romino-connector": connector.id,
                "x-romino-provider-mode": process.env.EMAIL_PROVIDER_MODE || "http-api",
            },
            payload: {
                template: "romino-connector-alert",
                subject: `Romino execution: ${connector.name}`,
                variables: {
                    connectorId: connector.id,
                    connectorName: connector.name,
                    actor,
                    timestamp: new Date().toISOString(),
                },
            },
            dryRunDetail: "Email adapter not configured; execution recorded in dry-run mode.",
        };
    }
}

export class WebhookConnectorAdapter extends BaseHttpConnectorAdapter {
    readonly provider = "webhook" as const;

    protected buildRequest(
        connector: ActionConnector,
        actor: string,
        config: ProviderConfigRecord | null,
    ): DispatchInput {
        return {
            endpoint: config?.config.url ?? process.env.WEBHOOK_CONNECTOR_URL,
            headers: {
                ...buildHeaders(config),
                "x-romino-connector": connector.id,
                "x-romino-provider-mode": "webhook",
            },
            payload: {
                event: "romino.connector.execution",
                version: "2026-02-28",
                data: {
                    connectorId: connector.id,
                    connectorName: connector.name,
                    actor,
                    timestamp: new Date().toISOString(),
                },
            },
            dryRunDetail: "Webhook adapter not configured; execution recorded in dry-run mode.",
        };
    }
}

export class CrmConnectorAdapter extends BaseHttpConnectorAdapter {
    readonly provider = "crm" as const;

    protected buildRequest(
        connector: ActionConnector,
        actor: string,
        config: ProviderConfigRecord | null,
    ): DispatchInput {
        return {
            endpoint: config?.config.endpointUrl ?? process.env.CRM_CONNECTOR_ENDPOINT,
            headers: {
                ...buildHeaders(config),
                "x-romino-connector": connector.id,
                "x-romino-provider-mode": process.env.CRM_PROVIDER_MODE || "http-api",
            },
            payload: {
                action: "upsert-risk-task",
                task: {
                    subject: `Romino follow-up: ${connector.name}`,
                    description: `Generated by ${actor} through Romino.`,
                    source: "romino",
                },
                context: {
                    connectorId: connector.id,
                    connectorName: connector.name,
                    actor,
                    timestamp: new Date().toISOString(),
                },
            },
            dryRunDetail: "CRM adapter not configured; execution recorded in dry-run mode.",
        };
    }
}
