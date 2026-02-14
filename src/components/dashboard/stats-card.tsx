"use client";

import { Card, CardContent } from "@/components/ui/card";
import { TrendingUpIcon, TrendingDownIcon, LucideIcon } from "lucide-react";
import NumberFlow from "@number-flow/react";
import { motion } from "framer-motion";
import { cn } from "@/lib";

interface StatCardProps {
    stat: {
        title: string;
        value: number;
        suffix?: string;
        change: string;
        trend: "up" | "down";
        icon: LucideIcon;
        description: string;
    };
    index: number;
}

const StatsCard = ({ stat, index }: StatCardProps) => {
    const Icon = stat.icon;
    const TrendIcon = stat.trend === "up" ? TrendingUpIcon : TrendingDownIcon;

    return (
        <motion.div
            initial={{ opacity: 0, y: 20 }}
            animate={{ opacity: 1, y: 0 }}
            transition={{ duration: 0.3, delay: index * 0.1 }}
        >
            <Card className="relative overflow-hidden">
                <div className="absolute top-0 right-0 w-32 h-32 bg-blue-500/5 rounded-full blur-3xl -z-10" />
                <CardContent className="p-6">
                    <div className="flex items-center justify-between">
                        <div className="flex items-center gap-2">
                            <div className="p-2 rounded-lg bg-blue-500/10">
                                <Icon className="h-4 w-4 text-blue-500" />
                            </div>
                        </div>
                        <div className={cn(
                            "flex items-center gap-1 text-xs font-medium",
                            stat.trend === "up" ? "text-green-500" : "text-red-500"
                        )}>
                            <TrendIcon className="h-3 w-3" />
                            {stat.change}
                        </div>
                    </div>
                    <div className="mt-4">
                        <p className="text-sm text-muted-foreground">{stat.title}</p>
                        <div className="flex items-baseline gap-2 mt-1">
                            <NumberFlow
                                value={stat.value}
                                suffix={stat.suffix}
                                className="text-3xl font-bold"
                                format={{
                                    minimumFractionDigits: 0,
                                    maximumFractionDigits: 1,
                                }}
                            />
                        </div>
                        <p className="text-xs text-muted-foreground mt-2">
                            {stat.description}
                        </p>
                    </div>
                </CardContent>
            </Card>
        </motion.div>
    );
};

export default StatsCard;
