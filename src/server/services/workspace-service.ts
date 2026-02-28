import {
    ApprovalRequestStatus,
    PlaybookApprovalPolicy,
    PlaybookStep,
    ProviderAuthMode,
    SignalStatus,
    WorkspaceState,
} from "@/lib/romino-state";
import { WorkspaceRepositoryContract } from "@/server/core/contracts";
import { ApplicationError, ConflictError, NotFoundError } from "@/server/core/errors";
import { AIOrchestrator } from "@/server/services/ai/ai-orchestrator";
import { AuditService } from "@/server/services/audit-service";
import { ConnectorExecutionService } from "@/server/services/connector-execution-service";
import { SecretCipherService } from "@/server/services/secret-cipher-service";
import {
    applySignalStatus,
    recalculateAgentInsight,
    runAutonomousAgent,
    triggerRecovery,
} from "@/lib/romino-agent";

function createRecordId(prefix: string) {
    return `${prefix}-${Math.random().toString(16).slice(2, 8).toUpperCase()}`;
}

export class WorkspaceService {
    constructor(
        private readonly workspaceRepository: WorkspaceRepositoryContract,
        private readonly auditService: AuditService,
        private readonly aiOrchestrator: AIOrchestrator,
        private readonly connectorExecutionService: ConnectorExecutionService,
        private readonly secretCipherService: SecretCipherService,
    ) {}

    private sanitizeConfig(values: Record<string, string>) {
        return Object.fromEntries(
            Object.entries(values)
                .map(([key, value]) => [key, value.trim()])
                .filter(([, value]) => value.length > 0),
        );
    }

    private async getDecryptedProviderConfig(
        targetType: "integration" | "connector",
        targetId: string,
    ) {
        const config = await this.workspaceRepository.findProviderConfig(targetType, targetId);
        if (!config) {
            return null;
        }

        if (this.secretCipherService.recordNeedsRotation(config.config)) {
            const rotatedConfig = this.secretCipherService.rotateRecord(config.config);
            await this.workspaceRepository.databaseTransaction(async (database) => {
                const targetRecord = database.providerConfigs.find((record) => record.id === config.id);
                if (targetRecord) {
                    targetRecord.config = rotatedConfig;
                    targetRecord.updatedAt = new Date().toISOString();
                }
                return null;
            });
            config.config = rotatedConfig;
        }

        return {
            ...config,
            config: this.secretCipherService.decryptRecord(config.config),
        };
    }

    private addMinutes(timestamp: string, minutes: number) {
        return new Date(new Date(timestamp).getTime() + minutes * 60 * 1000).toISOString();
    }

    private resolveApprovalRouting(workspace: WorkspaceState, approvalPolicy: PlaybookApprovalPolicy) {
        if (approvalPolicy === "admin-approval") {
            const admin = workspace.settings.general.email.toLowerCase();
            return {
                assignedTo: admin,
                escalationTarget: admin,
                dueInMinutes: 15,
                escalateInMinutes: 30,
            };
        }

        const firstTeammate =
            workspace.settings.team[0]?.toLowerCase() ??
            workspace.settings.general.email.toLowerCase();

        return {
            assignedTo: firstTeammate,
            escalationTarget: workspace.settings.general.email.toLowerCase(),
            dueInMinutes: 20,
            escalateInMinutes: 40,
        };
    }

