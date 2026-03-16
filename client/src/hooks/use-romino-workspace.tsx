"use client";

import {
    createContext,
    type Dispatch,
    ReactNode,
    type SetStateAction,
    startTransition,
    useContext,
    useEffect,
    useMemo,
    useState,
} from "react";
import {
    getDefaultWorkspaceState,
    PlaybookApprovalPolicy,
    PlaybookStep,
    ProviderAuthMode,
    SignalStatus,
    WorkspaceState,
} from "@/lib/romino-state";

interface PlaybookMutationInput {
    name: string;
    trigger: string;
    riskLevel: "low" | "medium" | "high";
    approvalPolicy: PlaybookApprovalPolicy;
    successMetric: string;
    enabled: boolean;
    steps: Array<Pick<PlaybookStep, "type" | "target" | "config">>;
}

export interface OperationalReport {
    generatedAt: string;
    security: {
        recentSecurityEvents: number;
        providerConfigsTracked: number;
    };
    approvals: {
        pending: number;
        overdue: number;
        escalated: number;
        averageReminderCount: number;
    };
    scheduler: {
        status: string;
        lastStartedAt: string;
        lastRunAt: string;
        nextRunAt: string;
        runCount: number;
        retryCount: number;
        lockedAt: string;
        lockedBy: string;
        lastError: string;
    };
    auditTrail: Array<{
        id: string;
        actor: string;
        action: string;
        target: string;
        detail: string;
        createdAt: string;
    }>;
    snapshots: Array<{
        id: string;
        createdAt: string;
        payload: string;
    }>;
    jobs: Array<{
        id: string;
        name: string;
        status: string;
        nextRunAt: string;
        runCount: number;
        retryCount: number;
        lockedBy: string;
    }>;
}

interface RominoWorkspaceContextValue {
    workspace: WorkspaceState;
    isLoading: boolean;
    refreshWorkspace: () => Promise<WorkspaceState>;
    fetchOperationalReport: () => Promise<OperationalReport>;
    updateSignalStatus: (signalId: string, status: SignalStatus) => Promise<string | undefined>;
    updateIntegrationStatus: (
        integrationId: string,
        status: "connected" | "disconnected" | "degraded",
    ) => Promise<string | undefined>;
    saveIntegrationConfiguration: (
        integrationId: string,
        authMode: ProviderAuthMode,
        values: Record<string, string>,
    ) => Promise<string | undefined>;
    createPlaybook: (input: PlaybookMutationInput) => Promise<string | undefined>;
    updatePlaybook: (playbookId: string, input: PlaybookMutationInput) => Promise<string | undefined>;
    deletePlaybook: (playbookId: string) => Promise<string | undefined>;
    togglePlaybook: (playbookId: string, enabled: boolean) => Promise<string | undefined>;
    executePlaybook: (playbookId: string) => Promise<string | undefined>;
    requestPlaybookApproval: (playbookId: string) => Promise<string | undefined>;
    reassignPlaybookApproval: (approvalId: string, assignee: string) => Promise<string | undefined>;
    sendPlaybookApprovalReminder: (approvalId: string) => Promise<string | undefined>;
    reviewPlaybookApproval: (
        approvalId: string,
        decision: "approved" | "rejected",
    ) => Promise<string | undefined>;
    saveConnectorConfiguration: (
        connectorId: string,
        authMode: ProviderAuthMode,
        values: Record<string, string>,
    ) => Promise<string | undefined>;
    executeConnector: (connectorId: string) => Promise<string | undefined>;
    triggerRecovery: (userId: string) => Promise<string | undefined>;
    runAgentCycle: () => Promise<string | undefined>;
    runOperationalSweep: () => Promise<string | undefined>;
    updateSettingsSection: (
        section: "general" | "ai" | "notifications",
        values: Record<string, unknown>,
    ) => Promise<string | undefined>;
    rotateProviderSecrets: () => Promise<string | undefined>;
    addTeamMember: (email: string) => Promise<string | undefined>;
    removeTeamMember: (email: string) => Promise<string | undefined>;
    markNotificationRead: (notificationId: string) => Promise<string | undefined>;
}

