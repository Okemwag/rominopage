"use client";

import { useEffect, useState } from "react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { useRominoWorkspace } from "@/hooks/use-romino-workspace";
import { ProviderAuthMode, WorkspaceState } from "@/lib/romino-state";
import { toast } from "sonner";

function ConnectorCard({
    connector,
    onConfigure,
    onExecute,
}: {
    connector: WorkspaceState["connectors"][number];
    onConfigure: (
        connectorId: string,
        authMode: ProviderAuthMode,
        values: Record<string, string>,
    ) => Promise<string | undefined>;
    onExecute: (connectorId: string) => Promise<string | undefined>;
}) {
    const [authMode, setAuthMode] = useState<ProviderAuthMode>(connector.authMode);
    const [secret, setSecret] = useState("");
    const [endpoint, setEndpoint] = useState("");

    useEffect(() => {
        setAuthMode(connector.authMode);
    }, [connector.authMode]);

    const handleSave = () => {
        const values: Record<string, string> = {};

        if (connector.provider === "slack") {
            values.webhookUrl = endpoint;
            values.token = secret;
        } else if (connector.provider === "webhook") {
            values.url = endpoint;
            values.token = secret;
        } else {
            values.endpointUrl = endpoint;
            values.apiKey = secret;
        }

        onConfigure(connector.id, authMode, values)
            .then((message) => {
                setSecret("");
                setEndpoint("");
                toast.success(message ?? "Connector configuration saved.");
            })
            .catch((error) => {
                toast.error(error instanceof Error ? error.message : "Unable to save connector configuration.");
            });
    };

    const handleExecute = () => {
        onExecute(connector.id)
            .then((message) => {
                toast.success(message ?? "Connector executed.");
            })
            .catch((error) => {
                toast.error(error instanceof Error ? error.message : "Unable to execute connector.");
            });
    };

    return (
        <div className="rounded-lg border p-4">
            <div className="flex flex-col gap-4 lg:flex-row lg:items-start lg:justify-between">
                <div className="space-y-2">
                    <div className="flex flex-wrap items-center gap-2">
                        <p className="font-medium">{connector.name}</p>
                        <Badge variant={connector.status === "ready" ? "outline" : "destructive"}>
                            {connector.status}
                        </Badge>
                        <Badge variant="secondary">{connector.provider}</Badge>
                        {connector.configured ? <Badge variant="outline">configured</Badge> : null}
                    </div>
                    <p className="text-sm text-muted-foreground">{connector.description}</p>
                    <p className="text-xs text-muted-foreground">Last executed: {connector.lastExecuted}</p>
                    <p className="text-xs text-muted-foreground">
                        Auth: {connector.authMode} •{" "}
                        {connector.configuredAt ? `Configured ${new Date(connector.configuredAt).toLocaleString()}` : "Not configured"}
                    </p>
                </div>
                <Button size="sm" onClick={handleExecute}>
                    Execute Now
                </Button>
            </div>

            <div className="mt-4 grid gap-3 md:grid-cols-3">
                <select
                    className="h-10 rounded-md border bg-background px-3 text-sm"
                    value={authMode}
                    onChange={(event) => setAuthMode(event.target.value as ProviderAuthMode)}
                >
                    <option value="api-key">API key</option>
                    <option value="oauth">OAuth</option>
                    <option value="webhook">Webhook</option>
                </select>
                <Input
                    value={secret}
                    onChange={(event) => setSecret(event.target.value)}
                    placeholder="Token or API key"
                />
                <Input
                    value={endpoint}
                    onChange={(event) => setEndpoint(event.target.value)}
                    placeholder="Endpoint or webhook URL"
                />
            </div>

            <div className="mt-3 flex justify-end">
                <Button size="sm" variant="outline" onClick={handleSave}>
                    Save Connector Config
                </Button>
            </div>
        </div>
    );
}

const ConnectorsPage = () => {
    const { workspace, saveConnectorConfiguration, executeConnector } = useRominoWorkspace();
    const readyCount = workspace.connectors.filter((item) => item.status === "ready").length;

    return (
        <div className="space-y-6">
            <div>
                <h1 className="text-3xl font-bold">Connectors</h1>
                <p className="text-muted-foreground mt-1">
                    Outbound actions let Romino do real work in the stack your team already uses
                </p>
            </div>

            <div className="grid gap-4 md:grid-cols-3">
                <Card>
                    <CardHeader className="pb-3">
                        <CardTitle className="text-sm font-medium">Ready Connectors</CardTitle>
                    </CardHeader>
                    <CardContent>
                        <div className="text-2xl font-bold">{readyCount}</div>
                        <p className="text-xs text-muted-foreground mt-1">Can execute immediately</p>
                    </CardContent>
                </Card>
                <Card>
                    <CardHeader className="pb-3">
                        <CardTitle className="text-sm font-medium">Needs Configuration</CardTitle>
                    </CardHeader>
                    <CardContent>
                        <div className="text-2xl font-bold">
                            {workspace.connectors.filter((item) => item.status === "requires-config").length}
                        </div>
                        <p className="text-xs text-muted-foreground mt-1">Blocked until credentials or mapping are added</p>
                    </CardContent>
                </Card>
                <Card>
                    <CardHeader className="pb-3">
                        <CardTitle className="text-sm font-medium">Configured Connectors</CardTitle>
                    </CardHeader>
                    <CardContent>
                        <div className="text-2xl font-bold">
                            {workspace.connectors.filter((item) => item.configured).length}
                        </div>
                        <p className="text-xs text-muted-foreground mt-1">Ready for live delivery when endpoints exist</p>
                    </CardContent>
                </Card>
            </div>

            <Card>
                <CardHeader>
                    <CardTitle>Action Endpoints</CardTitle>
                    <CardDescription>
                        Connectors dispatch through provider adapters and fall back to dry-run mode when a live endpoint is missing
                    </CardDescription>
                </CardHeader>
                <CardContent className="space-y-4">
                    {workspace.connectors.map((connector) => (
                        <ConnectorCard
                            key={connector.id}
                            connector={connector}
                            onConfigure={saveConnectorConfiguration}
                            onExecute={executeConnector}
                        />
                    ))}
                </CardContent>
            </Card>
        </div>
    );
};

export default ConnectorsPage;