    private refreshApprovalEscalations(workspace: WorkspaceState) {
        const now = new Date();
        const newlyEscalated = workspace.approvals.filter(
            (approval) =>
                approval.status === "pending" &&
                !approval.escalated &&
                new Date(approval.escalatesAt).getTime() <= now.getTime(),
        );

        if (newlyEscalated.length === 0) {
            return;
        }

        newlyEscalated.forEach((approval) => {
            approval.escalated = true;
            approval.assignedTo = approval.escalationTarget;
            approval.decisionNote = `${approval.decisionNote} Escalated to ${approval.escalationTarget}.`;
            workspace.notifications.unshift({
                id: createRecordId("NOTIF"),
                title: "Approval escalated",
                body: `${approval.playbookName} exceeded its approval SLA and was escalated to ${approval.escalationTarget}.`,
                severity: "warning",
                read: false,
                createdAt: new Date().toISOString(),
            });
            workspace.activities.unshift({
                id: createRecordId("ACT"),
                type: "action",
                message: `Escalated approval for playbook: ${approval.playbookName}`,
                user: "romino.ai",
                time: "just now",
                createdAt: new Date().toISOString(),
            });
        });
    }

    private createApproval(
        workspace: WorkspaceState,
        playbookId: string,
        playbookName: string,
        approvalPolicy: PlaybookApprovalPolicy,
        actor: string,
        note: string,
    ) {
        const existing = workspace.approvals.find(
            (item) => item.playbookId === playbookId && item.status === "pending",
        );

        if (existing) {
            throw new ConflictError("There is already a pending approval for this playbook.");
        }

        const requestedAt = new Date().toISOString();
        const routing = this.resolveApprovalRouting(workspace, approvalPolicy);

        workspace.approvals.unshift({
            id: createRecordId("APR"),
            playbookId,
            playbookName,
            status: "pending",
            requestedBy: actor,
            assignedTo: routing.assignedTo,
            escalationTarget: routing.escalationTarget,
            requestedAt,
            dueAt: this.addMinutes(requestedAt, routing.dueInMinutes),
            escalatesAt: this.addMinutes(requestedAt, routing.escalateInMinutes),
            escalated: false,
            decisionNote: note,
        });
    }

    private async enrichWorkspace(workspace: WorkspaceState) {
        const aiBrief = await this.aiOrchestrator.generateOperatorBrief(workspace);
        recalculateAgentInsight(workspace);
        workspace.agentInsight = {
            ...workspace.agentInsight,
            headline: aiBrief.headline,
            summary: aiBrief.rationale,
        };
        workspace.updatedAt = new Date().toISOString();
    }

    private async persist(workspace: WorkspaceState) {
        await this.enrichWorkspace(workspace);
        await this.workspaceRepository.saveWorkspace(workspace);
    }

    async getWorkspace() {
        const { workspace } = await this.workspaceRepository.transaction(async (currentWorkspace) => {
            this.refreshApprovalEscalations(currentWorkspace);
            await this.enrichWorkspace(currentWorkspace);
            return null;
        });
        return workspace;
    }

    async updateSignal(signalId: string, status: SignalStatus, actor: string) {
        const { workspace } = await this.workspaceRepository.transaction(async (currentWorkspace) => {
            const signal = currentWorkspace.signals.find((item) => item.id === signalId);

            if (!signal) {
                throw new NotFoundError("Signal not found.");
            }

            applySignalStatus(currentWorkspace, signalId, status, actor);
            await this.enrichWorkspace(currentWorkspace);
            return null;
        });
        await this.auditService.record({
            actor,
            action: "workspace.signal.update",
            target: signalId,
            detail: `Signal moved to ${status}.`,
        });

        return {
            workspace,
            message:
                status === "resolved"
                    ? `Signal ${signalId} marked as resolved.`
                    : `Signal ${signalId} moved to ${status}.`,
        };
    }

    async triggerRecovery(userId: string, actor: string) {
        const { workspace } = await this.workspaceRepository.transaction(async (currentWorkspace) => {
            triggerRecovery(currentWorkspace, userId);
            await this.enrichWorkspace(currentWorkspace);
            return null;
        });
        await this.auditService.record({
            actor,
            action: "workspace.recovery.trigger",
            target: userId,
            detail: "Retention playbook triggered.",
        });

        return {
            workspace,
            message: "Retention playbook triggered for this customer.",
        };
    }

