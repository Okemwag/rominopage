"use client";

import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { SearchIcon, FilterIcon } from "lucide-react";
import {
    Table,
    TableBody,
    TableCell,
    TableHead,
    TableHeader,
    TableRow,
} from "@/components/ui/table";

const signals = [
    { id: "SIG-001", type: "Hesitation", user: "user_8429", location: "Checkout Flow", severity: "high", status: "resolving", time: "2 min ago" },
    { id: "SIG-002", type: "Repetition", user: "user_7821", location: "Settings Page", severity: "medium", status: "resolved", time: "5 min ago" },
    { id: "SIG-003", type: "Reversal", user: "user_9234", location: "Payment Form", severity: "high", status: "resolved", time: "8 min ago" },
    { id: "SIG-004", type: "Delay", user: "user_6543", location: "Dashboard", severity: "low", status: "monitoring", time: "12 min ago" },
    { id: "SIG-005", type: "Hesitation", user: "user_5432", location: "Profile Edit", severity: "medium", status: "resolved", time: "15 min ago" },
    { id: "SIG-006", type: "Repetition", user: "user_4321", location: "Search Bar", severity: "low", status: "resolved", time: "18 min ago" },
    { id: "SIG-007", type: "Reversal", user: "user_3210", location: "Cart Page", severity: "high", status: "resolving", time: "22 min ago" },
    { id: "SIG-008", type: "Delay", user: "user_2109", location: "Login Flow", severity: "medium", status: "monitoring", time: "25 min ago" },
];

const SignalsPage = () => {
    return (
        <div className="space-y-6">
            <div>
                <h1 className="text-3xl font-bold">Behavioral Signals</h1>
                <p className="text-muted-foreground mt-1">
                    Monitor and analyze user behavior patterns in real-time
                </p>
            </div>

            <Card>
                <CardHeader>
                    <div className="flex items-center justify-between">
                        <div>
                            <CardTitle>All Signals</CardTitle>
                            <CardDescription>
                                Real-time behavioral indicators from user interactions
                            </CardDescription>
                        </div>
                        <div className="flex items-center gap-2">
                            <div className="relative">
                                <SearchIcon className="absolute left-3 top-1/2 -translate-y-1/2 h-4 w-4 text-muted-foreground" />
                                <Input placeholder="Search signals..." className="pl-9 w-64" />
                            </div>
                            <Button variant="outline" size="icon">
                                <FilterIcon className="h-4 w-4" />
                            </Button>
                        </div>
                    </div>
                </CardHeader>
                <CardContent>
                    <Table>
                        <TableHeader>
                            <TableRow>
                                <TableHead>Signal ID</TableHead>
                                <TableHead>Type</TableHead>
                                <TableHead>User</TableHead>
                                <TableHead>Location</TableHead>
                                <TableHead>Severity</TableHead>
                                <TableHead>Status</TableHead>
                                <TableHead>Time</TableHead>
                            </TableRow>
                        </TableHeader>
                        <TableBody>
                            {signals.map((signal) => (
                                <TableRow key={signal.id}>
                                    <TableCell className="font-medium">{signal.id}</TableCell>
                                    <TableCell>{signal.type}</TableCell>
                                    <TableCell className="text-muted-foreground">{signal.user}</TableCell>
                                    <TableCell>{signal.location}</TableCell>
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
                                    <TableCell className="text-muted-foreground">{signal.time}</TableCell>
                                </TableRow>
                            ))}
                        </TableBody>
                    </Table>
                </CardContent>
            </Card>
        </div>
    );
};

export default SignalsPage;
