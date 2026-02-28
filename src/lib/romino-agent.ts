import {
    BehaviorEvent,
    NotificationItem,
    Signal,
    SignalStatus,
    WorkspaceState,
    buildAutonomousOpportunitySummary,
    deriveWorkspaceMetrics,
    findUserById,
} from "@/lib/romino-state";

function createId(prefix: string) {
    return `${prefix}-${Math.random().toString(16).slice(2, 8).toUpperCase()}`;
}

function toRelativeTime(createdAt: string) {
    const diffMinutes = Math.max(1, Math.round((Date.now() - new Date(createdAt).getTime()) / 60000));

    if (diffMinutes < 60) {
        return `${diffMinutes} min ago`;
    }

    const diffHours = Math.round(diffMinutes / 60);
    if (diffHours < 24) {
        return `${diffHours} hr ago`;
    }

    const diffDays = Math.round(diffHours / 24);
    return `${diffDays} day${diffDays === 1 ? "" : "s"} ago`;
}

function addActivity(
    workspace: WorkspaceState,
    activity: Omit<WorkspaceState["activities"][number], "id" | "time">,
) {
    workspace.activities = [
        {
            ...activity,
            id: createId("ACT"),
            time: toRelativeTime(activity.createdAt),
        },
        ...workspace.activities,
    ].slice(0, 12);
}

function addNotification(
    workspace: WorkspaceState,
    notification: Omit<NotificationItem, "id" | "read" | "createdAt">,
) {
    workspace.notifications = [
        {
            ...notification,
            id: createId("NOTIF"),
            read: false,
            createdAt: new Date().toISOString(),
        },
        ...workspace.notifications,
    ].slice(0, 12);
}

function updateDailyMetrics(
    workspace: WorkspaceState,
    update: Partial<WorkspaceState["dailyMetrics"][number]>,
) {
    const lastMetric = workspace.dailyMetrics[workspace.dailyMetrics.length - 1];
    if (!lastMetric) {
        return;
    }

    Object.assign(lastMetric, {
        ...lastMetric,
        ...update,
    });
}

export function recalculateAgentInsight(workspace: WorkspaceState) {
    const metrics = deriveWorkspaceMetrics(workspace);
    const topOpportunities = buildAutonomousOpportunitySummary(workspace);
    const topOpportunity = topOpportunities[0];

    workspace.agentInsight = {
        headline: topOpportunity
            ? `Autonomous priority: ${topOpportunity.customer} needs intervention in ${topOpportunity.title}.`
            : "Queue is stable. Focus shifts to proactive optimization.",
        summary: topOpportunity
            ? `Romino should intervene where friction, contract value, and churn risk overlap. The top queue item is ${topOpportunity.priority.toLowerCase()} priority and should be handled before lower-value noise.`
            : "The backlog is clear enough that the next leverage point is product optimization, not incident response.",
        businessImpact: `The workspace is monitoring ${metrics.monitoredUsers} customers worth $${metrics.totalRevenue.toLocaleString()} in recurring revenue, with ${metrics.atRiskUsers} accounts currently marked at risk.`,
    };
}

export function applySignalStatus(
    workspace: WorkspaceState,
    signalId: string,
    nextStatus: SignalStatus,
    actor: string,
) {
    const signal = workspace.signals.find((item) => item.id === signalId);
    if (!signal) {
        throw new Error("Signal not found.");
    }

    const previousStatus = signal.status;
    const user = findUserById(workspace.users, signal.userId);

    if (!user) {
        throw new Error("Customer record not found.");
    }

    const issueDelta =
        previousStatus !== "resolved" && nextStatus === "resolved"
            ? -1
            : previousStatus === "resolved" && nextStatus !== "resolved"
            ? 1
            : 0;
    const satisfactionDelta =
        nextStatus === "resolved" && previousStatus !== "resolved"
            ? 2
            : nextStatus !== "resolved" && previousStatus === "resolved"
            ? -2
            : 0;

    user.issues = Math.max(0, user.issues + issueDelta);
    user.satisfaction = Math.max(70, Math.min(100, user.satisfaction + satisfactionDelta));
    user.status = user.issues >= 4 ? "at-risk" : user.issues === 0 ? "active" : "idle";
    user.lastSeen = "just now";

    signal.status = nextStatus;
    signal.time = "just now";

    if (nextStatus === "resolved" && previousStatus !== "resolved") {
        addActivity(workspace, {
            type: "resolution",
            message: `Resolved ${signal.type.toLowerCase()} in ${signal.location}`,
            user: user.name,
            createdAt: new Date().toISOString(),
        });
        addNotification(workspace, {
            title: "Resolution completed",
            body: `${user.name}'s ${signal.type.toLowerCase()} signal was resolved by ${actor}.`,
            severity: "info",
        });
        updateDailyMetrics(workspace, {
            resolutions: workspace.dailyMetrics[workspace.dailyMetrics.length - 1].resolutions + 1,
        });
    } else if (nextStatus === "resolving" && previousStatus !== "resolving") {
        addActivity(workspace, {
            type: "action",
            message: `Moved ${signal.id} into active recovery`,
            user: user.name,
            createdAt: new Date().toISOString(),
        });
    }

    recalculateAgentInsight(workspace);
    workspace.updatedAt = new Date().toISOString();
}