    async runAgentCycle(actor: string) {
        const { workspace, result } = await this.workspaceRepository.transaction(async (currentWorkspace) => {
            this.refreshApprovalEscalations(currentWorkspace);
            const commandResult = runAutonomousAgent(currentWorkspace);
            await this.enrichWorkspace(currentWorkspace);
            return commandResult;
        });
        await this.auditService.record({
            actor,
            action: "agent.cycle.run",
            target: "workspace",
            detail: result.message,
        });

        return {
            workspace,
            message: result.message,
        };
    }

    async updateSettings(
        section: "general" | "ai" | "notifications",
        values: Record<string, unknown>,
        actor: string,
    ) {
        const { workspace } = await this.workspaceRepository.transaction(async (currentWorkspace) => {
            currentWorkspace.settings = {
                ...currentWorkspace.settings,
                [section]: {
                    ...currentWorkspace.settings[section],
                    ...values,
                },
            };
            await this.enrichWorkspace(currentWorkspace);
            return null;
        });
        await this.auditService.record({
            actor,
            action: "workspace.settings.update",
            target: section,
            detail: `Updated ${section} settings.`,
        });

        return {
            workspace,
            message: `${section} settings saved.`,
        };
    }

    async addTeamMember(email: string, actor: string) {
        const normalizedEmail = email.trim().toLowerCase();
        const { workspace } = await this.workspaceRepository.transaction(async (currentWorkspace) => {
            if (currentWorkspace.settings.team.includes(normalizedEmail)) {
                throw new ConflictError("That teammate is already in the workspace.");
            }

            currentWorkspace.settings.team = [...currentWorkspace.settings.team, normalizedEmail];
            await this.enrichWorkspace(currentWorkspace);
            return null;
        });
        await this.auditService.record({
            actor,
            action: "workspace.team.add",
            target: normalizedEmail,
            detail: "Team member added.",
        });

        return {
            workspace,
            message: "Team invite added to the workspace roster.",
        };
    }

    async removeTeamMember(email: string, actor: string) {
        const normalizedEmail = email.trim().toLowerCase();
        const { workspace } = await this.workspaceRepository.transaction(async (currentWorkspace) => {
            currentWorkspace.settings.team = currentWorkspace.settings.team.filter((member) => member !== normalizedEmail);
            await this.enrichWorkspace(currentWorkspace);
            return null;
        });
        await this.auditService.record({
            actor,
            action: "workspace.team.remove",
            target: normalizedEmail,
            detail: "Team member removed.",
        });

        return {
            workspace,
            message: "Team member removed.",
        };
    }

    async markNotificationRead(notificationId: string, actor: string) {
        const { workspace } = await this.workspaceRepository.transaction(async (currentWorkspace) => {
            const notification = currentWorkspace.notifications.find((item) => item.id === notificationId);

            if (!notification) {
                throw new NotFoundError("Notification not found.");
            }

            notification.read = true;
            await this.enrichWorkspace(currentWorkspace);
            return null;
        });
        await this.auditService.record({
            actor,
            action: "workspace.notification.read",
            target: notificationId,
            detail: "Notification marked as read.",
        });

        return {
            workspace,
            message: "Notification marked as read.",
        };
    }

    async setIntegrationStatus(
        integrationId: string,
        status: "connected" | "disconnected" | "degraded",
        actor: string,
    ) {
        const { workspace } = await this.workspaceRepository.transaction(async (currentWorkspace) => {
            const integration = currentWorkspace.integrations.find((item) => item.id === integrationId);

            if (!integration) {
                throw new NotFoundError("Integration not found.");
            }

            integration.status = status;
            integration.lastSync = status === "connected" ? "just now" : integration.lastSync;
            integration.webhookEnabled = status === "connected";
            await this.enrichWorkspace(currentWorkspace);
            return null;
        });

        await this.auditService.record({
            actor,
            action: "workspace.integration.update",
            target: integrationId,
            detail: `Integration moved to ${status}.`,
        });

        return {
            workspace,
            message: `Integration ${integrationId} moved to ${status}.`,
        };
    }

