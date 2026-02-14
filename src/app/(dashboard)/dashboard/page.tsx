"use client";

import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { TrendingUpIcon, TrendingDownIcon, ActivityIcon, UsersIcon, ZapIcon, CheckCircleIcon } from "lucide-react";
import NumberFlow from "@number-flow/react";
import { motion } from "framer-motion";
import StatsCard from "@/components/dashboard/stats-card";
import BehavioralSignals from "@/components/dashboard/behavioral-signals";
import ResolutionChart from "@/components/dashboard/resolution-chart";
import RecentActivity from "@/components/dashboard/recent-activity";
import IssuesPredicted from "@/components/dashboard/issues-predicted";

const DashboardPage = () => {
    const stats = [
        {
            title: "Issues Resolved",
            value: 247,
            change: "+12.5%",
            trend: "up" as const,
            icon: CheckCircleIcon,
            description: "Autonomous resolutions this week"
        },
        {
            title: "Active Users",
            value: 8429,
            change: "+8.2%",
            trend: "up" as const,
            icon: UsersIcon,
            description: "Users monitored in real-time"
        },
        {
            title: "Satisfaction Rate",
            value: 94.2,
            suffix: "%",
            change: "+2.4%",
            trend: "up" as const,
            icon: ActivityIcon,
            description: "Zero-effort resolution rate"
        },
        {
            title: "Avg Response Time",
            value: 2.3,
            suffix: "s",
            change: "-0.8s",
            trend: "down" as const,
            icon: ZapIcon,
            description: "Predictive action speed"
        }
    ];

    return (
        <div className="space-y-6">
            <div>
                <h1 className="text-3xl font-bold">Dashboard</h1>
                <p className="text-muted-foreground mt-1">
                    Monitor behavioral intelligence and autonomous resolutions
                </p>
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
