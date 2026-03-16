"use client";

import { useEffect, useState } from "react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { useRominoWorkspace, type OperationalReport } from "@/hooks/use-romino-workspace";
import { buildIssueBreakdown, deriveWorkspaceMetrics } from "@/lib/romino-state";
import { toast } from "sonner";

const ReportsPage = () => {
    const { workspace, fetchOperationalReport, runOperationalSweep } = useRominoWorkspace();
    const metrics = deriveWorkspaceMetrics(workspace);
    const issues = buildIssueBreakdown(workspace);
    const [report, setReport] = useState<OperationalReport | null>(null);
    const [isLoadingReport, setIsLoadingReport] = useState(true);

    useEffect(() => {
        fetchOperationalReport()
            .then((payload) => {
                setReport(payload);
                setIsLoadingReport(false);
            })
            .catch(() => {
                setIsLoadingReport(false);
            });
    }, [fetchOperationalReport]);

    const refreshOperations = () => {
        runOperationalSweep()
            .then((message) => {
                toast.success(message ?? "Operational sweep completed.");
                return fetchOperationalReport();
            })
            .then((payload) => {
                setReport(payload);
            })
            .catch((error) => {
                toast.error(error instanceof Error ? error.message : "Unable to run the operational sweep.");
            });
    };

    return (
        <div className="space-y-6">
            <div className="flex flex-col gap-4 lg:flex-row lg:items-end lg:justify-between">
                <div>
                    <h1 className="text-3xl font-bold">Reports</h1>
                    <p className="text-muted-foreground mt-1">
                        Executive-ready summaries focused on revenue retention, security, and queue discipline
                    </p>
                </div>
                <Button onClick={refreshOperations}>Run Operational Sweep</Button>
            </div>

            <div className="grid gap-6 lg:grid-cols-2">
                <Card>
                    <CardHeader>
                        <CardTitle>Weekly Executive Summary</CardTitle>
                        <CardDescription>
                            The framing a senior product and success team would use to explain value
                        </CardDescription>
                    </CardHeader>
                    <CardContent className="space-y-4 text-sm text-muted-foreground">
                        <p>
                            Romino is monitoring {metrics.monitoredUsers} customer accounts worth $
                            {metrics.totalRevenue.toLocaleString()} in monthly recurring revenue. The platform currently
                            maintains a {metrics.satisfactionRate}% average satisfaction score while holding active risk to{" "}
                            {metrics.atRiskUsers} accounts.
                        </p>
                        <p>
                            The strongest product leverage is in proactive recovery. High-confidence behavioral signals
                            indicate that friction appears before complaints, which means support teams can be bypassed
                            entirely when the AI agent is allowed to intervene fast enough.
                        </p>
                        <p>
                            The next business priority is to keep reducing response time and tighten approval SLAs so
                            high-risk interventions do not stall while revenue is at risk.
                        </p>
                    </CardContent>
                </Card>

                <Card>
                    <CardHeader>
                        <CardTitle>Operator Briefing</CardTitle>
                        <CardDescription>
                            Shared operating context for product, success, and support leadership
                        </CardDescription>
                    </CardHeader>
                    <CardContent className="space-y-4">
                        <div className="rounded-lg border p-4">
                            <p className="font-medium">{workspace.agentInsight.headline}</p>
                            <p className="text-sm text-muted-foreground mt-2">{workspace.agentInsight.summary}</p>
                        </div>
                        <div className="rounded-lg border p-4">
                            <p className="font-medium">Business impact</p>
                            <p className="text-sm text-muted-foreground mt-2">{workspace.agentInsight.businessImpact}</p>
                        </div>
                    </CardContent>
                </Card>
            </div>

            <div className="grid gap-6 lg:grid-cols-4">
                <Card>
                    <CardHeader>
                        <CardTitle>Security Report</CardTitle>
                        <CardDescription>Operational controls for secret hygiene and provider safety</CardDescription>
                    </CardHeader>
                    <CardContent className="space-y-3">
                        <div className="rounded-lg border p-4">
                            <p className="text-sm text-muted-foreground">Recent security events</p>
                            <p className="mt-2 text-2xl font-bold">
                                {isLoadingReport ? "..." : report?.security.recentSecurityEvents ?? 0}
                            </p>
                        </div>
                        <div className="rounded-lg border p-4">
                            <p className="text-sm text-muted-foreground">Tracked provider configs</p>
                            <p className="mt-2 text-2xl font-bold">
                                {isLoadingReport ? "..." : report?.security.providerConfigsTracked ?? 0}
                            </p>
                        </div>
                    </CardContent>
                </Card>

                <Card>
                    <CardHeader>
                        <CardTitle>Approval SLA</CardTitle>
                        <CardDescription>How well the human control layer is keeping pace</CardDescription>
                    </CardHeader>
                    <CardContent className="space-y-3">
                        <div className="rounded-lg border p-4">
                            <p className="text-sm text-muted-foreground">Pending</p>
                            <p className="mt-2 text-2xl font-bold">
                                {isLoadingReport ? "..." : report?.approvals.pending ?? 0}
                            </p>
                        </div>
                        <div className="rounded-lg border p-4">
                            <p className="text-sm text-muted-foreground">Overdue</p>
                            <p className="mt-2 text-2xl font-bold">
                                {isLoadingReport ? "..." : report?.approvals.overdue ?? 0}
                            </p>
                        </div>
                        <div className="rounded-lg border p-4">
                            <p className="text-sm text-muted-foreground">Avg reminders</p>
                            <p className="mt-2 text-2xl font-bold">
                                {isLoadingReport ? "..." : report?.approvals.averageReminderCount ?? 0}
                            </p>
                        </div>
                    </CardContent>
                </Card>

                <Card>
                    <CardHeader>
                        <CardTitle>Escalation Pressure</CardTitle>
                        <CardDescription>Where manual review is becoming a bottleneck</CardDescription>
                    </CardHeader>
                    <CardContent className="space-y-3">
                        <div className="rounded-lg border p-4">
                            <p className="text-sm text-muted-foreground">Escalated requests</p>
                            <p className="mt-2 text-2xl font-bold">
                                {isLoadingReport ? "..." : report?.approvals.escalated ?? 0}
                            </p>
                        </div>
                        <div className="rounded-lg border p-4 text-sm text-muted-foreground">
                            Every escalated request is a signal that manual governance is slowing down recovery.
                        </div>
                    </CardContent>
                </Card>

                <Card>
                    <CardHeader>
                        <CardTitle>Scheduler Health</CardTitle>
                        <CardDescription>Durable execution state for the operational sweep</CardDescription>
                    </CardHeader>
                    <CardContent className="space-y-3">
                        <div className="rounded-lg border p-4">
                            <p className="text-sm text-muted-foreground">Status</p>
                            <p className="mt-2 text-2xl font-bold">
                                {isLoadingReport ? "..." : report?.scheduler.status ?? "idle"}
                            </p>
                        </div>
                        <div className="rounded-lg border p-4">
                            <p className="text-sm text-muted-foreground">Runs completed</p>
                            <p className="mt-2 text-2xl font-bold">
                                {isLoadingReport ? "..." : report?.scheduler.runCount ?? 0}
                            </p>
                        </div>
                        <div className="rounded-lg border p-4">
                            <p className="text-sm text-muted-foreground">Retries</p>
                            <p className="mt-2 text-2xl font-bold">
                                {isLoadingReport ? "..." : report?.scheduler.retryCount ?? 0}
                            </p>
                        </div>
                        <div className="rounded-lg border p-4 text-sm text-muted-foreground">
                            Next run:{" "}
                            {isLoadingReport || !report?.scheduler.nextRunAt
                                ? "..."
                                : new Date(report.scheduler.nextRunAt).toLocaleString()}
                        </div>
                        <div className="rounded-lg border p-4 text-sm text-muted-foreground">
                            Lock owner: {isLoadingReport ? "..." : report?.scheduler.lockedBy || "unlocked"}
                        </div>
                    </CardContent>
                </Card>
            </div>

            <Card>
                <CardHeader>
                    <CardTitle>Signal Mix Report</CardTitle>
                    <CardDescription>
                        The product pain points that are driving the most intervention load right now
                    </CardDescription>
                </CardHeader>
                <CardContent className="grid gap-4 md:grid-cols-2 xl:grid-cols-4">
                    {issues.map((issue) => (
                        <div key={issue.type} className="rounded-lg border p-4">
                            <p className="font-medium">{issue.type}</p>
                            <p className="text-2xl font-bold mt-2">{issue.count}</p>
                            <p className="text-sm text-muted-foreground mt-1">
                                {issue.resolved} resolved • {issue.count - issue.resolved} still open
                            </p>
                        </div>
                    ))}
                </CardContent>
            </Card>

            <Card>
                <CardHeader>
                    <CardTitle>Snapshot History</CardTitle>
                    <CardDescription>Saved operational checkpoints from prior sweeps</CardDescription>
                </CardHeader>
                <CardContent className="space-y-3">
                    {isLoadingReport ? (
                        <div className="rounded-lg border p-4 text-sm text-muted-foreground">Loading snapshots...</div>
                    ) : report?.snapshots.length ? (
                        report.snapshots.map((snapshot) => {
                            const parsed = JSON.parse(snapshot.payload) as {
                                approvals?: { overdue?: number; escalated?: number };
                            };

                            return (
                                <div key={snapshot.id} className="rounded-lg border p-4">
                                    <div className="flex flex-col gap-1 sm:flex-row sm:items-center sm:justify-between">
                                        <p className="font-medium">{snapshot.id}</p>
                                        <span className="text-xs text-muted-foreground">
                                            {new Date(snapshot.createdAt).toLocaleString()}
                                        </span>
                                    </div>
                                    <p className="mt-2 text-sm text-muted-foreground">
                                        Overdue approvals: {parsed.approvals?.overdue ?? 0} • Escalated:{" "}
                                        {parsed.approvals?.escalated ?? 0}
                                    </p>
                                </div>
                            );
                        })
                    ) : (
                        <div className="rounded-lg border p-4 text-sm text-muted-foreground">
                            No snapshots captured yet.
                        </div>
                    )}
                </CardContent>
            </Card>

            <Card>
                <CardHeader>
                    <CardTitle>Recent Audit Trail</CardTitle>
                    <CardDescription>Recent backend events across security, approvals, and automation</CardDescription>
                </CardHeader>
                <CardContent className="space-y-3">
                    {isLoadingReport ? (
                        <div className="rounded-lg border p-4 text-sm text-muted-foreground">Loading report...</div>
                    ) : report?.auditTrail.length ? (
                        report.auditTrail.map((entry) => (
                            <div key={entry.id} className="rounded-lg border p-4">
                                <div className="flex flex-col gap-1 sm:flex-row sm:items-center sm:justify-between">
                                    <p className="font-medium">{entry.action}</p>
                                    <span className="text-xs text-muted-foreground">
                                        {new Date(entry.createdAt).toLocaleString()}
                                    </span>
                                </div>
                                <p className="mt-1 text-sm text-muted-foreground">
                                    {entry.actor} to {entry.target}
                                </p>
                                <p className="mt-2 text-sm text-muted-foreground">{entry.detail}</p>
                            </div>
                        ))
                    ) : (
                        <div className="rounded-lg border p-4 text-sm text-muted-foreground">
                            No audit entries available.
                        </div>
                    )}
                </CardContent>
            </Card>

            <Card>
                <CardHeader>
                    <CardTitle>Background Jobs</CardTitle>
                    <CardDescription>All persisted jobs tracked by the internal worker loop</CardDescription>
                </CardHeader>
                <CardContent className="space-y-3">
                    {isLoadingReport ? (
                        <div className="rounded-lg border p-4 text-sm text-muted-foreground">Loading jobs...</div>
                    ) : report?.jobs.length ? (
                        report.jobs.map((job) => (
                            <div key={job.id} className="rounded-lg border p-4">
                                <div className="flex flex-col gap-1 sm:flex-row sm:items-center sm:justify-between">
                                    <p className="font-medium">{job.name}</p>
                                    <span className="text-xs text-muted-foreground">
                                        Next: {new Date(job.nextRunAt).toLocaleString()}
                                    </span>
                                </div>
                                <p className="mt-1 text-sm text-muted-foreground">
                                    Status: {job.status} • Runs: {job.runCount} • Retries: {job.retryCount}
                                </p>
                                <p className="mt-1 text-sm text-muted-foreground">
                                    Lock owner: {job.lockedBy || "unlocked"}
                                </p>
                            </div>
                        ))
                    ) : (
                        <div className="rounded-lg border p-4 text-sm text-muted-foreground">
                            No background jobs are configured.
                        </div>
                    )}
                </CardContent>
            </Card>
        </div>
    );
};

export default ReportsPage;