    async configureIntegration(
        integrationId: string,
        authMode: ProviderAuthMode,
        values: Record<string, string>,
        actor: string,
    ) {
        const sanitizedValues = this.sanitizeConfig(values);

        if (Object.keys(sanitizedValues).length === 0) {
            throw new ApplicationError("At least one configuration value is required.");
        }

        const now = new Date().toISOString();
        const { workspace } = await this.workspaceRepository.databaseTransaction(async (database) => {
            const integration = database.workspace.integrations.find((item) => item.id === integrationId);

            if (!integration) {
                throw new NotFoundError("Integration not found.");
            }

            integration.authMode = authMode;
            integration.configured = true;
            integration.configuredAt = now;
            integration.status = "connected";
            integration.lastSync = "just now";
            integration.webhookEnabled = authMode === "webhook";

            const existingRecord = database.providerConfigs.find(
                (record) => record.targetType === "integration" && record.targetId === integrationId,
            );

            if (existingRecord) {
                existingRecord.authMode = authMode;
                existingRecord.config = this.secretCipherService.encryptRecord(sanitizedValues);
                existingRecord.updatedAt = now;
                existingRecord.configuredAt = existingRecord.configuredAt || now;
            } else {
                database.providerConfigs.push({
                    id: createRecordId("CFG"),
                    targetType: "integration",
                    targetId: integrationId,
                    authMode,
                    config: this.secretCipherService.encryptRecord(sanitizedValues),
                    configuredAt: now,
                    updatedAt: now,
                });
            }

            await this.enrichWorkspace(database.workspace);
            return null;
        });

        await this.auditService.record({
            actor,
            action: "workspace.integration.configure",
            target: integrationId,
            detail: `Integration configured via ${authMode}.`,
        });

        return {
            workspace,
            message: "Integration credentials saved.",
        };
    }

    async setPlaybookEnabled(playbookId: string, enabled: boolean, actor: string) {
        const { workspace } = await this.workspaceRepository.transaction(async (currentWorkspace) => {
            const playbook = currentWorkspace.playbooks.find((item) => item.id === playbookId);

            if (!playbook) {
                throw new NotFoundError("Playbook not found.");
            }

            playbook.enabled = enabled;
            await this.enrichWorkspace(currentWorkspace);
            return null;
        });

        await this.auditService.record({
            actor,
            action: "workspace.playbook.toggle",
            target: playbookId,
            detail: enabled ? "Playbook enabled." : "Playbook disabled.",
        });

        return {
            workspace,
            message: enabled ? "Playbook enabled." : "Playbook disabled.",
        };
    }

    async createPlaybook(
        input: {
            name: string;
            trigger: string;
            riskLevel: "low" | "medium" | "high";
            approvalPolicy: PlaybookApprovalPolicy;
            successMetric: string;
            enabled: boolean;
            steps: Array<Pick<PlaybookStep, "type" | "target" | "config">>;
        },
        actor: string,
    ) {
        const name = input.name.trim();
        const trigger = input.trigger.trim();
        const successMetric = input.successMetric.trim();

        if (!name || !trigger || !successMetric) {
            throw new ApplicationError("Name, trigger, and success metric are required.");
        }

        if (input.steps.length === 0) {
            throw new ApplicationError("At least one playbook step is required.");
        }

        const { workspace, result } = await this.workspaceRepository.transaction(async (currentWorkspace) => {
            const playbookId = createRecordId("PB");
            const steps = input.steps.map((step) => ({
                id: createRecordId("PBS"),
                type: step.type,
                target: step.target.trim(),
                config: step.config.trim(),
            }));

            currentWorkspace.playbooks.unshift({
                id: playbookId,
                name,
                trigger,
                enabled: input.enabled,
                riskLevel: input.riskLevel,
                approvalPolicy: input.approvalPolicy,
                successMetric,
                lastRun: "never",
                steps,
            });
            currentWorkspace.activities.unshift({
                id: createRecordId("ACT"),
                type: "action",
                message: `Created playbook: ${name}`,
                user: actor,
                time: "just now",
                createdAt: new Date().toISOString(),
            });
            await this.enrichWorkspace(currentWorkspace);
            return { playbookId };
        });

        await this.auditService.record({
            actor,
            action: "workspace.playbook.create",
            target: result.playbookId,
            detail: `Playbook ${name} created.`,
        });

        return {
            workspace,
            message: "Playbook created.",
        };
    }

