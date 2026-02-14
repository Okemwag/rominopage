"use client";

import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { SearchIcon, FilterIcon, UserIcon } from "lucide-react";
import { Avatar, AvatarFallback } from "@/components/ui/avatar";
import {
    Table,
    TableBody,
    TableCell,
    TableHead,
    TableHeader,
    TableRow,
} from "@/components/ui/table";

const users = [
    { id: "user_8429", name: "Alex Johnson", email: "alex@example.com", status: "active", satisfaction: 96, issues: 2, lastSeen: "2 min ago" },
    { id: "user_7821", name: "Sarah Chen", email: "sarah@example.com", status: "active", satisfaction: 94, issues: 1, lastSeen: "5 min ago" },
    { id: "user_9234", name: "Michael Brown", email: "michael@example.com", status: "active", satisfaction: 98, issues: 0, lastSeen: "8 min ago" },
    { id: "user_6543", name: "Emma Davis", email: "emma@example.com", status: "idle", satisfaction: 92, issues: 3, lastSeen: "12 min ago" },
    { id: "user_5432", name: "James Wilson", email: "james@example.com", status: "active", satisfaction: 95, issues: 1, lastSeen: "15 min ago" },
    { id: "user_4321", name: "Olivia Martinez", email: "olivia@example.com", status: "active", satisfaction: 97, issues: 0, lastSeen: "18 min ago" },
    { id: "user_3210", name: "William Taylor", email: "william@example.com", status: "idle", satisfaction: 89, issues: 4, lastSeen: "22 min ago" },
    { id: "user_2109", name: "Sophia Anderson", email: "sophia@example.com", status: "active", satisfaction: 93, issues: 2, lastSeen: "25 min ago" },
];

const UsersPage = () => {
    return (
        <div className="space-y-6">
            <div>
                <h1 className="text-3xl font-bold">Users</h1>
                <p className="text-muted-foreground mt-1">
                    Monitor user satisfaction and behavioral patterns
                </p>
            </div>

            <div className="grid gap-4 md:grid-cols-3">
                <Card>
                    <CardHeader className="pb-3">
                        <CardTitle className="text-sm font-medium">Total Users</CardTitle>
                    </CardHeader>
                    <CardContent>
                        <div className="text-2xl font-bold">8,429</div>
                        <p className="text-xs text-muted-foreground mt-1">+12.5% from last week</p>
                    </CardContent>
                </Card>
                <Card>
                    <CardHeader className="pb-3">
                        <CardTitle className="text-sm font-medium">Active Now</CardTitle>
                    </CardHeader>
                    <CardContent>
                        <div className="text-2xl font-bold">1,234</div>
                        <p className="text-xs text-muted-foreground mt-1">Real-time monitoring</p>
                    </CardContent>
                </Card>
                <Card>
                    <CardHeader className="pb-3">
                        <CardTitle className="text-sm font-medium">Avg Satisfaction</CardTitle>
                    </CardHeader>
                    <CardContent>
                        <div className="text-2xl font-bold">94.2%</div>
                        <p className="text-xs text-muted-foreground mt-1">+2.4% improvement</p>
                    </CardContent>
                </Card>
            </div>

            <Card>
                <CardHeader>
                    <div className="flex items-center justify-between">
                        <div>
                            <CardTitle>All Users</CardTitle>
                            <CardDescription>
                                Manage and monitor user satisfaction metrics
                            </CardDescription>
                        </div>
                        <div className="flex items-center gap-2">
                            <div className="relative">
                                <SearchIcon className="absolute left-3 top-1/2 -translate-y-1/2 h-4 w-4 text-muted-foreground" />
                                <Input placeholder="Search users..." className="pl-9 w-64" />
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
                                <TableHead>User</TableHead>
                                <TableHead>Email</TableHead>
                                <TableHead>Status</TableHead>
                                <TableHead>Satisfaction</TableHead>
                                <TableHead>Issues</TableHead>
                                <TableHead>Last Seen</TableHead>
                            </TableRow>
                        </TableHeader>
                        <TableBody>
                            {users.map((user) => (
                                <TableRow key={user.id}>
                                    <TableCell>
                                        <div className="flex items-center gap-3">
                                            <Avatar className="h-8 w-8">
                                                <AvatarFallback className="bg-blue-500/10 text-blue-500 text-xs">
                                                    {user.name.split(' ').map(n => n[0]).join('')}
                                                </AvatarFallback>
                                            </Avatar>
                                            <div>
                                                <div className="font-medium">{user.name}</div>
                                                <div className="text-xs text-muted-foreground">{user.id}</div>
                                            </div>
                                        </div>
                                    </TableCell>
                                    <TableCell className="text-muted-foreground">{user.email}</TableCell>
                                    <TableCell>
                                        <Badge variant={user.status === "active" ? "default" : "secondary"}>
                                            {user.status}
                                        </Badge>
                                    </TableCell>
                                    <TableCell>
                                        <div className="flex items-center gap-2">
                                            <div className="text-sm font-medium">{user.satisfaction}%</div>
                                            <div className="w-16 h-1.5 bg-muted rounded-full overflow-hidden">
                                                <div 
                                                    className="h-full bg-blue-500 rounded-full"
                                                    style={{ width: `${user.satisfaction}%` }}
                                                />
                                            </div>
                                        </div>
                                    </TableCell>
                                    <TableCell>
                                        {user.issues > 0 ? (
                                            <Badge variant="destructive">{user.issues}</Badge>
                                        ) : (
                                            <span className="text-muted-foreground">—</span>
                                        )}
                                    </TableCell>
                                    <TableCell className="text-muted-foreground">{user.lastSeen}</TableCell>
                                </TableRow>
                            ))}
                        </TableBody>
                    </Table>
                </CardContent>
            </Card>
        </div>
    );
};

export default UsersPage;
