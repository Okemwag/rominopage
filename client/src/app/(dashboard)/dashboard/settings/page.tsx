"use client";

import { useEffect, useState } from "react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Separator } from "@/components/ui/separator";
import { Switch } from "@/components/ui/switch";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { useRominoWorkspace } from "@/hooks/use-romino-workspace";
import { toast } from "sonner";

const SettingsPage = () => {
    const {
        workspace,
        updateSettingsSection,
        rotateProviderSecrets,
        addTeamMember,
        removeTeamMember,
    } = useRominoWorkspace();
    const [inviteEmail, setInviteEmail] = useState("");
    const [generalDraft, setGeneralDraft] = useState(workspace.settings.general);
    const [aiDraft, setAiDraft] = useState(workspace.settings.ai);
    const [notificationDraft, setNotificationDraft] = useState(workspace.settings.notifications);

    useEffect(() => {
        setGeneralDraft(workspace.settings.general);
        setAiDraft(workspace.settings.ai);
        setNotificationDraft(workspace.settings.notifications);
    }, [workspace.settings]);

    const saveChanges = async (
        section: "general" | "ai" | "notifications",
        values: Record<string, unknown>,
        fallbackMessage: string,
    ) => {
        try {
            const message = await updateSettingsSection(section, values);
            toast.success(message ?? fallbackMessage);
        } catch (error) {
            toast.error(error instanceof Error ? error.message : "Unable to save settings.");
        }
    };

    const handleAddTeamMember = () => {
        const normalizedEmail = inviteEmail.trim().toLowerCase();

        if (!normalizedEmail) {
            toast.error("Enter an email address.");
            return;
        }

        addTeamMember(normalizedEmail)
            .then((message) => {
                setInviteEmail("");
                toast.success(message ?? "Team invite added to the workspace roster.");
            })
            .catch((error) => {
                toast.error(error instanceof Error ? error.message : "Unable to add team member.");
            });
    };

    const handleRemoveTeamMember = (email: string) => {
        removeTeamMember(email)
            .then((message) => {
                toast.success(message ?? "Team member removed.");
            })
            .catch((error) => {
                toast.error(error instanceof Error ? error.message : "Unable to remove team member.");
            });
    };

    return (
        <div className="space-y-6">
            <div>
                <h1 className="text-3xl font-bold">Settings</h1>
                <p className="text-muted-foreground mt-1">
                    Persisted configuration for operators, AI agents, and workspace delivery
                </p>
            </div>

            <Tabs defaultValue="general" className="space-y-6">
                <TabsList>
                    <TabsTrigger value="general">General</TabsTrigger>
                    <TabsTrigger value="ai">AI Agents</TabsTrigger>
                    <TabsTrigger value="notifications">Notifications</TabsTrigger>
                    <TabsTrigger value="team">Team</TabsTrigger>
                    <TabsTrigger value="security">Security</TabsTrigger>
                </TabsList>

                <TabsContent value="general" className="space-y-6">
                    <Card>
                        <CardHeader>
                            <CardTitle>Profile Information</CardTitle>
                            <CardDescription>
                                Update your operator profile and default outbound identity
                            </CardDescription>
                        </CardHeader>
                        <CardContent className="space-y-4">
                            <div className="grid gap-4 md:grid-cols-2">
                                <div className="space-y-2">
                                    <Label htmlFor="firstName">First Name</Label>
                                    <Input
                                        id="firstName"
                                        value={generalDraft.firstName}
                                        onChange={(event) =>
                                            setGeneralDraft((current) => ({
                                                ...current,
                                                firstName: event.target.value,
                                            }))
                                        }
                                    />
                                </div>
                                <div className="space-y-2">
                                    <Label htmlFor="lastName">Last Name</Label>
                                    <Input
                                        id="lastName"
                                        value={generalDraft.lastName}
                                        onChange={(event) =>
                                            setGeneralDraft((current) => ({
                                                ...current,
                                                lastName: event.target.value,
                                            }))
                                        }
                                    />
                                </div>
                            </div>
                            <div className="space-y-2">
                                <Label htmlFor="email">Email</Label>
                                <Input
                                    id="email"
                                    type="email"
                                    value={generalDraft.email}
                                    onChange={(event) =>
                                        setGeneralDraft((current) => ({
                                            ...current,
                                            email: event.target.value,
                                        }))
                                    }
                                />
                            </div>
                            <div className="space-y-2">
                                <Label htmlFor="company">Company</Label>
                                <Input
                                    id="company"
                                    value={generalDraft.company}
                                    onChange={(event) =>
                                        setGeneralDraft((current) => ({
                                            ...current,
                                            company: event.target.value,
                                        }))
                                    }
                                />
                            </div>
                            <Button
                                onClick={() =>
                                    saveChanges(
                                        "general",
                                        {
                                            firstName: generalDraft.firstName,
                                            lastName: generalDraft.lastName,
                                            email: generalDraft.email,
                                            company: generalDraft.company,
                                        },
                                        "Profile settings saved.",
                                    )
                                }
                            >
                                Save Changes
                            </Button>
                        </CardContent>
                    </Card>

                    <Card>
                        <CardHeader>
                            <CardTitle>Workspace Settings</CardTitle>
                            <CardDescription>
                                Adjust the default workspace identity used in the dashboard
                            </CardDescription>
                        </CardHeader>
                        <CardContent className="space-y-4">
                            <div className="space-y-2">
                                <Label htmlFor="workspace">Workspace Name</Label>
                                <Input
                                    id="workspace"
                                    value={generalDraft.workspaceName}
                                    onChange={(event) =>
                                        setGeneralDraft((current) => ({
                                            ...current,
                                            workspaceName: event.target.value,
                                        }))
                                    }
                                />
                            </div>
                            <div className="space-y-2">
                                <Label htmlFor="timezone">Timezone</Label>
                                <Input
                                    id="timezone"
                                    value={generalDraft.timezone}
                                    onChange={(event) =>
                                        setGeneralDraft((current) => ({
                                            ...current,
                                            timezone: event.target.value,
                                        }))
                                    }
                                />
                            </div>
                            <Button
                                onClick={() =>
                                    saveChanges(
                                        "general",
                                        {
                                            workspaceName: generalDraft.workspaceName,
                                            timezone: generalDraft.timezone,
                                        },
                                        "Workspace settings updated.",
                                    )
                                }
                            >
                                Update Workspace
                            </Button>
                        </CardContent>
                    </Card>
                </TabsContent>

                <TabsContent value="ai" className="space-y-6">
                    <Card>
                        <CardHeader>
                            <CardTitle>AI Agent Configuration</CardTitle>
                            <CardDescription>
                                Tune the predictive engine that powers intervention timing
                            </CardDescription>
                        </CardHeader>
                        <CardContent className="space-y-6">
                            <div className="flex items-center justify-between">
                                <div className="space-y-0.5">
                                    <Label>Autonomous Resolution</Label>
                                    <p className="text-sm text-muted-foreground">
                                        Let the AI run recovery flows without waiting for approval
                                    </p>
                                </div>
                                <Switch
                                    checked={aiDraft.autonomousResolution}
                                    onCheckedChange={(value) =>
                                        setAiDraft((current) => ({
                                            ...current,
                                            autonomousResolution: value,
                                        }))
                                    }
                                />
                            </div>
                            <Separator />
                            <div className="flex items-center justify-between">
                                <div className="space-y-0.5">
                                    <Label>Predictive Analysis</Label>
                                    <p className="text-sm text-muted-foreground">
                                        Continuously infer churn risk from behavioral signals
                                    </p>
                                </div>
                                <Switch
                                    checked={aiDraft.predictiveAnalysis}
                                    onCheckedChange={(value) =>
                                        setAiDraft((current) => ({
                                            ...current,
                                            predictiveAnalysis: value,
                                        }))
                                    }
                                />
                            </div>
                            <Separator />
                            <div className="flex items-center justify-between">
                                <div className="space-y-0.5">
                                    <Label>Real-time Monitoring</Label>
                                    <p className="text-sm text-muted-foreground">
                                        Keep the live instrumentation stream enabled
                                    </p>
                                </div>
                                <Switch
                                    checked={aiDraft.realtimeMonitoring}
                                    onCheckedChange={(value) =>
                                        setAiDraft((current) => ({
                                            ...current,
                                            realtimeMonitoring: value,
                                        }))
                                    }
                                />
                            </div>
                            <Separator />
                            <div className="space-y-2">
                                <Label htmlFor="sensitivity">Detection Sensitivity</Label>
                                <Input
                                    id="sensitivity"
                                    type="range"
                                    min="1"
                                    max="10"
                                    value={aiDraft.sensitivity}
                                    onChange={(event) =>
                                        setAiDraft((current) => ({
                                            ...current,
                                            sensitivity: Number(event.target.value),
                                        }))
                                    }
                                    className="w-full"
                                />
                                <p className="text-xs text-muted-foreground">
                                    Current sensitivity: {aiDraft.sensitivity}/10
                                </p>
                            </div>
                            <Button
                                onClick={() =>
                                    saveChanges(
                                        "ai",
                                        {
                                            autonomousResolution: aiDraft.autonomousResolution,
                                            predictiveAnalysis: aiDraft.predictiveAnalysis,
                                            realtimeMonitoring: aiDraft.realtimeMonitoring,
                                            sensitivity: aiDraft.sensitivity,
                                        },
                                        "AI agent rules updated.",
                                    )
                                }
                            >
                                Apply AI Changes
                            </Button>
                        </CardContent>
                    </Card>
                </TabsContent>

                <TabsContent value="notifications" className="space-y-6">
                    <Card>
                        <CardHeader>
                            <CardTitle>Notification Preferences</CardTitle>
                            <CardDescription>
                                Control which moments create operator noise
                            </CardDescription>
                        </CardHeader>
                        <CardContent className="space-y-6">
                            <div className="flex items-center justify-between">
                                <div className="space-y-0.5">
                                    <Label>Issue Predictions</Label>
                                    <p className="text-sm text-muted-foreground">
                                        Alert when the model predicts friction before a complaint
                                    </p>
                                </div>
                                <Switch
                                    checked={notificationDraft.issuePredictions}
                                    onCheckedChange={(value) =>
                                        setNotificationDraft((current) => ({
                                            ...current,
                                            issuePredictions: value,
                                        }))
                                    }
                                />
                            </div>
                            <Separator />
                            <div className="flex items-center justify-between">
                                <div className="space-y-0.5">
                                    <Label>Resolution Updates</Label>
                                    <p className="text-sm text-muted-foreground">
                                        Push a notification when a recovery flow completes
                                    </p>
                                </div>
                                <Switch
                                    checked={notificationDraft.resolutionUpdates}
                                    onCheckedChange={(value) =>
                                        setNotificationDraft((current) => ({
                                            ...current,
                                            resolutionUpdates: value,
                                        }))
                                    }
                                />
                            </div>
                            <Separator />
                            <div className="flex items-center justify-between">
                                <div className="space-y-0.5">
                                    <Label>Satisfaction Alerts</Label>
                                    <p className="text-sm text-muted-foreground">
                                        Notify the team when customer health changes materially
                                    </p>
                                </div>
                                <Switch
                                    checked={notificationDraft.satisfactionAlerts}
                                    onCheckedChange={(value) =>
                                        setNotificationDraft((current) => ({
                                            ...current,
                                            satisfactionAlerts: value,
                                        }))
                                    }
                                />
                            </div>
                            <Separator />
                            <div className="flex items-center justify-between">
                                <div className="space-y-0.5">
                                    <Label>Weekly Reports</Label>
                                    <p className="text-sm text-muted-foreground">
                                        Send the weekly operator summary every Monday
                                    </p>
                                </div>
                                <Switch
                                    checked={notificationDraft.weeklyReports}
                                    onCheckedChange={(value) =>
                                        setNotificationDraft((current) => ({
                                            ...current,
                                            weeklyReports: value,
                                        }))
                                    }
                                />
                            </div>
                            <Button
                                onClick={() =>
                                    saveChanges(
                                        "notifications",
                                        {
                                            issuePredictions: notificationDraft.issuePredictions,
                                            resolutionUpdates: notificationDraft.resolutionUpdates,
                                            satisfactionAlerts: notificationDraft.satisfactionAlerts,
                                            weeklyReports: notificationDraft.weeklyReports,
                                        },
                                        "Notification settings saved.",
                                    )
                                }
                            >
                                Save Notifications
                            </Button>
                        </CardContent>
                    </Card>
                </TabsContent>

                <TabsContent value="team" className="space-y-6">
                    <Card>
                        <CardHeader>
                            <CardTitle>Team Members</CardTitle>
                            <CardDescription>
                                Maintain a lightweight roster for operator access
                            </CardDescription>
                        </CardHeader>
                        <CardContent className="space-y-4">
                            <div className="flex items-center gap-4">
                                <Input
                                    placeholder="Enter email address"
                                    value={inviteEmail}
                                    onChange={(event) => setInviteEmail(event.target.value)}
                                />
                                <Button onClick={handleAddTeamMember}>Invite</Button>
                            </div>
                            <Separator />
                            <div className="space-y-4">
                                {workspace.settings.team.map((email) => (
                                    <div key={email} className="flex items-center justify-between p-3 border rounded-lg">
                                        <div>
                                            <p className="text-sm font-medium">{email}</p>
                                            <p className="text-xs text-muted-foreground">Operator</p>
                                        </div>
                                        <Button variant="ghost" size="sm" onClick={() => handleRemoveTeamMember(email)}>
                                            Remove
                                        </Button>
                                    </div>
                                ))}
                            </div>
                        </CardContent>
                    </Card>
                </TabsContent>

                <TabsContent value="security" className="space-y-6">
                    <Card>
                        <CardHeader>
                            <CardTitle>Secrets Rotation</CardTitle>
                            <CardDescription>
                                Re-encrypt provider credentials with the current active key version
                            </CardDescription>
                        </CardHeader>
                        <CardContent className="space-y-4">
                            <div className="rounded-lg border p-4">
                                <p className="text-sm font-medium">Provider Secret Hygiene</p>
                                <p className="mt-1 text-sm text-muted-foreground">
                                    Use this after changing `ROMINO_SECRET_KEY` or `ROMINO_SECRET_KEY_VERSION` in the deployment environment.
                                </p>
                            </div>
                            <Button
                                onClick={() =>
                                    rotateProviderSecrets()
                                        .then((message) => {
                                            toast.success(message ?? "Provider secrets rotated.");
                                        })
                                        .catch((error) => {
                                            toast.error(
                                                error instanceof Error
                                                    ? error.message
                                                    : "Unable to rotate provider secrets.",
                                            );
                                        })
                                }
                            >
                                Rotate Provider Secrets
                            </Button>
                        </CardContent>
                    </Card>
                </TabsContent>
            </Tabs>
        </div>
    );
};

export default SettingsPage;