    async updatePlaybook(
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
        actor: string,
    ) {
        const name = input.name.trim();
        const trigger = input.trigger.trim();
        const successMetric = input.successMetric.trim();

        if (!name || !trigger || !successMetric) {
            throw new ApplicationError("Name, trigger, and success metric are required.");
        }

        if (input.steps.length === 0) {
            throw new ApplicationError("At least one playbook step is required.");
        }

        const { workspace } = await this.workspaceRepository.transaction(async (currentWorkspace) => {
            const playbook = currentWorkspace.playbooks.find((item) => item.id === playbookId);

            if (!playbook) {
                throw new NotFoundError("Playbook not found.");
            }

            playbook.name = name;
            playbook.trigger = trigger;
            playbook.enabled = input.enabled;
            playbook.riskLevel = input.riskLevel;
            playbook.approvalPolicy = input.approvalPolicy;
            playbook.successMetric = successMetric;
            playbook.steps = input.steps.map((step, index) => ({
                id: playbook.steps[index]?.id ?? createRecordId("PBS"),
                type: step.type,
                target: step.target.trim(),
                config: step.config.trim(),
            }));

            currentWorkspace.activities.unshift({
                id: createRecordId("ACT"),
                type: "optimization",
                message: `Updated playbook: ${playbook.name}`,
                user: actor,
                time: "just now",
                createdAt: new Date().toISOString(),
            });
            await this.enrichWorkspace(currentWorkspace);
            return null;
        });

        await this.auditService.record({
            actor,
            action: "workspace.playbook.update",
            target: playbookId,
            detail: "Playbook updated.",
        });

        return {
            workspace,
            message: "Playbook updated.",
        };
    }

    async deletePlaybook(playbookId: string, actor: string) {
        const { workspace } = await this.workspaceRepository.transaction(async (currentWorkspace) => {
            const playbook = currentWorkspace.playbooks.find((item) => item.id === playbookId);

            if (!playbook) {
                throw new NotFoundError("Playbook not found.");
            }

            currentWorkspace.playbooks = currentWorkspace.playbooks.filter((item) => item.id !== playbookId);
            currentWorkspace.activities.unshift({
                id: createRecordId("ACT"),
                type: "action",
                message: `Removed playbook: ${playbook.name}`,
                user: actor,
                time: "just now",
                createdAt: new Date().toISOString(),
            });
            await this.enrichWorkspace(currentWorkspace);
            return null;
        });

        await this.auditService.record({
            actor,
            action: "workspace.playbook.delete",
            target: playbookId,
            detail: "Playbook deleted.",
        });

        return {
            workspace,
            message: "Playbook deleted.",
        };
    }

    async runPlaybook(playbookId: string, actor: string) {
        return this.runPlaybookAs(playbookId, actor, "operator");
    }

