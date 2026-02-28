"use client";

import { useMemo, useState } from "react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import {
    Table,
    TableBody,
    TableCell,
    TableHead,
    TableHeader,
    TableRow,
} from "@/components/ui/table";
import { useRominoWorkspace } from "@/hooks/use-romino-workspace";
import { findUserById, SignalStatus } from "@/lib/romino-state";
import { FilterIcon, SearchIcon, SparklesIcon } from "lucide-react";
import { toast } from "sonner";

const statusOptions: Array<SignalStatus | "all"> = ["all", "resolving", "monitoring", "resolved"];

const SignalsPage = () => {
    const { workspace, updateSignalStatus } = useRominoWorkspace();
    const [query, setQuery] = useState("");
    const [statusFilter, setStatusFilter] = useState<SignalStatus | "all">("all");

    const filteredSignals = useMemo(() => {
        const searchValue = query.trim().toLowerCase();

        return workspace.signals.filter((signal) => {
            const user = findUserById(workspace.users, signal.userId);
            const matchesStatus = statusFilter === "all" || signal.status === statusFilter;
            const haystack = [
                signal.id,
                signal.type,
                signal.location,
                signal.recommendation,
                user?.name,
                user?.email,
            ]
                .filter(Boolean)
                .join(" ")
                .toLowerCase();

            const matchesSearch = !searchValue || haystack.includes(searchValue);
            return matchesStatus && matchesSearch;
        });
    }, [query, statusFilter, workspace.signals, workspace.users]);

    const moveSignal = (signalId: string, nextStatus: SignalStatus) => {
        updateSignalStatus(signalId, nextStatus)
            .then((message) => {
                toast.success(
                    message ??
                        (nextStatus === "resolved"
                            ? `Signal ${signalId} marked as resolved.`
                            : `Signal ${signalId} moved to ${nextStatus}.`),
                );
            })
            .catch((error) => {
                toast.error(error instanceof Error ? error.message : "Unable to update signal.");
            });
    };

    const summary = {
        total: workspace.signals.length,
        highRisk: workspace.signals.filter((signal) => signal.severity === "high").length,
        active: workspace.signals.filter((signal) => signal.status !== "resolved").length,
    };

    return (
        <div className="space-y-6">
            <div>
                <h1 className="text-3xl font-bold">Behavioral Signals</h1>
                <p className="text-muted-foreground mt-1">
                    Triaging the live customer friction queue
                </p>
            </div>

            <div className="grid gap-4 md:grid-cols-3">
                <Card>
                    <CardHeader className="pb-3">
                        <CardTitle className="text-sm font-medium">Signals Captured</CardTitle>
                    </CardHeader>
                    <CardContent>
                        <div className="text-2xl font-bold">{summary.total}</div>
                        <p className="text-xs text-muted-foreground mt-1">Persisted in your workspace feed</p>
                    </CardContent>
                </Card>
                <Card>
                    <CardHeader className="pb-3">
                        <CardTitle className="text-sm font-medium">Open Intervention Queue</CardTitle>
                    </CardHeader>
                    <CardContent>
                        <div className="text-2xl font-bold">{summary.active}</div>
                        <p className="text-xs text-muted-foreground mt-1">Signals still waiting on a resolution</p>
                    </CardContent>
                </Card>
                <Card>
                    <CardHeader className="pb-3">
                        <CardTitle className="text-sm font-medium">High Severity</CardTitle>
                    </CardHeader>
                    <CardContent>
                        <div className="text-2xl font-bold">{summary.highRisk}</div>
                        <p className="text-xs text-muted-foreground mt-1">Accounts most likely to churn</p>
                    </CardContent>
                </Card>
            </div>

            <Card>
                <CardHeader>
                    <div className="flex flex-col gap-4 lg:flex-row lg:items-center lg:justify-between">
                        <div>
                            <CardTitle>Signal Command Center</CardTitle>
                            <CardDescription>
                                Search, filter, and move signals through the intervention pipeline
                            </CardDescription>
                        </div>
                        <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
                            <div className="relative">
                                <SearchIcon className="absolute left-3 top-1/2 -translate-y-1/2 h-4 w-4 text-muted-foreground" />
                                <Input
                                    placeholder="Search users, locations, signals..."
                                    className="pl-9 w-full sm:w-72"
                                    value={query}
                                    onChange={(event) => setQuery(event.target.value)}
                                />
                            </div>
                            <div className="flex items-center gap-2 rounded-lg border px-2 py-1">
                                <FilterIcon className="h-4 w-4 text-muted-foreground" />
                                {statusOptions.map((option) => (
                                    <Button
                                        key={option}
                                        size="sm"
                                        variant={statusFilter === option ? "default" : "ghost"}
                                        onClick={() => setStatusFilter(option)}
                                        className="capitalize"
                                    >
                                        {option}
                                    </Button>
                                ))}
                            </div>
                        </div>
                    </div>
                </CardHeader>
                <CardContent>
                    <Table>
                        <TableHeader>
                            <TableRow>
                                <TableHead>Signal</TableHead>
                                <TableHead>Customer</TableHead>
                                <TableHead>Severity</TableHead>
                                <TableHead>Status</TableHead>
                                <TableHead>Confidence</TableHead>
                                <TableHead>Recommendation</TableHead>
                                <TableHead className="text-right">Actions</TableHead>
                            </TableRow>
                        </TableHeader>
                        <TableBody>
                            {filteredSignals.map((signal) => {
                                const user = findUserById(workspace.users, signal.userId);

                                return (
                                    <TableRow key={signal.id}>
                                        <TableCell>
                                            <div>
                                                <div className="font-medium">{signal.id}</div>
                                                <div className="text-xs text-muted-foreground">
                                                    {signal.type} in {signal.location}
                                                </div>
                                            </div>
                                        </TableCell>
                                        <TableCell>
                                            <div>
                                                <div>{user?.name ?? signal.userId}</div>
                                                <div className="text-xs text-muted-foreground">{signal.time}</div>
                                            </div>
                                        </TableCell>
                                        <TableCell>
                                            <Badge
                                                variant={
                                                    signal.severity === "high"
                                                        ? "destructive"
                                                        : signal.severity === "medium"
                                                        ? "default"
                                                        : "secondary"
                                                }
                                            >
                                                {signal.severity}
                                            </Badge>
                                        </TableCell>
                                        <TableCell>
                                            <Badge variant={signal.status === "resolved" ? "outline" : "default"}>
                                                {signal.status}
                                            </Badge>
                                        </TableCell>
                                        <TableCell>{signal.confidence}%</TableCell>
                                        <TableCell className="max-w-xs text-sm text-muted-foreground">
                                            {signal.recommendation}
                                        </TableCell>
                                        <TableCell className="text-right">
                                            <div className="flex justify-end gap-2">
                                                {signal.status !== "resolved" ? (
                                                    <Button
                                                        size="sm"
                                                        variant="outline"
                                                        onClick={() => moveSignal(signal.id, "resolved")}
                                                    >
                                                        Resolve
                                                    </Button>
                                                ) : (
                                                    <Button
                                                        size="sm"
                                                        variant="outline"
                                                        onClick={() => moveSignal(signal.id, "monitoring")}
                                                    >
                                                        Reopen
                                                    </Button>
                                                )}
                                                {signal.status === "monitoring" ? (
                                                    <Button
                                                        size="sm"
                                                        onClick={() => moveSignal(signal.id, "resolving")}
                                                    >
                                                        <SparklesIcon className="mr-2 h-4 w-4" />
                                                        Escalate AI
                                                    </Button>
                                                ) : null}
                                            </div>
                                        </TableCell>
                                    </TableRow>
                                );
                            })}
                            {filteredSignals.length === 0 ? (
                                <TableRow>
                                    <TableCell colSpan={7} className="py-10 text-center text-muted-foreground">
                                        No signals match the current filters.
                                    </TableCell>
                                </TableRow>
                            ) : null}
                        </TableBody>
                    </Table>
                </CardContent>
            </Card>
        </div>
    );
};

export default SignalsPage;
