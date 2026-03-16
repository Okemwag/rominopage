"use client";

import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { motion } from "framer-motion";
import { CheckCircleIcon, ZapIcon, AlertCircleIcon, TrendingUpIcon } from "lucide-react";
import { cn } from "@/lib";
import { useRominoWorkspace } from "@/hooks/use-romino-workspace";

const RecentActivity = () => {
    const { workspace } = useRominoWorkspace();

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
                        Latest autonomous decisions and operator interventions
                    </CardDescription>
                </CardHeader>
                <CardContent>
                    <div className="space-y-4">
                        {workspace.activities.slice(0, 6).map((activity) => {
                            const Icon =
                                activity.type === "resolution"
                                    ? CheckCircleIcon
                                    : activity.type === "prediction"
                                    ? AlertCircleIcon
                                    : activity.type === "optimization"
                                    ? TrendingUpIcon
                                    : ZapIcon;
                            const color =
                                activity.type === "resolution"
                                    ? "text-green-500"
                                    : activity.type === "prediction"
                                    ? "text-yellow-500"
                                    : activity.type === "optimization"
                                    ? "text-blue-500"
                                    : "text-purple-500";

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
                                        <Icon className={cn("h-4 w-4", color)} />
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
