"use client";

import {
    ActivityIcon,
    AlertTriangleIcon,
    CheckCircleIcon,
    UsersIcon,
    ZapIcon,
} from "lucide-react";
import StatsCard from "@/components/dashboard/stats-card";
import BehavioralSignals from "@/components/dashboard/behavioral-signals";
import ResolutionChart from "@/components/dashboard/resolution-chart";
import RecentActivity from "@/components/dashboard/recent-activity";
import IssuesPredicted from "@/components/dashboard/issues-predicted";
import { useRominoWorkspace } from "@/hooks/use-romino-workspace";
import { deriveWorkspaceMetrics } from "@/lib/romino-state";

const DashboardPage = () => {
    const { workspace } = useRominoWorkspace();
    const metrics = deriveWorkspaceMetrics(workspace);

    const stats = [
        {
            title: "Issues Resolved",
            value: metrics.resolvedSignals,
            change: `${metrics.resolvedSignals}/${workspace.signals.length}`,
            trend: "up" as const,
            icon: CheckCircleIcon,
            description: "Resolved signals across the current workspace snapshot",
        },
        {
            title: "Active Users",
            value: workspace.users.filter((user) => user.status === "active").length,
            change: `${metrics.monitoredUsers} tracked`,
            trend: "up" as const,
            icon: UsersIcon,
            description: "Customers with live monitoring enabled",
        },
        {
            title: "Satisfaction Rate",
            value: metrics.satisfactionRate,
            suffix: "%",
            change: `${workspace.users.filter((user) => user.status === "at-risk").length} at risk`,
            trend: "up" as const,
            icon: ActivityIcon,
            description: "Average customer health score across monitored accounts",
        },
        {
            title: "Avg Response Time",
            value: metrics.averageResponseTime,
            suffix: "s",
            change: `${metrics.resolvingSignals} open`,
            trend: "down" as const,
            icon: ZapIcon,
            description: "Projected time to intervene based on AI sensitivity",
        },
    ];

    const topRiskUser = [...workspace.users].sort((left, right) => left.satisfaction - right.satisfaction)[0];

    return (
        <div className="space-y-6">
            <div className="flex flex-col gap-4 lg:flex-row lg:items-end lg:justify-between">
                <div>
                    <h1 className="text-3xl font-bold">Dashboard</h1>
                    <p className="text-muted-foreground mt-1">
                        Monitor behavioral intelligence and autonomous resolutions
                    </p>
                </div>
                {topRiskUser ? (
                    <div className="rounded-xl border border-amber-500/30 bg-amber-500/10 px-4 py-3 text-sm">
                        <div className="flex items-center gap-2 font-medium text-amber-200">
                            <AlertTriangleIcon className="h-4 w-4" />
                            Highest churn risk
                        </div>
                        <p className="mt-1 text-amber-100/90">
                            {topRiskUser.name} is at {topRiskUser.satisfaction}% satisfaction with {topRiskUser.issues} open issues.
                        </p>
                    </div>
                ) : null}
            </div>

            <div className="grid gap-4 md:grid-cols-2 lg:grid-cols-4">
                {stats.map((stat, index) => (
                    <StatsCard key={stat.title} stat={stat} index={index} />
                ))}
            </div>

            <div className="grid gap-6 md:grid-cols-2 lg:grid-cols-7">
                <ResolutionChart />
                <IssuesPredicted />
            </div>

            <div className="grid gap-6 md:grid-cols-2">
                <BehavioralSignals />
                <RecentActivity />
            </div>
        </div>
    );
};

export default DashboardPage;