const RominoWorkspaceContext = createContext<RominoWorkspaceContextValue | undefined>(undefined);

async function requestJson<T>(input: RequestInfo, init?: RequestInit) {
    const response = await fetch(input, {
        ...init,
        headers: {
            "Content-Type": "application/json",
            ...(init?.headers ?? {}),
        },
        credentials: "include",
        cache: "no-store",
    });

    const payload = await response.json();

    if (!response.ok) {
        throw new Error(payload.error ?? "Request failed.");
    }

    return payload as T;
}

function syncWorkspaceState(
    setWorkspace: Dispatch<SetStateAction<WorkspaceState>>,
    workspace: WorkspaceState,
) {
    startTransition(() => {
        setWorkspace(workspace);
    });
}

export function RominoWorkspaceProvider({ children }: { children: ReactNode }) {
    const [workspace, setWorkspace] = useState<WorkspaceState>(getDefaultWorkspaceState);
    const [isLoading, setIsLoading] = useState(true);

    const refreshWorkspace = async () => {
        const payload = await requestJson<{ workspace: WorkspaceState }>("/api/workspace", {
            method: "GET",
        });

        startTransition(() => {
            setWorkspace(payload.workspace);
            setIsLoading(false);
        });

        return payload.workspace;
    };

    const fetchOperationalReport = async () => {
        const payload = await requestJson<{ report: OperationalReport }>("/api/workspace/reports/operations", {
            method: "GET",
        });

        return payload.report;
    };

    useEffect(() => {
        refreshWorkspace().catch(() => {
            setIsLoading(false);
        });
    }, []);

    const updateSignalStatus = async (signalId: string, status: SignalStatus) => {
        const payload = await requestJson<{ workspace: WorkspaceState; message?: string }>(
            `/api/workspace/signals/${signalId}`,
            {
                method: "PATCH",
                body: JSON.stringify({ status }),
            },
        );

        syncWorkspaceState(setWorkspace, payload.workspace);

        return payload.message;
    };

    const triggerRecovery = async (userId: string) => {
        const payload = await requestJson<{ workspace: WorkspaceState; message?: string }>(
            `/api/workspace/users/${userId}/recover`,
            {
                method: "POST",
            },
        );

        syncWorkspaceState(setWorkspace, payload.workspace);

        return payload.message;
    };

    const updateIntegrationStatus = async (
        integrationId: string,
        status: "connected" | "disconnected" | "degraded",
    ) => {
        const payload = await requestJson<{ workspace: WorkspaceState; message?: string }>(
            `/api/workspace/integrations/${integrationId}`,
            {
                method: "PATCH",
                body: JSON.stringify({ status }),
            },
        );

        syncWorkspaceState(setWorkspace, payload.workspace);

        return payload.message;
    };

    const saveIntegrationConfiguration = async (
        integrationId: string,
        authMode: ProviderAuthMode,
        values: Record<string, string>,
    ) => {
        const payload = await requestJson<{ workspace: WorkspaceState; message?: string }>(
            `/api/workspace/integrations/${integrationId}/config`,
            {
                method: "PATCH",
                body: JSON.stringify({ authMode, values }),
            },
        );

        syncWorkspaceState(setWorkspace, payload.workspace);

        return payload.message;
    };

    const createPlaybook = async (input: PlaybookMutationInput) => {
        const payload = await requestJson<{ workspace: WorkspaceState; message?: string }>(
            "/api/workspace/playbooks",
            {
                method: "POST",
                body: JSON.stringify(input),
            },
        );

        syncWorkspaceState(setWorkspace, payload.workspace);

        return payload.message;
    };

    const updatePlaybook = async (playbookId: string, input: PlaybookMutationInput) => {
        const payload = await requestJson<{ workspace: WorkspaceState; message?: string }>(
            `/api/workspace/playbooks/${playbookId}`,
            {
                method: "PATCH",
                body: JSON.stringify(input),
            },
        );

        syncWorkspaceState(setWorkspace, payload.workspace);

        return payload.message;
    };

    const deletePlaybook = async (playbookId: string) => {
        const payload = await requestJson<{ workspace: WorkspaceState; message?: string }>(
            `/api/workspace/playbooks/${playbookId}`,
            {
                method: "DELETE",
            },
        );

        syncWorkspaceState(setWorkspace, payload.workspace);

        return payload.message;
    };

    const togglePlaybook = async (playbookId: string, enabled: boolean) => {
        const playbook = workspace.playbooks.find((item) => item.id === playbookId);

        if (!playbook) {
            throw new Error("Playbook not found.");
        }

        return updatePlaybook(playbookId, {
            name: playbook.name,
            trigger: playbook.trigger,
            riskLevel: playbook.riskLevel,
            approvalPolicy: playbook.approvalPolicy,
            successMetric: playbook.successMetric,
            enabled,
            steps: playbook.steps.map((step) => ({
                type: step.type,
                target: step.target,
                config: step.config,
            })),
        });
    };

    const executePlaybook = async (playbookId: string) => {
        const payload = await requestJson<{ workspace: WorkspaceState; message?: string }>(
            `/api/workspace/playbooks/${playbookId}`,
            {
                method: "POST",
            },
        );

        syncWorkspaceState(setWorkspace, payload.workspace);

        return payload.message;
    };

    const requestPlaybookApproval = async (playbookId: string) => {
        const payload = await requestJson<{ workspace: WorkspaceState; message?: string }>(
            `/api/workspace/playbooks/${playbookId}/approval`,
            {
                method: "POST",
            },
        );

        syncWorkspaceState(setWorkspace, payload.workspace);

        return payload.message;
    };

    const reviewPlaybookApproval = async (
        approvalId: string,
        decision: "approved" | "rejected",
    ) => {
        const payload = await requestJson<{ workspace: WorkspaceState; message?: string }>(
            `/api/workspace/approvals/${approvalId}`,
            {
                method: "PATCH",
                body: JSON.stringify({ decision }),
            },
        );

        syncWorkspaceState(setWorkspace, payload.workspace);

        return payload.message;
    };

    const reassignPlaybookApproval = async (approvalId: string, assignee: string) => {
        const payload = await requestJson<{ workspace: WorkspaceState; message?: string }>(
            `/api/workspace/approvals/${approvalId}/assignee`,
            {
                method: "PATCH",
                body: JSON.stringify({ assignee }),
            },
        );

        syncWorkspaceState(setWorkspace, payload.workspace);

        return payload.message;
    };

    const sendPlaybookApprovalReminder = async (approvalId: string) => {
        const payload = await requestJson<{ workspace: WorkspaceState; message?: string }>(
            `/api/workspace/approvals/${approvalId}/remind`,
            {
                method: "POST",
            },
        );

        syncWorkspaceState(setWorkspace, payload.workspace);

        return payload.message;
    };

    const saveConnectorConfiguration = async (
        connectorId: string,
        authMode: ProviderAuthMode,
        values: Record<string, string>,
    ) => {
        const payload = await requestJson<{ workspace: WorkspaceState; message?: string }>(
            `/api/workspace/connectors/${connectorId}/config`,
            {
                method: "PATCH",
                body: JSON.stringify({ authMode, values }),
            },
        );

        syncWorkspaceState(setWorkspace, payload.workspace);

        return payload.message;
    };

    const executeConnector = async (connectorId: string) => {
        const payload = await requestJson<{ workspace: WorkspaceState; message?: string }>(
            `/api/workspace/connectors/${connectorId}`,
            {
                method: "POST",
            },
        );

        syncWorkspaceState(setWorkspace, payload.workspace);

        return payload.message;
    };

    const runAgentCycle = async () => {
        const payload = await requestJson<{ workspace: WorkspaceState; message?: string }>(
            "/api/workspace/agent",
            {
                method: "POST",
            },
        );

        syncWorkspaceState(setWorkspace, payload.workspace);

        return payload.message;
    };

    const rotateProviderSecrets = async () => {
        const payload = await requestJson<{ workspace: WorkspaceState; message?: string }>(
            "/api/workspace/security/rotate-secrets",
            {
                method: "POST",
            },
        );

        syncWorkspaceState(setWorkspace, payload.workspace);

        return payload.message;
    };

    const runOperationalSweep = async () => {
        const payload = await requestJson<{ workspace: WorkspaceState; message?: string }>(
            "/api/workspace/operations/sweep",
            {
                method: "POST",
            },
        );

        syncWorkspaceState(setWorkspace, payload.workspace);

        return payload.message;
    };

    const updateSettingsSection = async (
        section: "general" | "ai" | "notifications",
        values: Record<string, unknown>,
    ) => {
        const payload = await requestJson<{ workspace: WorkspaceState; message?: string }>(
            `/api/workspace/settings/${section}`,
            {
                method: "PATCH",
                body: JSON.stringify({ values }),
            },
        );

        syncWorkspaceState(setWorkspace, payload.workspace);

        return payload.message;
    };

    const addTeamMember = async (email: string) => {
        const payload = await requestJson<{ workspace: WorkspaceState; message?: string }>(
            "/api/workspace/team",
            {
                method: "POST",
                body: JSON.stringify({ email }),
            },
        );

        syncWorkspaceState(setWorkspace, payload.workspace);

        return payload.message;
    };

    const removeTeamMember = async (email: string) => {
        const payload = await requestJson<{ workspace: WorkspaceState; message?: string }>(
            "/api/workspace/team",
            {
                method: "DELETE",
                body: JSON.stringify({ email }),
            },
        );

        syncWorkspaceState(setWorkspace, payload.workspace);

        return payload.message;
    };

    const markNotificationRead = async (notificationId: string) => {
        const payload = await requestJson<{ workspace: WorkspaceState; message?: string }>(
            `/api/workspace/notifications/${notificationId}`,
            {
                method: "PATCH",
            },
        );

        syncWorkspaceState(setWorkspace, payload.workspace);

        return payload.message;
    };

    const value = useMemo(
        () => ({
            workspace,
            isLoading,
            refreshWorkspace,
            fetchOperationalReport,
            updateSignalStatus,
            updateIntegrationStatus,
            saveIntegrationConfiguration,
            createPlaybook,
            updatePlaybook,
            deletePlaybook,
            togglePlaybook,
            executePlaybook,
            requestPlaybookApproval,
            reassignPlaybookApproval,
            sendPlaybookApprovalReminder,
            reviewPlaybookApproval,
            saveConnectorConfiguration,
            executeConnector,
            triggerRecovery,
            runAgentCycle,
            runOperationalSweep,
            updateSettingsSection,
            rotateProviderSecrets,
            addTeamMember,
            removeTeamMember,
            markNotificationRead,
        }),
        [
            workspace,
            isLoading,
            refreshWorkspace,
            fetchOperationalReport,
            updateSignalStatus,
            updateIntegrationStatus,
            saveIntegrationConfiguration,
            createPlaybook,
            updatePlaybook,
            deletePlaybook,
            togglePlaybook,
            executePlaybook,
            requestPlaybookApproval,
            reassignPlaybookApproval,
            sendPlaybookApprovalReminder,
            reviewPlaybookApproval,
            saveConnectorConfiguration,
            executeConnector,
            triggerRecovery,
            runAgentCycle,
            runOperationalSweep,
            updateSettingsSection,
            rotateProviderSecrets,
            addTeamMember,
            removeTeamMember,
            markNotificationRead,
        ],
    );

    return (
        <RominoWorkspaceContext.Provider value={value}>
            {children}
        </RominoWorkspaceContext.Provider>
    );
}

export function useRominoWorkspace() {
    const context = useContext(RominoWorkspaceContext);

    if (!context) {
        throw new Error("useRominoWorkspace must be used within a RominoWorkspaceProvider");
    }

    return context;
}
