"use client";

import { useEffect, useState } from "react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { useRominoWorkspace } from "@/hooks/use-romino-workspace";
import { ProviderAuthMode, WorkspaceState } from "@/lib/romino-state";
import { toast } from "sonner";

const statusCycle = {
    connected: "degraded",
    degraded: "disconnected",
    disconnected: "connected",
} as const;

function IntegrationCard({
    integration,
    onConfigure,
    onStatusShift,
}: {
    integration: WorkspaceState["integrations"][number];
    onConfigure: (
        integrationId: string,
        authMode: ProviderAuthMode,
        values: Record<string, string>,
    ) => Promise<string | undefined>;
    onStatusShift: (
        integrationId: string,
        status: "connected" | "disconnected" | "degraded",
    ) => Promise<string | undefined>;
}) {
    const [authMode, setAuthMode] = useState<ProviderAuthMode>(integration.authMode);
    const [credential, setCredential] = useState("");
    const [endpoint, setEndpoint] = useState("");

    useEffect(() => {
        setAuthMode(integration.authMode);
    }, [integration.authMode]);

    const handleSave = () => {
        const values: Record<string, string> = {};

        if (authMode === "api-key") {
            values.apiKey = credential;
            values.endpointUrl = endpoint;
        } else if (authMode === "oauth") {
            values.clientId = credential;
            values.audience = endpoint;
        } else {
            values.webhookUrl = endpoint || credential;
        }

        onConfigure(integration.id, authMode, values)
            .then((message) => {
                setCredential("");
                setEndpoint("");
                toast.success(message ?? "Integration configuration saved.");
            })
            .catch((error) => {
                toast.error(error instanceof Error ? error.message : "Unable to save integration configuration.");
            });
    };

    const handleStatusShift = () => {
        onStatusShift(integration.id, statusCycle[integration.status])
            .then((message) => {
                toast.success(message ?? "Integration updated.");
            })
            .catch((error) => {
                toast.error(error instanceof Error ? error.message : "Unable to update integration.");
            });
    };

    return (
        <div className="rounded-lg border p-4">
            <div className="flex flex-col gap-4 lg:flex-row lg:items-start lg:justify-between">
                <div className="space-y-3">
                    <div className="flex flex-wrap items-center gap-2">
                        <p className="font-medium">{integration.name}</p>
                        <Badge
                            variant={
                                integration.status === "connected"
                                    ? "outline"
                                    : integration.status === "degraded"
                                    ? "default"
                                    : "destructive"
                            }
                        >
                            {integration.status}
                        </Badge>
                        <Badge variant="secondary">{integration.category}</Badge>
                        {integration.configured ? <Badge variant="outline">configured</Badge> : null}
                    </div>
                    <p className="text-sm text-muted-foreground">{integration.description}</p>
                    <p className="text-xs text-muted-foreground">
                        Provider: {integration.provider} • Last sync: {integration.lastSync}
                    </p>
                    <p className="text-xs text-muted-foreground">
                        Auth: {integration.authMode} •{" "}
                        {integration.configuredAt ? `Configured ${new Date(integration.configuredAt).toLocaleString()}` : "Not configured"}
                    </p>
                </div>
                <Button size="sm" variant="outline" onClick={handleStatusShift}>
                    Move to {statusCycle[integration.status]}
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
                    value={credential}
                    onChange={(event) => setCredential(event.target.value)}
                    placeholder={
                        authMode === "api-key"
                            ? "API key or token"
                            : authMode === "oauth"
                            ? "Client ID"
                            : "Webhook signature"
                    }
                />
                <Input
                    value={endpoint}
                    onChange={(event) => setEndpoint(event.target.value)}
                    placeholder={
                        authMode === "webhook"
                            ? "Webhook URL"
                            : authMode === "oauth"
                            ? "Audience or portal ID"
                            : "Optional endpoint override"
                    }
                />
            </div>

            <div className="mt-3 flex justify-end">
                <Button size="sm" onClick={handleSave}>
                    Save Credentials
                </Button>
            </div>
        </div>
    );
}

const IntegrationsPage = () => {
    const { workspace, saveIntegrationConfiguration, updateIntegrationStatus } = useRominoWorkspace();
    const connectedCount = workspace.integrations.filter((item) => item.status === "connected").length;
    const degradedCount = workspace.integrations.filter((item) => item.status === "degraded").length;

    return (
        <div className="space-y-6">
            <div>
                <h1 className="text-3xl font-bold">Integrations</h1>
                <p className="text-muted-foreground mt-1">
                    Connect commercial, product, and support systems so Romino can detect risk before a ticket exists
                </p>
            </div>

            <div className="grid gap-4 md:grid-cols-3">
                <Card>
                    <CardHeader className="pb-3">
                        <CardTitle className="text-sm font-medium">Connected Sources</CardTitle>
                    </CardHeader>
                    <CardContent>
                        <div className="text-2xl font-bold">{connectedCount}</div>
                        <p className="text-xs text-muted-foreground mt-1">Actively feeding the signal engine</p>
                    </CardContent>
                </Card>
                <Card>
                    <CardHeader className="pb-3">
                        <CardTitle className="text-sm font-medium">Degraded Sources</CardTitle>
                    </CardHeader>
                    <CardContent>
                        <div className="text-2xl font-bold">{degradedCount}</div>
                        <p className="text-xs text-muted-foreground mt-1">Need attention before signal quality drops</p>
                    </CardContent>
                </Card>
                <Card>
                    <CardHeader className="pb-3">
                        <CardTitle className="text-sm font-medium">Configured Providers</CardTitle>
                    </CardHeader>
                    <CardContent>
                        <div className="text-2xl font-bold">
                            {workspace.integrations.filter((item) => item.configured).length}
                        </div>
                        <p className="text-xs text-muted-foreground mt-1">Credentialed and ready for live data flow</p>
                    </CardContent>
                </Card>
            </div>

            <Card>
                <CardHeader>
                    <CardTitle>Source Catalog</CardTitle>
                    <CardDescription>
                        Integration credentials are persisted server-side and only surfaced here as configuration state
                    </CardDescription>
                </CardHeader>
                <CardContent className="space-y-4">
                    {workspace.integrations.map((integration) => (
                        <IntegrationCard
                            key={integration.id}
                            integration={integration}
                            onConfigure={saveIntegrationConfiguration}
                            onStatusShift={updateIntegrationStatus}
                        />
                    ))}
                </CardContent>
            </Card>
        </div>
    );
};

export default IntegrationsPage;