    async runPlaybookAs(
        playbookId: string,
        actor: string,
        actorRole: "admin" | "operator" | "viewer",
    ) {
        let approvalQueued = false;
        const { workspace } = await this.workspaceRepository.transaction(async (currentWorkspace) => {
            const playbook = currentWorkspace.playbooks.find((item) => item.id === playbookId);

            if (!playbook) {
                throw new NotFoundError("Playbook not found.");
            }

            if (!playbook.enabled) {
                throw new ConflictError("Enable the playbook before running it.");
            }

            if (
                playbook.approvalPolicy !== "autonomous" &&
                (actor === "romino.ai" || actorRole !== "admin")
            ) {
                this.createApproval(
                    currentWorkspace,
                    playbook.id,
                    playbook.name,
                    playbook.approvalPolicy,
                    actor,
                    `Requested autonomous execution for ${playbook.name}.`,
                );
                currentWorkspace.activities.unshift({
                    id: createRecordId("ACT"),
                    type: "action",
                    message: `Queued approval for playbook: ${playbook.name}`,
                    user: actor,
                    time: "just now",
                    createdAt: new Date().toISOString(),
                });
                approvalQueued = true;
                await this.enrichWorkspace(currentWorkspace);
                return null;
            }

            playbook.lastRun = "just now";
            currentWorkspace.activities.unshift({
                id: createRecordId("ACT"),
                type: "action",
                message: `Executed playbook: ${playbook.name}`,
                user: actor,
                time: "just now",
                createdAt: new Date().toISOString(),
            });
            await this.enrichWorkspace(currentWorkspace);
            return null;
        });

        await this.auditService.record({
            actor,
            action: approvalQueued ? "workspace.playbook.approval.requested" : "workspace.playbook.run",
            target: playbookId,
            detail: approvalQueued ? "Playbook queued for approval." : "Playbook executed.",
        });

        return {
            workspace,
            message: approvalQueued ? "Approval request queued." : "Playbook executed.",
        };
    }

    async requestPlaybookApproval(playbookId: string, actor: string) {
        const { workspace } = await this.workspaceRepository.transaction(async (currentWorkspace) => {
            const playbook = currentWorkspace.playbooks.find((item) => item.id === playbookId);

            if (!playbook) {
                throw new NotFoundError("Playbook not found.");
            }

            if (playbook.approvalPolicy === "autonomous") {
                throw new ConflictError("This playbook does not require approval.");
            }

            this.createApproval(
                currentWorkspace,
                playbook.id,
                playbook.name,
                playbook.approvalPolicy,
                actor,
                `Manual approval requested for ${playbook.name}.`,
            );
            currentWorkspace.activities.unshift({
                id: createRecordId("ACT"),
                type: "action",
                message: `Approval requested for playbook: ${playbook.name}`,
                user: actor,
                time: "just now",
                createdAt: new Date().toISOString(),
            });
            await this.enrichWorkspace(currentWorkspace);
            return null;
        });

        await this.auditService.record({
            actor,
            action: "workspace.playbook.approval.requested",
            target: playbookId,
            detail: "Playbook approval requested.",
        });

        return {
            workspace,
            message: "Approval request queued.",
        };
    }

    async reviewApprovalRequest(
        approvalId: string,
        decision: ApprovalRequestStatus,
        actor: string,
    ) {
        if (decision !== "approved" && decision !== "rejected") {
            throw new ApplicationError("Invalid approval decision.");
        }

        const { workspace } = await this.workspaceRepository.transaction(async (currentWorkspace) => {
            const approval = currentWorkspace.approvals.find((item) => item.id === approvalId);

            if (!approval) {
                throw new NotFoundError("Approval request not found.");
            }

            if (approval.status !== "pending") {
                throw new ConflictError("This approval request has already been resolved.");
            }

            approval.status = decision;
            approval.reviewedBy = actor;
            approval.reviewedAt = new Date().toISOString();
            approval.decisionNote =
                decision === "approved"
                    ? `${approval.decisionNote} Approved for execution.`
                    : `${approval.decisionNote} Rejected by reviewer.`;

            const playbook = currentWorkspace.playbooks.find((item) => item.id === approval.playbookId);
            if (!playbook) {
                throw new NotFoundError("Playbook not found.");
            }

            if (decision === "approved") {
                playbook.lastRun = "just now";
            }

            currentWorkspace.activities.unshift({
                id: createRecordId("ACT"),
                type: "action",
                message:
                    decision === "approved"
                        ? `Approved playbook: ${playbook.name}`
                        : `Rejected playbook: ${playbook.name}`,
                user: actor,
                time: "just now",
                createdAt: new Date().toISOString(),
            });
            await this.enrichWorkspace(currentWorkspace);
            return null;
        });

        await this.auditService.record({
            actor,
            action: `workspace.playbook.approval.${decision}`,
            target: approvalId,
            detail: `Approval request ${decision}.`,
        });

        return {
            workspace,
            message: decision === "approved" ? "Approval granted and playbook executed." : "Approval request rejected.",
        };
    }

