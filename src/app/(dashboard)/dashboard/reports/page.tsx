"use client";

import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { useRominoWorkspace } from "@/hooks/use-romino-workspace";
import { buildIssueBreakdown, deriveWorkspaceMetrics } from "@/lib/romino-state";

const ReportsPage = () => {
    const { workspace } = useRominoWorkspace();
    const metrics = deriveWorkspaceMetrics(workspace);
    const issues = buildIssueBreakdown(workspace);

    return (
        <div className="space-y-6">
            <div>
                <h1 className="text-3xl font-bold">Reports</h1>
                <p className="text-muted-foreground mt-1">
                    Executive-ready summaries focused on revenue retention and support deflection
                </p>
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
                            The next business priority is to keep reducing response time and push more safe autonomous
                            actions into renewal-stage accounts, where the upside is highest and the cost of churn is
                            most immediate.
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
        </div>
    );
};

export default ReportsPage;
