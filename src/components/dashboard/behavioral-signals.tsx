"use client";

import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { motion } from "framer-motion";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { ArrowRightIcon } from "lucide-react";

const signals = [
    {
        id: 1,
        type: "Hesitation",
        user: "user_8429",
        location: "Checkout Flow",
        time: "2 min ago",
        status: "resolving",
        severity: "medium"
    },
    {
        id: 2,
        type: "Repetition",
        user: "user_7821",
        location: "Settings Page",
        time: "5 min ago",
        status: "resolved",
        severity: "low"
    },
    {
        id: 3,
        type: "Reversal",
        user: "user_9234",
        location: "Payment Form",
        time: "8 min ago",
        status: "resolved",
        severity: "high"
    },
    {
        id: 4,
        type: "Delay",
        user: "user_6543",
        location: "Dashboard",
        time: "12 min ago",
        status: "monitoring",
        severity: "low"
    },
    {
        id: 5,
        type: "Hesitation",
        user: "user_5432",
        location: "Profile Edit",
        time: "15 min ago",
        status: "resolved",
        severity: "medium"
    }
];

const BehavioralSignals = () => {
    return (
        <motion.div
            initial={{ opacity: 0, y: 20 }}
            animate={{ opacity: 1, y: 0 }}
            transition={{ duration: 0.3, delay: 0.6 }}
        >
            <Card>
                <CardHeader>
                    <div className="flex items-center justify-between">
                        <div>
                            <CardTitle>Behavioral Signals</CardTitle>
                            <CardDescription>
                                Real-time user behavior patterns
                            </CardDescription>
                        </div>
                        <Button variant="ghost" size="sm">
                            View all
                            <ArrowRightIcon className="ml-2 h-4 w-4" />
                        </Button>
                    </div>
                </CardHeader>
                <CardContent>
                    <div className="space-y-4">
                        {signals.map((signal) => (
                            <div
                                key={signal.id}
                                className="flex items-center justify-between p-3 rounded-lg border border-border/50 hover:border-border transition-colors"
                            >
                                <div className="flex items-center gap-3">
                                    <div className="flex flex-col">
                                        <div className="flex items-center gap-2">
                                            <span className="text-sm font-medium">{signal.type}</span>
                                            <Badge
                                                variant={
                                                    signal.severity === "high"
                                                        ? "destructive"
                                                        : signal.severity === "medium"
                                                        ? "default"
                                                        : "secondary"
                                                }
                                                className="text-xs"
                                            >
                                                {signal.severity}
                                            </Badge>
                                        </div>
                                        <span className="text-xs text-muted-foreground mt-1">
                                            {signal.user} • {signal.location}
                                        </span>
                                    </div>
                                </div>
                                <div className="flex items-center gap-3">
                                    <span className="text-xs text-muted-foreground">
                                        {signal.time}
                                    </span>
                                    <Badge
                                        variant={signal.status === "resolved" ? "outline" : "default"}
                                        className="text-xs"
                                    >
                                        {signal.status}
                                    </Badge>
                                </div>
                            </div>
                        ))}
                    </div>
                </CardContent>
            </Card>
        </motion.div>
    );
};

export default BehavioralSignals;