export function triggerRecovery(workspace: WorkspaceState, userId: string) {
    const user = workspace.users.find((item) => item.id === userId);
    if (!user) {
        throw new Error("User not found.");
    }

    user.status = "active";
    user.issues = Math.max(0, user.issues - 1);
    user.satisfaction = Math.min(100, user.satisfaction + 3);
    user.lastSeen = "just now";

    workspace.signals.forEach((signal) => {
        if (signal.userId === userId && signal.status !== "resolved") {
            signal.status = "resolving";
            signal.time = "just now";
        }
    });

    addActivity(workspace, {
        type: "action",
        message: "Triggered a retention playbook",
        user: user.name,
        createdAt: new Date().toISOString(),
    });
    addNotification(workspace, {
        title: "Recovery playbook launched",
        body: `${user.name} was moved into an active retention workflow.`,
        severity: "warning",
    });

    const lastMetric = workspace.dailyMetrics[workspace.dailyMetrics.length - 1];
    updateDailyMetrics(workspace, {
        autonomousActions: lastMetric.autonomousActions + 1,
        satisfactionRate: Number(Math.min(100, lastMetric.satisfactionRate + 0.2).toFixed(1)),
    });

    recalculateAgentInsight(workspace);
    workspace.updatedAt = new Date().toISOString();
}

export function runAutonomousAgent(workspace: WorkspaceState) {
    if (!workspace.settings.ai.autonomousResolution) {
        return {
            processed: 0,
            message: "Autonomous resolution is disabled in settings.",
        };
    }

    const threshold = 45 + workspace.settings.ai.sensitivity * 5;
    const candidates = workspace.signals
        .filter((signal) => signal.status !== "resolved" && signal.confidence >= threshold)
        .sort((left, right) => right.confidence + right.impact - (left.confidence + left.impact))
        .slice(0, 3);

    candidates.forEach((signal) => {
        applySignalStatus(workspace, signal.id, "resolved", "Romino AI");
    });

    if (candidates.length > 0) {
        addActivity(workspace, {
            type: "optimization",
            message: `AI agent completed ${candidates.length} autonomous interventions`,
            user: "Romino AI",
            createdAt: new Date().toISOString(),
        });

        const lastMetric = workspace.dailyMetrics[workspace.dailyMetrics.length - 1];
        updateDailyMetrics(workspace, {
            autonomousActions: lastMetric.autonomousActions + candidates.length,
            satisfactionRate: Number(Math.min(100, lastMetric.satisfactionRate + candidates.length * 0.3).toFixed(1)),
        });
    }

    recalculateAgentInsight(workspace);
    workspace.updatedAt = new Date().toISOString();

    return {
        processed: candidates.length,
        message:
            candidates.length > 0
                ? `Romino AI autonomously resolved ${candidates.length} issues.`
                : "No signals met the threshold for safe autonomous action.",
    };
}

function mapEventTypeToSignal(type: BehaviorEvent["type"]): Signal["type"] {
    if (type === "hesitation") return "Hesitation";
    if (type === "repetition") return "Repetition";
    if (type === "reversal") return "Reversal";
    return "Delay";
}

function deriveSeverity(intensity: number): Signal["severity"] {
    if (intensity >= 8) return "high";
    if (intensity >= 5) return "medium";
    return "low";
}

