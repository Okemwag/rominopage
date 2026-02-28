"use client";

import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { motion } from "framer-motion";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { ArrowRightIcon } from "lucide-react";
import Link from "next/link";
import { useRominoWorkspace } from "@/hooks/use-romino-workspace";
import { findUserById, rankSignals } from "@/lib/romino-state";

const BehavioralSignals = () => {
    const { workspace } = useRominoWorkspace();
    const signals = rankSignals(workspace).slice(0, 5);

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
                                Highest-value customer friction patterns in the queue
                            </CardDescription>
                        </div>
                        <Button variant="ghost" size="sm" asChild>
                            <Link href="/dashboard/signals">
                                View all
                                <ArrowRightIcon className="ml-2 h-4 w-4" />
                            </Link>
                        </Button>
                    </div>
                </CardHeader>
                <CardContent>
                    <div className="space-y-4">
                        {signals.map((signal) => {
                            const user = findUserById(workspace.users, signal.userId);

                            return (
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
                                            {user?.name ?? signal.userId} • {signal.location}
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
                            );
                        })}
                    </div>
                </CardContent>
            </Card>
        </motion.div>
    );
};

export default BehavioralSignals;
