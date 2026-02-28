import { ActionConnector, ProviderConfigRecord } from "@/lib/romino-state";
import {
    ConnectorExecutionResult,
    ConnectorProviderAdapterContract,
    CrmConnectorAdapter,
    EmailConnectorAdapter,
    SlackConnectorAdapter,
    WebhookConnectorAdapter,
} from "@/server/services/connectors/provider-adapters";

export class ConnectorExecutionService {
    private readonly adapters: ConnectorProviderAdapterContract[];

    constructor() {
        this.adapters = [
            new SlackConnectorAdapter(),
            new EmailConnectorAdapter(),
            new WebhookConnectorAdapter(),
            new CrmConnectorAdapter(),
        ];
    }

    async execute(
        connector: ActionConnector,
        actor: string,
        config: ProviderConfigRecord | null,
    ): Promise<ConnectorExecutionResult> {
        const adapter = this.adapters.find((candidate) => candidate.provider === connector.provider);

        if (!adapter) {
            return {
                mode: "dry-run",
                detail: "No provider adapter is registered for this connector.",
            };
        }

        return adapter.execute(connector, actor, config);
    }
}
