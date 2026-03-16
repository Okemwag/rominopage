"use client";

import { useMemo, useState } from "react";
import { Avatar, AvatarFallback } from "@/components/ui/avatar";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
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
import { FilterIcon, SearchIcon } from "lucide-react";
import { toast } from "sonner";

const UsersPage = () => {
    const { workspace, triggerRecovery } = useRominoWorkspace();
    const [query, setQuery] = useState("");
    const [statusFilter, setStatusFilter] = useState<"all" | "active" | "idle" | "at-risk">("all");

    const filteredUsers = useMemo(() => {
        const searchValue = query.trim().toLowerCase();

        return workspace.users.filter((user) => {
            const matchesStatus = statusFilter === "all" || user.status === statusFilter;
            const matchesSearch =
                !searchValue ||
                [user.id, user.name, user.email, user.segment].join(" ").toLowerCase().includes(searchValue);

            return matchesStatus && matchesSearch;
        });
    }, [query, statusFilter, workspace.users]);

    const runRecovery = (userId: string) => {
        triggerRecovery(userId)
            .then((message) => {
                toast.success(message ?? "Retention playbook triggered for this customer.");
            })
            .catch((error) => {
                toast.error(error instanceof Error ? error.message : "Unable to trigger recovery.");
            });
    };

    const totalRevenue = workspace.users.reduce((total, user) => total + user.monthlyRevenue, 0);
    const avgSatisfaction =
        workspace.users.reduce((total, user) => total + user.satisfaction, 0) / Math.max(workspace.users.length, 1);

    return (
        <div className="space-y-6">
            <div>
                <h1 className="text-3xl font-bold">Users</h1>
                <p className="text-muted-foreground mt-1">
                    Customer health, risk, and intervention management
                </p>
            </div>

            <div className="grid gap-4 md:grid-cols-3">
                <Card>
                    <CardHeader className="pb-3">
                        <CardTitle className="text-sm font-medium">Total Users</CardTitle>
                    </CardHeader>
                    <CardContent>
                        <div className="text-2xl font-bold">{workspace.users.length}</div>
                        <p className="text-xs text-muted-foreground mt-1">${totalRevenue.toLocaleString()} MRR monitored</p>
                    </CardContent>
                </Card>
                <Card>
                    <CardHeader className="pb-3">
                        <CardTitle className="text-sm font-medium">At-Risk Accounts</CardTitle>
                    </CardHeader>
                    <CardContent>
                        <div className="text-2xl font-bold">
                            {workspace.users.filter((user) => user.status === "at-risk").length}
                        </div>
                        <p className="text-xs text-muted-foreground mt-1">Prioritize these accounts first</p>
                    </CardContent>
                </Card>
                <Card>
                    <CardHeader className="pb-3">
                        <CardTitle className="text-sm font-medium">Avg Satisfaction</CardTitle>
                    </CardHeader>
                    <CardContent>
                        <div className="text-2xl font-bold">{avgSatisfaction.toFixed(1)}%</div>
                        <p className="text-xs text-muted-foreground mt-1">Live average across the workspace</p>
                    </CardContent>
                </Card>
            </div>

            <Card>
                <CardHeader>
                    <div className="flex flex-col gap-4 lg:flex-row lg:items-center lg:justify-between">
                        <div>
                            <CardTitle>Customer Health Grid</CardTitle>
                        </div>
                        <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
                            <div className="relative">
                                <SearchIcon className="absolute left-3 top-1/2 -translate-y-1/2 h-4 w-4 text-muted-foreground" />
                                <Input
                                    placeholder="Search users..."
                                    className="pl-9 w-full sm:w-72"
                                    value={query}
                                    onChange={(event) => setQuery(event.target.value)}
                                />
                            </div>
                            <div className="flex items-center gap-1 rounded-lg border p-1">
                                <FilterIcon className="mx-1 h-4 w-4 text-muted-foreground" />
                                {["all", "active", "idle", "at-risk"].map((option) => (
                                    <Button
                                        key={option}
                                        size="sm"
                                        variant={statusFilter === option ? "default" : "ghost"}
                                        className="capitalize"
                                        onClick={() => setStatusFilter(option as typeof statusFilter)}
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
                                <TableHead>User</TableHead>
                                <TableHead>Segment</TableHead>
                                <TableHead>Status</TableHead>
                                <TableHead>Satisfaction</TableHead>
                                <TableHead>Issues</TableHead>
                                <TableHead>MRR</TableHead>
                                <TableHead>Last Seen</TableHead>
                                <TableHead className="text-right">Action</TableHead>
                            </TableRow>
                        </TableHeader>
                        <TableBody>
                            {filteredUsers.map((user) => (
                                <TableRow key={user.id}>
                                    <TableCell>
                                        <div className="flex items-center gap-3">
                                            <Avatar className="h-8 w-8">
                                                <AvatarFallback className="bg-blue-500/10 text-blue-500 text-xs">
                                                    {user.name.split(" ").map((name) => name[0]).join("")}
                                                </AvatarFallback>
                                            </Avatar>
                                            <div>
                                                <div className="font-medium">{user.name}</div>
                                                <div className="text-xs text-muted-foreground">{user.email}</div>
                                            </div>
                                        </div>
                                    </TableCell>
                                    <TableCell>{user.segment}</TableCell>
                                    <TableCell>
                                        <Badge variant={user.status === "active" ? "default" : "secondary"}>
                                            {user.status}
                                        </Badge>
                                    </TableCell>
                                    <TableCell>
                                        <div className="flex items-center gap-2">
                                            <div className="text-sm font-medium">{user.satisfaction}%</div>
                                            <div className="w-20 h-1.5 bg-muted rounded-full overflow-hidden">
                                                <div
                                                    className={
                                                        user.satisfaction >= 95
                                                            ? "h-full bg-emerald-500 rounded-full"
                                                            : user.satisfaction >= 90
                                                            ? "h-full bg-blue-500 rounded-full"
                                                            : "h-full bg-amber-500 rounded-full"
                                                    }
                                                    style={{ width: `${user.satisfaction}%` }}
                                                />
                                            </div>
                                        </div>
                                    </TableCell>
                                    <TableCell>
                                        {user.issues > 0 ? (
                                            <Badge variant={user.issues >= 3 ? "destructive" : "outline"}>{user.issues}</Badge>
                                        ) : (
                                            <span className="text-muted-foreground">0</span>
                                        )}
                                    </TableCell>
                                    <TableCell>${user.monthlyRevenue.toLocaleString()}</TableCell>
                                    <TableCell className="text-muted-foreground">{user.lastSeen}</TableCell>
                                    <TableCell className="text-right">
                                        <Button
                                            size="sm"
                                            variant="outline"
                                            onClick={() => runRecovery(user.id)}
                                        >
                                            Trigger Recovery
                                        </Button>
                                    </TableCell>
                                </TableRow>
                            ))}
                            {filteredUsers.length === 0 ? (
                                <TableRow>
                                    <TableCell colSpan={8} className="py-10 text-center text-muted-foreground">
                                        No users match the current filters.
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

export default UsersPage;