    async configureConnector(
        connectorId: string,
        authMode: ProviderAuthMode,
        values: Record<string, string>,
        actor: string,
    ) {
        const sanitizedValues = this.sanitizeConfig(values);

        if (Object.keys(sanitizedValues).length === 0) {
            throw new ApplicationError("At least one configuration value is required.");
        }

        const now = new Date().toISOString();
        const { workspace } = await this.workspaceRepository.databaseTransaction(async (database) => {
            const connector = database.workspace.connectors.find((item) => item.id === connectorId);

            if (!connector) {
                throw new NotFoundError("Connector not found.");
            }

            connector.authMode = authMode;
            connector.configured = true;
            connector.configuredAt = now;
            connector.status = "ready";

            const existingRecord = database.providerConfigs.find(
                (record) => record.targetType === "connector" && record.targetId === connectorId,
            );

            if (existingRecord) {
                existingRecord.authMode = authMode;
                existingRecord.config = this.secretCipherService.encryptRecord(sanitizedValues);
                existingRecord.updatedAt = now;
                existingRecord.configuredAt = existingRecord.configuredAt || now;
            } else {
                database.providerConfigs.push({
                    id: createRecordId("CFG"),
                    targetType: "connector",
                    targetId: connectorId,
                    authMode,
                    config: this.secretCipherService.encryptRecord(sanitizedValues),
                    configuredAt: now,
                    updatedAt: now,
                });
            }

            await this.enrichWorkspace(database.workspace);
            return null;
        });

        await this.auditService.record({
            actor,
            action: "workspace.connector.configure",
            target: connectorId,
            detail: `Connector configured via ${authMode}.`,
        });

        return {
            workspace,
            message: "Connector configuration saved.",
        };
    }

    async executeConnector(connectorId: string, actor: string) {
        const currentWorkspace = await this.workspaceRepository.getWorkspace();
        const connector = currentWorkspace.connectors.find((item) => item.id === connectorId);

        if (!connector) {
            throw new NotFoundError("Connector not found.");
        }

        const config = await this.getDecryptedProviderConfig("connector", connectorId);
        const execution = await this.connectorExecutionService.execute(connector, actor, config);

        const { workspace } = await this.workspaceRepository.transaction(async (currentWorkspace) => {
            const connector = currentWorkspace.connectors.find((item) => item.id === connectorId);

            if (!connector) {
                throw new NotFoundError("Connector not found.");
            }

            connector.lastExecuted = "just now";
            if (connector.status === "requires-config" && config) {
                connector.status = "ready";
            }
            if (config) {
                connector.configured = true;
                connector.configuredAt = config.configuredAt;
                connector.authMode = config.authMode;
            }

            currentWorkspace.activities.unshift({
                id: createRecordId("ACT"),
                type: "action",
                message: `Executed connector: ${connector.name} (${execution.mode})`,
                user: actor,
                time: "just now",
                createdAt: new Date().toISOString(),
            });
            await this.enrichWorkspace(currentWorkspace);
            return null;
        });

        await this.auditService.record({
            actor,
            action: "workspace.connector.execute",
            target: connectorId,
            detail: execution.detail,
        });

        return {
            workspace,
            message: execution.detail,
        };
    }
}
