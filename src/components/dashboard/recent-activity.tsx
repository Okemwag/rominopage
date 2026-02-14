"use client";

import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { motion } from "framer-motion";
import { CheckCircleIcon, ZapIcon, AlertCircleIcon, TrendingUpIcon } from "lucide-react";
import { cn } from "@/lib";

const activities = [
    {
        id: 1,
        type: "resolution",
        message: "Auto-resolved hesitation in checkout flow",
        user: "user_8429",
        time: "2 minutes ago",
        icon: CheckCircleIcon,
        color: "text-green-500"
    },
    {
        id: 2,
        type: "prediction",
        message: "Predicted potential issue in payment form",
        user: "user_7821",
        time: "5 minutes ago",
        icon: AlertCircleIcon,
        color: "text-yellow-500"
    },
    {
        id: 3,
        type: "resolution",
        message: "Resolved repetition pattern in settings",
        user: "user_9234",
        time: "8 minutes ago",
        icon: CheckCircleIcon,
        color: "text-green-500"
    },
    {
        id: 4,
        type: "optimization",
        message: "Satisfaction rate increased by 2.4%",
        user: "system",
        time: "12 minutes ago",
        icon: TrendingUpIcon,
        color: "text-blue-500"
    },
    {
        id: 5,
        type: "action",
        message: "Autonomous action taken for user_6543",
        user: "AI Agent",
        time: "15 minutes ago",
        icon: ZapIcon,
        color: "text-purple-500"
    },
    {
        id: 6,
        type: "resolution",
        message: "Resolved delay issue in dashboard load",
        user: "user_5432",
        time: "18 minutes ago",
        icon: CheckCircleIcon,
        color: "text-green-500"
    }
];

const RecentActivity = () => {
    return (
        <motion.div
            initial={{ opacity: 0, y: 20 }}
            animate={{ opacity: 1, y: 0 }}
            transition={{ duration: 0.3, delay: 0.7 }}
        >
            <Card>
                <CardHeader>
                    <CardTitle>Recent Activity</CardTitle>
                    <CardDescription>
                        Latest autonomous actions and resolutions
                    </CardDescription>
                </CardHeader>
                <CardContent>
                    <div className="space-y-4">
                        {activities.map((activity, index) => {
                            const Icon = activity.icon;
                            return (
                                <div
                                    key={activity.id}
                                    className="flex gap-3"
                                >
                                    <div className={cn(
                                        "flex h-9 w-9 shrink-0 items-center justify-center rounded-lg",
                                        activity.type === "resolution" && "bg-green-500/10",
                                        activity.type === "prediction" && "bg-yellow-500/10",
                                        activity.type === "optimization" && "bg-blue-500/10",
                                        activity.type === "action" && "bg-purple-500/10"
                                    )}>
                                        <Icon className={cn("h-4 w-4", activity.color)} />
                                    </div>
                                    <div className="flex-1 space-y-1">
                                        <p className="text-sm font-medium leading-none">
                                            {activity.message}
                                        </p>
                                        <p className="text-xs text-muted-foreground">
                                            {activity.user} • {activity.time}
                                        </p>
                                    </div>
                                </div>
                            );
                        })}
                    </div>
                </CardContent>
            </Card>
        </motion.div>
    );
};

export default RecentActivity;
