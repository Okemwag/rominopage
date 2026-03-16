"use client";

import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { motion } from "framer-motion";
import { Progress } from "@/components/ui/progress";
import { AlertCircleIcon, CheckCircleIcon, ClockIcon } from "lucide-react";
import { useRominoWorkspace } from "@/hooks/use-romino-workspace";
import { buildIssueBreakdown } from "@/lib/romino-state";

const IssuesPredicted = () => {
    const { workspace } = useRominoWorkspace();
    const issues = buildIssueBreakdown(workspace);

    return (
        <motion.div
            initial={{ opacity: 0, y: 20 }}
            animate={{ opacity: 1, y: 0 }}
            transition={{ duration: 0.3, delay: 0.5 }}
            className="lg:col-span-3"
        >
            <Card>
                <CardHeader>
                    <CardTitle>Issues Predicted</CardTitle>
                    <CardDescription>
                        Resolution progress by behavioral signal type
                    </CardDescription>
                </CardHeader>
                <CardContent className="space-y-6">
                    {issues.map((issue, index) => {
                        const percentage = (issue.resolved / issue.count) * 100;
                        return (
                            <div key={issue.type} className="space-y-2">
                                <div className="flex items-center justify-between">
                                    <div className="flex items-center gap-2">
                                        {issue.status === "resolved" ? (
                                            <CheckCircleIcon className="h-4 w-4 text-green-500" />
                                        ) : issue.status === "active" ? (
                                            <ClockIcon className="h-4 w-4 text-blue-500" />
                                        ) : (
                                            <AlertCircleIcon className="h-4 w-4 text-yellow-500" />
                                        )}
                                        <span className="text-sm font-medium">{issue.type}</span>
                                    </div>
                                    <span className="text-sm text-muted-foreground">
                                        {issue.resolved}/{issue.count}
                                    </span>
                                </div>
                                <Progress value={percentage} className="h-2" />
                            </div>
                        );
                    })}
                </CardContent>
            </Card>
        </motion.div>
    );
};

export default IssuesPredicted;
