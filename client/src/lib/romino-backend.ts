import "server-only";

import { BehaviorEvent, PlaybookApprovalPolicy, PlaybookStep, ProviderAuthMode, SignalStatus } from "@/lib/romino-state";
import { getServerContainer } from "@/server/core/container";

export async function getCurrentUser(sessionToken?: string | null) {
    return getServerContainer().authService.getCurrentUser(sessionToken);
}

export async function loginAccount(email: string, password: string) {
    return getServerContainer().authService.login(email, password);
}

export async function signupAccount(name: string, email: string, password: string) {
    return getServerContainer().authService.signup({ name, email, password });
}

export async function logoutAccount(sessionToken?: string | null) {
    return getServerContainer().authService.logout(sessionToken);
}

export async function getWorkspace() {
    return getServerContainer().workspaceService.getWorkspace();
}

export async function getOperationalReport() {
    return getServerContainer().workspaceService.getOperationalReport();
}

export async function updateSignal(signalId: string, status: SignalStatus, actor = "operator") {
    return getServerContainer().workspaceService.updateSignal(signalId, status, actor);
}

export async function launchRecovery(userId: string, actor = "operator") {
    return getServerContainer().workspaceService.triggerRecovery(userId, actor);
}

export async function runAgentCycle(actor = "romino.ai") {
    return getServerContainer().workspaceService.runAgentCycle(actor);
}

export async function runOperationalSweep(actor = "romino.ai") {
    return getServerContainer().workspaceService.runOperationalSweep(actor);
}

export async function runDueBackgroundJobs(actor = "system.worker") {
    return getServerContainer().workspaceService.runDueBackgroundJobs(actor);
}

export async function updateWorkspaceSettings(
    section: "general" | "ai" | "notifications",
    values: Record<string, unknown>,
    actor = "operator",
) {
    return getServerContainer().workspaceService.updateSettings(section, values, actor);
}

export async function addTeamMember(email: string, actor = "operator") {
    return getServerContainer().workspaceService.addTeamMember(email, actor);
}

export async function removeTeamMember(email: string, actor = "operator") {
    return getServerContainer().workspaceService.removeTeamMember(email, actor);
}

export async function markNotificationRead(notificationId: string, actor = "operator") {
    return getServerContainer().workspaceService.markNotificationRead(notificationId, actor);
}

export async function ingestEvent(event: BehaviorEvent, runAutonomously = true) {
    return getServerContainer().eventIngestionService.ingest(event, { runAutonomously });
}

export async function updateIntegrationStatus(
    integrationId: string,
    status: "connected" | "disconnected" | "degraded",
    actor = "operator",
) {
    return getServerContainer().workspaceService.setIntegrationStatus(integrationId, status, actor);
}

export async function configureIntegration(
    integrationId: string,
    authMode: ProviderAuthMode,
    values: Record<string, string>,
    actor = "operator",
) {
    return getServerContainer().workspaceService.configureIntegration(integrationId, authMode, values, actor);
}

export async function rotateProviderSecrets(actor = "operator") {
    return getServerContainer().workspaceService.rotateProviderSecrets(actor);
}

export async function togglePlaybook(playbookId: string, enabled: boolean, actor = "operator") {
    return getServerContainer().workspaceService.setPlaybookEnabled(playbookId, enabled, actor);
}

export async function createPlaybook(
    input: {
        name: string;
        trigger: string;
        riskLevel: "low" | "medium" | "high";
        approvalPolicy: PlaybookApprovalPolicy;
        successMetric: string;
        enabled: boolean;
        steps: Array<Pick<PlaybookStep, "type" | "target" | "config">>;
    },
    actor = "operator",
) {
    return getServerContainer().workspaceService.createPlaybook(input, actor);
}

export async function updatePlaybook(
    playbookId: string,
    input: {
        name: string;
        trigger: string;
        riskLevel: "low" | "medium" | "high";
        approvalPolicy: PlaybookApprovalPolicy;
        successMetric: string;
        enabled: boolean;
        steps: Array<Pick<PlaybookStep, "type" | "target" | "config">>;
    },
    actor = "operator",
) {
    return getServerContainer().workspaceService.updatePlaybook(playbookId, input, actor);
}

export async function deletePlaybook(playbookId: string, actor = "operator") {
    return getServerContainer().workspaceService.deletePlaybook(playbookId, actor);
}

export async function executePlaybook(
    playbookId: string,
    actor = "operator",
    actorRole: "admin" | "operator" | "viewer" = "operator",
) {
    return getServerContainer().workspaceService.runPlaybookAs(playbookId, actor, actorRole);
}

export async function requestPlaybookApproval(playbookId: string, actor = "operator") {
    return getServerContainer().workspaceService.requestPlaybookApproval(playbookId, actor);
}

export async function reviewPlaybookApproval(
    approvalId: string,
    decision: "approved" | "rejected",
    actor = "operator",
) {
    return getServerContainer().workspaceService.reviewApprovalRequest(approvalId, decision, actor);
}

export async function reassignPlaybookApproval(
    approvalId: string,
    assignee: string,
    actor = "operator",
) {
    return getServerContainer().workspaceService.reassignApprovalRequest(approvalId, assignee, actor);
}

export async function sendPlaybookApprovalReminder(
    approvalId: string,
    actor = "operator",
) {
    return getServerContainer().workspaceService.sendApprovalReminder(approvalId, actor);
}

export async function configureConnector(
    connectorId: string,
    authMode: ProviderAuthMode,
    values: Record<string, string>,
    actor = "operator",
) {
    return getServerContainer().workspaceService.configureConnector(connectorId, authMode, values, actor);
}

export async function executeConnector(connectorId: string, actor = "operator") {
    return getServerContainer().workspaceService.executeConnector(connectorId, actor);
}

export async function recordConnectorReceipt(
    connectorId: string,
    input: {
        status: "delivered" | "failed";
        externalId?: string;
        detail?: string;
    },
    actor = "system.connector",
) {
    return getServerContainer().workspaceService.recordConnectorReceipt(connectorId, input, actor);
}