function buildSignalNarrative(event: BehaviorEvent) {
    const signalType = mapEventTypeToSignal(event.type);
    const lowerType = signalType.toLowerCase();

    return {
        signalType,
        recommendation: `Reduce friction around ${event.location} and proactively guide the customer to completion.`,
        customerPain: `${signalType} detected in ${event.location}, indicating avoidable friction before a support ticket exists.`,
        nextBestAction: `Launch a guided recovery pattern for ${lowerType} in ${event.location}.`,
    };
}

export function ingestBehaviorEvent(workspace: WorkspaceState, event: BehaviorEvent) {
    const user = findUserById(workspace.users, event.userId);
    if (!user) {
        throw new Error("User not found for this event.");
    }

    const normalizedIntensity = Math.max(1, Math.min(10, event.intensity));

    if (event.type === "success") {
        const openSignal = workspace.signals.find(
            (signal) => signal.userId === event.userId && signal.status !== "resolved",
        );

        if (openSignal) {
            applySignalStatus(workspace, openSignal.id, "resolved", "behavior success event");
        } else {
            addActivity(workspace, {
                type: "optimization",
                message: `Observed a successful customer completion in ${event.location}`,
                user: user.name,
                createdAt: new Date().toISOString(),
            });
        }

        user.lastSeen = "just now";
        user.satisfaction = Math.min(100, user.satisfaction + 1);
        recalculateAgentInsight(workspace);
        workspace.updatedAt = new Date().toISOString();

        return {
            signalId: openSignal?.id ?? null,
            created: false,
            action: "success_recorded",
        };
    }

    const narrative = buildSignalNarrative(event);
    const severity = deriveSeverity(normalizedIntensity);
    const confidence = Math.min(98, 52 + normalizedIntensity * 5);
    const impact = Math.min(95, Math.round(normalizedIntensity * 8 + user.monthlyRevenue / 150));

    const existingSignal = workspace.signals.find(
        (signal) =>
            signal.userId === event.userId &&
            signal.location === event.location &&
            signal.type === narrative.signalType &&
            signal.status !== "resolved",
    );

    let signal: Signal;
    let created = false;

    if (existingSignal) {
        existingSignal.confidence = Math.min(99, Math.max(existingSignal.confidence, confidence));
        existingSignal.impact = Math.min(99, Math.max(existingSignal.impact, impact));
        existingSignal.severity = severity;
        existingSignal.time = "just now";
        existingSignal.customerPain = narrative.customerPain;
        existingSignal.nextBestAction = narrative.nextBestAction;
        existingSignal.recommendation = narrative.recommendation;
        signal = existingSignal;
    } else {
        signal = {
            id: createId("SIG"),
            type: narrative.signalType,
            userId: event.userId,
            location: event.location,
            severity,
            status: "monitoring",
            time: "just now",
            confidence,
            impact,
            recommendation: narrative.recommendation,
            customerPain: narrative.customerPain,
            nextBestAction: narrative.nextBestAction,
        };
        workspace.signals.unshift(signal);
        created = true;
    }

    user.issues = Math.min(9, user.issues + (created ? 1 : 0));
    user.satisfaction = Math.max(70, user.satisfaction - Math.max(1, Math.round(normalizedIntensity / 3)));
    user.status = user.issues >= 4 || severity === "high" ? "at-risk" : user.issues > 0 ? "idle" : "active";
    user.lastSeen = "just now";

    addActivity(workspace, {
        type: "prediction",
        message: `${signal.type} detected in ${event.location}`,
        user: user.name,
        createdAt: new Date().toISOString(),
    });

    addNotification(workspace, {
        title: severity === "high" ? "Critical friction detected" : "Behavioral issue detected",
        body: `${user.name} showed ${signal.type.toLowerCase()} in ${event.location}.`,
        severity: severity === "high" ? "critical" : severity === "medium" ? "warning" : "info",
    });

    const lastMetric = workspace.dailyMetrics[workspace.dailyMetrics.length - 1];
    updateDailyMetrics(workspace, {
        predicted: lastMetric.predicted + 1,
        satisfactionRate: Number(Math.max(80, lastMetric.satisfactionRate - 0.1).toFixed(1)),
    });

    recalculateAgentInsight(workspace);
    workspace.updatedAt = new Date().toISOString();

    return {
        signalId: signal.id,
        created,
        action: "signal_recorded",
    };
}
