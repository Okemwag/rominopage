"use client";

import { useState } from "react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Progress } from "@/components/ui/progress";
import { useRominoWorkspace } from "@/hooks/use-romino-workspace";
import { buildAutonomousOpportunitySummary, deriveWorkspaceMetrics, findUserById } from "@/lib/romino-state";
import { BotIcon, SparklesIcon } from "lucide-react";
import { toast } from "sonner";

const ResolutionsPage = () => {
    const {
        workspace,
        runAgentCycle,
        updateSignalStatus,
        reviewPlaybookApproval,
        reassignPlaybookApproval,
        sendPlaybookApprovalReminder,
    } = useRominoWorkspace();
    const metrics = deriveWorkspaceMetrics(workspace);
    const opportunities = buildAutonomousOpportunitySummary(workspace);
    const queue = workspace.signals.filter((signal) => signal.status !== "resolved");
    const pendingApprovals = workspace.approvals.filter((item) => item.status === "pending");
    const overdueApprovals = pendingApprovals.filter((item) => new Date(item.dueAt).getTime() <= Date.now()).length;
    const escalatedApprovals = pendingApprovals.filter((item) => item.escalated).length;
    const [assigneeDrafts, setAssigneeDrafts] = useState<Record<string, string>>({});

    const handleRunAgent = () => {
        runAgentCycle()
            .then((message) => {
                toast.success(message ?? "Autonomous agent cycle complete.");
            })
            .catch((error) => {
                toast.error(error instanceof Error ? error.message : "Unable to run the agent.");
            });
    };

    const resolveNow = (signalId: string) => {
        updateSignalStatus(signalId, "resolved")
            .then((message) => {
                toast.success(message ?? "Signal resolved.");
            })
            .catch((error) => {
                toast.error(error instanceof Error ? error.message : "Unable to resolve signal.");
            });
    };

    const handleApproval = (approvalId: string, decision: "approved" | "rejected") => {
        reviewPlaybookApproval(approvalId, decision)
            .then((message) => {
                toast.success(message ?? `Approval ${decision}.`);
            })
            .catch((error) => {
                toast.error(error instanceof Error ? error.message : "Unable to process approval.");
            });
    };

    const handleReassign = (approvalId: string, fallbackAssignee: string) => {
        const assignee = (assigneeDrafts[approvalId] ?? fallbackAssignee).trim().toLowerCase();
        reassignPlaybookApproval(approvalId, assignee)
            .then((message) => {
                setAssigneeDrafts((current) => ({ ...current, [approvalId]: assignee }));
                toast.success(message ?? "Approval reassigned.");
            })
            .catch((error) => {
                toast.error(error instanceof Error ? error.message : "Unable to reassign approval.");
            });
    };

    const handleReminder = (approvalId: string) => {
        sendPlaybookApprovalReminder(approvalId)
            .then((message) => {
                toast.success(message ?? "Approval reminder sent.");
            })
            .catch((error) => {
                toast.error(error instanceof Error ? error.message : "Unable to send reminder.");
            });
    };

    return (
        <div className="space-y-6">
            <div className="flex flex-col gap-4 lg:flex-row lg:items-end lg:justify-between">
                <div>
                    <h1 className="text-3xl font-bold">Resolutions</h1>
                    <p className="text-muted-foreground mt-1">
                        Autonomous action center for customer recovery and issue prevention
                    </p>
                </div>
                <Button size="lg" onClick={handleRunAgent}>
                    <BotIcon className="mr-2 h-4 w-4" />
                    Run Agent Cycle
                </Button>
            </div>

            <div className="grid gap-4 md:grid-cols-5">
                <Card>
                    <CardHeader className="pb-3">
                        <CardTitle className="text-sm font-medium">Resolved Today</CardTitle>
                    </CardHeader>
                    <CardContent>
                        <div className="text-2xl font-bold">{metrics.resolvedSignals}</div>
                        <p className="text-xs text-muted-foreground mt-1">Server-backed interventions completed</p>
                    </CardContent>
                </Card>
                <Card>
                    <CardHeader className="pb-3">
                        <CardTitle className="text-sm font-medium">Active Queue</CardTitle>
                    </CardHeader>
                    <CardContent>
                        <div className="text-2xl font-bold">{queue.length}</div>
                        <p className="text-xs text-muted-foreground mt-1">Signals waiting on automated or manual handling</p>
                    </CardContent>
                </Card>
                <Card>
                    <CardHeader className="pb-3">
                        <CardTitle className="text-sm font-medium">Automation Readiness</CardTitle>
                    </CardHeader>
                    <CardContent>
                        <div className="text-2xl font-bold">{workspace.settings.ai.sensitivity}/10</div>
                        <p className="text-xs text-muted-foreground mt-1">Current safety threshold for autonomous execution</p>
                    </CardContent>
                </Card>
                <Card>
                    <CardHeader className="pb-3">
                        <CardTitle className="text-sm font-medium">Pending Approvals</CardTitle>
                    </CardHeader>
                    <CardContent>
                        <div className="text-2xl font-bold">{pendingApprovals.length}</div>
                        <p className="text-xs text-muted-foreground mt-1">High-risk workflows waiting on human approval</p>
                    </CardContent>
                </Card>
                <Card>
                    <CardHeader className="pb-3">
                        <CardTitle className="text-sm font-medium">SLA Breaches</CardTitle>
                    </CardHeader>
                    <CardContent>
                        <div className="text-2xl font-bold">{overdueApprovals}</div>
                        <p className="text-xs text-muted-foreground mt-1">Pending approvals past their due time</p>
                    </CardContent>
                </Card>
                <Card>
                    <CardHeader className="pb-3">
                        <CardTitle className="text-sm font-medium">Escalated</CardTitle>
                    </CardHeader>
                    <CardContent>
                        <div className="text-2xl font-bold">{escalatedApprovals}</div>
                        <p className="text-xs text-muted-foreground mt-1">Requests already escalated to a higher owner</p>
                    </CardContent>
                </Card>
            </div>

            <div className="grid gap-6 lg:grid-cols-3">
                <Card>
                    <CardHeader>
                        <CardTitle>Autonomous Priorities</CardTitle>
                        <CardDescription>
                            What the AI agent should handle first to protect revenue and retention
                        </CardDescription>
                    </CardHeader>
                    <CardContent className="space-y-4">
                        {opportunities.map((item) => (
                            <div key={item.signalId} className="rounded-lg border p-4">
                                <div className="flex items-center justify-between gap-3">
                                    <div>
                                        <p className="font-medium">{item.title}</p>
                                        <p className="text-sm text-muted-foreground">{item.customer}</p>
                                    </div>
                                    <Badge variant={item.priority === "Critical" ? "destructive" : "default"}>
                                        {item.priority}
                                    </Badge>
                                </div>
                                <p className="mt-3 text-sm text-muted-foreground">{item.nextBestAction}</p>
                            </div>
                        ))}
                    </CardContent>
                </Card>

                <Card>
                    <CardHeader>
                        <CardTitle>Queue Efficiency</CardTitle>
                        <CardDescription>
                            How much of the current risk backlog has already been neutralized
                        </CardDescription>
                    </CardHeader>
                    <CardContent className="space-y-5">
                        {workspace.signals.slice(0, 5).map((signal) => {
                            const user = findUserById(workspace.users, signal.userId);
                            const readiness =
                                signal.status === "resolved"
                                    ? 100
                                    : Math.min(95, Math.round((signal.confidence + signal.impact) / 2));

                            return (
                                <div key={signal.id} className="space-y-2">
                                    <div className="flex items-center justify-between gap-4">
                                        <div>
                                            <p className="text-sm font-medium">{signal.id}</p>
                                            <p className="text-xs text-muted-foreground">
                                                {user?.name ?? signal.userId} • {signal.location}
                                            </p>
                                        </div>
                                        <div className="flex items-center gap-2">
                                            <span className="text-xs text-muted-foreground">{readiness}%</span>
                                            {signal.status !== "resolved" ? (
                                                <Button size="sm" variant="outline" onClick={() => resolveNow(signal.id)}>
                                                    <SparklesIcon className="mr-2 h-4 w-4" />
                                                    Resolve
                                                </Button>
                                            ) : (
                                                <Badge variant="outline">Complete</Badge>
                                            )}
                                        </div>
                                    </div>
                                    <Progress value={readiness} className="h-2" />
                                </div>
                            );
                        })}
                    </CardContent>
                </Card>

                <Card>
                    <CardHeader>
                        <CardTitle>Approval Queue</CardTitle>
                        <CardDescription>
                            High-risk workflows are held here until an authorized operator explicitly approves them
                        </CardDescription>
                    </CardHeader>
                    <CardContent className="space-y-4">
                        {pendingApprovals.length === 0 ? (
                            <div className="rounded-lg border border-dashed p-4 text-sm text-muted-foreground">
                                No approvals waiting right now.
                            </div>
                        ) : (
                            pendingApprovals.map((approval) => (
                                <div key={approval.id} className="rounded-lg border p-4">
                                    <div className="flex items-start justify-between gap-3">
                                        <div>
                                            <p className="font-medium">{approval.playbookName}</p>
                                            <p className="mt-1 text-sm text-muted-foreground">
                                                Requested by {approval.requestedBy}
                                            </p>
                                            <p className="mt-1 text-sm text-muted-foreground">
                                                Assigned to {approval.assignedTo}
                                            </p>
                                            <p className="mt-1 text-sm text-muted-foreground">
                                                Due {new Date(approval.dueAt).toLocaleTimeString()} • Escalates{" "}
                                                {new Date(approval.escalatesAt).toLocaleTimeString()}
                                            </p>
                                            <p className="mt-2 text-sm text-muted-foreground">{approval.decisionNote}</p>
                                        </div>
                                        <Badge variant={approval.escalated ? "destructive" : "default"}>
                                            {approval.escalated ? "escalated" : approval.status}
                                        </Badge>
                                    </div>
                                    <div className="mt-4 flex gap-2">
                                        <Button size="sm" onClick={() => handleApproval(approval.id, "approved")}>
                                            Approve
                                        </Button>
                                        <Button
                                            size="sm"
                                            variant="outline"
                                            onClick={() => handleApproval(approval.id, "rejected")}
                                        >
                                            Reject
                                        </Button>
                                        <Button
                                            size="sm"
                                            variant="secondary"
                                            onClick={() => handleReminder(approval.id)}
                                        >
                                            Remind
                                        </Button>
                                    </div>
                                    <div className="mt-3 flex gap-2">
                                        <Input
                                            value={assigneeDrafts[approval.id] ?? approval.assignedTo}
                                            onChange={(event) =>
                                                setAssigneeDrafts((current) => ({
                                                    ...current,
                                                    [approval.id]: event.target.value,
                                                }))
                                            }
                                            placeholder="Assign to email"
                                        />
                                        <Button
                                            size="sm"
                                            variant="outline"
                                            onClick={() => handleReassign(approval.id, approval.assignedTo)}
                                        >
                                            Reassign
                                        </Button>
                                    </div>
                                </div>
                            ))
                        )}
                    </CardContent>
                </Card>
            </div>
        </div>
    );
};

export default ResolutionsPage;
