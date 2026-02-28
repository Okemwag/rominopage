"use client";

import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Progress } from "@/components/ui/progress";
import { useRominoWorkspace } from "@/hooks/use-romino-workspace";
import { buildAutonomousOpportunitySummary, deriveWorkspaceMetrics } from "@/lib/romino-state";

const AnalyticsPage = () => {
    const { workspace } = useRominoWorkspace();
    const metrics = deriveWorkspaceMetrics(workspace);
    const topOpportunities = buildAutonomousOpportunitySummary(workspace);

    const segmentBreakdown = ["Enterprise", "Mid-Market", "Growth"].map((segment) => {
        const users = workspace.users.filter((user) => user.segment === segment);
        const revenue = users.reduce((total, user) => total + user.monthlyRevenue, 0);
        const avgSatisfaction =
            users.reduce((total, user) => total + user.satisfaction, 0) / Math.max(users.length, 1);

        return {
            segment,
            users: users.length,
            revenue,
            avgSatisfaction: Number(avgSatisfaction.toFixed(1)),
        };
    });

    return (
        <div className="space-y-6">
            <div>
                <h1 className="text-3xl font-bold">Analytics</h1>
                <p className="text-muted-foreground mt-1">
                    Business-level signal intelligence for retention, automation, and revenue protection
                </p>
            </div>

            <div className="grid gap-4 md:grid-cols-4">
                <Card>
                    <CardHeader className="pb-3">
                        <CardTitle className="text-sm font-medium">Revenue Protected</CardTitle>
                    </CardHeader>
                    <CardContent>
                        <div className="text-2xl font-bold">${metrics.totalRevenue.toLocaleString()}</div>
                        <p className="text-xs text-muted-foreground mt-1">Monthly revenue under active monitoring</p>
                    </CardContent>
                </Card>
                <Card>
                    <CardHeader className="pb-3">
                        <CardTitle className="text-sm font-medium">At-Risk Accounts</CardTitle>
                    </CardHeader>
                    <CardContent>
                        <div className="text-2xl font-bold">{metrics.atRiskUsers}</div>
                        <p className="text-xs text-muted-foreground mt-1">Accounts needing preemptive intervention</p>
                    </CardContent>
                </Card>
                <Card>
                    <CardHeader className="pb-3">
                        <CardTitle className="text-sm font-medium">Satisfaction Rate</CardTitle>
                    </CardHeader>
                    <CardContent>
                        <div className="text-2xl font-bold">{metrics.satisfactionRate}%</div>
                        <p className="text-xs text-muted-foreground mt-1">Average customer health score</p>
                    </CardContent>
                </Card>
                <Card>
                    <CardHeader className="pb-3">
                        <CardTitle className="text-sm font-medium">Autonomous Throughput</CardTitle>
                    </CardHeader>
                    <CardContent>
                        <div className="text-2xl font-bold">
                            {workspace.dailyMetrics[workspace.dailyMetrics.length - 1]?.autonomousActions ?? 0}
                        </div>
                        <p className="text-xs text-muted-foreground mt-1">Automated interventions in the latest cycle</p>
                    </CardContent>
                </Card>
            </div>

            <div className="grid gap-6 lg:grid-cols-2">
                <Card>
                    <CardHeader>
                        <CardTitle>Segment Health</CardTitle>
                        <CardDescription>
                            Romino should optimize for revenue density and customer health, not just ticket counts
                        </CardDescription>
                    </CardHeader>
                    <CardContent className="space-y-5">
                        {segmentBreakdown.map((item) => (
                            <div key={item.segment} className="space-y-2">
                                <div className="flex items-center justify-between">
                                    <div>
                                        <p className="font-medium">{item.segment}</p>
                                        <p className="text-xs text-muted-foreground">
                                            {item.users} customers • ${item.revenue.toLocaleString()} MRR
                                        </p>
                                    </div>
                                    <span className="text-sm">{item.avgSatisfaction}%</span>
                                </div>
                                <Progress value={item.avgSatisfaction} className="h-2" />
                            </div>
                        ))}
                    </CardContent>
                </Card>

                <Card>
                    <CardHeader>
                        <CardTitle>Agent Priority Queue</CardTitle>
                        <CardDescription>
                            The next moves that have the highest expected retention impact
                        </CardDescription>
                    </CardHeader>
                    <CardContent className="space-y-4">
                        {topOpportunities.map((item) => (
                            <div key={item.signalId} className="rounded-lg border p-4">
                                <p className="font-medium">{item.title}</p>
                                <p className="text-sm text-muted-foreground mt-1">
                                    {item.customer} • {item.priority} priority
                                </p>
                                <p className="text-sm text-muted-foreground mt-3">{item.nextBestAction}</p>
                            </div>
                        ))}
                    </CardContent>
                </Card>
            </div>
        </div>
    );
};

export default AnalyticsPage;
