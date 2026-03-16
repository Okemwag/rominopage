"use client";

import { useEffect, useState } from "react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";
import { Textarea } from "@/components/ui/textarea";
import { useRominoWorkspace } from "@/hooks/use-romino-workspace";
import { WorkspaceState } from "@/lib/romino-state";
import { toast } from "sonner";

type PlaybookInput = Parameters<ReturnType<typeof useRominoWorkspace>["createPlaybook"]>[0];

function serializeSteps(steps: WorkspaceState["playbooks"][number]["steps"]) {
    return steps.map((step) => `${step.type}|${step.target}|${step.config}`).join("\n");
}

function parseStepsText(text: string) {
    const lines = text
        .split("\n")
        .map((line) => line.trim())
        .filter(Boolean);

    return lines.map((line) => {
        const [type = "", target = "", ...rest] = line.split("|");
        const config = rest.join("|");

        return {
            type: type.trim() as PlaybookInput["steps"][number]["type"],
            target: target.trim(),
            config: config.trim(),
        };
    });
}

function PlaybookEditor({
    playbook,
    onSave,
    onRun,
    onDelete,
    onRequestApproval,
}: {
    playbook: WorkspaceState["playbooks"][number];
    onSave: (playbookId: string, input: PlaybookInput) => Promise<string | undefined>;
    onRun: (playbookId: string) => Promise<string | undefined>;
    onDelete: (playbookId: string) => Promise<string | undefined>;
    onRequestApproval: (playbookId: string) => Promise<string | undefined>;
}) {
    const [draft, setDraft] = useState<PlaybookInput>({
        name: playbook.name,
        trigger: playbook.trigger,
        riskLevel: playbook.riskLevel,
        approvalPolicy: playbook.approvalPolicy,
        successMetric: playbook.successMetric,
        enabled: playbook.enabled,
        steps: playbook.steps.map((step) => ({
            type: step.type,
            target: step.target,
            config: step.config,
        })),
    });
    const [stepsText, setStepsText] = useState(serializeSteps(playbook.steps));

    useEffect(() => {
        setDraft({
            name: playbook.name,
            trigger: playbook.trigger,
            riskLevel: playbook.riskLevel,
            approvalPolicy: playbook.approvalPolicy,
            successMetric: playbook.successMetric,
            enabled: playbook.enabled,
            steps: playbook.steps.map((step) => ({
                type: step.type,
                target: step.target,
                config: step.config,
            })),
        });
        setStepsText(serializeSteps(playbook.steps));
    }, [playbook]);

    const save = () => {
        const parsedSteps = parseStepsText(stepsText);
        onSave(playbook.id, {
            ...draft,
            steps: parsedSteps,
        })
            .then((message) => {
                toast.success(message ?? "Playbook updated.");
            })
            .catch((error) => {
                toast.error(error instanceof Error ? error.message : "Unable to update playbook.");
            });
    };

    const run = () => {
        onRun(playbook.id)
            .then((message) => {
                toast.success(message ?? "Playbook executed.");
            })
            .catch((error) => {
                toast.error(error instanceof Error ? error.message : "Unable to execute playbook.");
            });
    };

    const remove = () => {
        onDelete(playbook.id)
            .then((message) => {
                toast.success(message ?? "Playbook deleted.");
            })
            .catch((error) => {
                toast.error(error instanceof Error ? error.message : "Unable to delete playbook.");
            });
    };

    const requestApproval = () => {
        onRequestApproval(playbook.id)
            .then((message) => {
                toast.success(message ?? "Approval requested.");
            })
            .catch((error) => {
                toast.error(error instanceof Error ? error.message : "Unable to request approval.");
            });
    };

    return (
        <div className="rounded-lg border p-4">
            <div className="flex flex-wrap items-center gap-2">
                <Badge variant={draft.riskLevel === "high" ? "destructive" : "outline"}>{draft.riskLevel} risk</Badge>
                <Badge variant="secondary">{draft.approvalPolicy}</Badge>
                <Badge variant="outline">Last run: {playbook.lastRun}</Badge>
            </div>

            <div className="mt-4 grid gap-3 md:grid-cols-2">
                <Input
                    value={draft.name}
                    onChange={(event) => setDraft((current) => ({ ...current, name: event.target.value }))}
                    placeholder="Playbook name"
                />
                <Input
                    value={draft.successMetric}
                    onChange={(event) =>
                        setDraft((current) => ({ ...current, successMetric: event.target.value }))
                    }
                    placeholder="Success metric"
                />
            </div>

            <Textarea
                className="mt-3"
                value={draft.trigger}
                onChange={(event) => setDraft((current) => ({ ...current, trigger: event.target.value }))}
                placeholder="Trigger condition"
                rows={2}
            />

            <div className="mt-3 grid gap-3 md:grid-cols-3">
                <select
                    className="h-10 rounded-md border bg-background px-3 text-sm"
                    value={draft.riskLevel}
                    onChange={(event) =>
                        setDraft((current) => ({
                            ...current,
                            riskLevel: event.target.value as PlaybookInput["riskLevel"],
                        }))
                    }
                >
                    <option value="low">Low risk</option>
                    <option value="medium">Medium risk</option>
                    <option value="high">High risk</option>
                </select>
                <select
                    className="h-10 rounded-md border bg-background px-3 text-sm"
                    value={draft.approvalPolicy}
                    onChange={(event) =>
                        setDraft((current) => ({
                            ...current,
                            approvalPolicy: event.target.value as PlaybookInput["approvalPolicy"],
                        }))
                    }
                >
                    <option value="autonomous">Autonomous</option>
                    <option value="manager-approval">Manager approval</option>
                    <option value="admin-approval">Admin approval</option>
                </select>
                <div className="flex items-center justify-between rounded-md border px-3">
                    <span className="text-sm text-muted-foreground">Enabled</span>
                    <Switch
                        checked={draft.enabled}
                        onCheckedChange={(enabled) => setDraft((current) => ({ ...current, enabled }))}
                    />
                </div>
            </div>

            <Textarea
                className="mt-3"
                value={stepsText}
                onChange={(event) => setStepsText(event.target.value)}
                placeholder="type|target|config"
                rows={4}
            />
            <p className="mt-2 text-xs text-muted-foreground">One step per line using `type|target|config`.</p>

            <div className="mt-4 flex flex-wrap gap-2">
                <Button size="sm" onClick={save}>
                    Save Changes
                </Button>
                <Button size="sm" variant="outline" onClick={run} disabled={!draft.enabled}>
                    Run Playbook
                </Button>
                {draft.approvalPolicy !== "autonomous" ? (
                    <Button size="sm" variant="secondary" onClick={requestApproval}>
                        Request Approval
                    </Button>
                ) : null}
                <Button size="sm" variant="ghost" onClick={remove}>
                    Delete
                </Button>
            </div>
        </div>
    );
}

const PlaybooksPage = () => {
    const {
        workspace,
        createPlaybook,
        updatePlaybook,
        deletePlaybook,
        executePlaybook,
        requestPlaybookApproval,
    } = useRominoWorkspace();
    const enabledCount = workspace.playbooks.filter((item) => item.enabled).length;
    const [newPlaybook, setNewPlaybook] = useState<PlaybookInput>({
        name: "",
        trigger: "",
        riskLevel: "medium",
        approvalPolicy: "manager-approval",
        successMetric: "",
        enabled: true,
        steps: [],
    });
    const [newStepsText, setNewStepsText] = useState("message|in_app|Show guided rescue banner");

    const handleCreate = () => {
        createPlaybook({
            ...newPlaybook,
            steps: parseStepsText(newStepsText),
        })
            .then((message) => {
                setNewPlaybook({
                    name: "",
                    trigger: "",
                    riskLevel: "medium",
                    approvalPolicy: "manager-approval",
                    successMetric: "",
                    enabled: true,
                    steps: [],
                });
                setNewStepsText("message|in_app|Show guided rescue banner");
                toast.success(message ?? "Playbook created.");
            })
            .catch((error) => {
                toast.error(error instanceof Error ? error.message : "Unable to create playbook.");
            });
    };

    return (
        <div className="space-y-6">
            <div>
                <h1 className="text-3xl font-bold">Playbooks</h1>
                <p className="text-muted-foreground mt-1">
                    Configure the intervention policies Romino can execute when customer risk crosses a threshold
                </p>
            </div>

            <div className="grid gap-4 md:grid-cols-3">
                <Card>
                    <CardHeader className="pb-3">
                        <CardTitle className="text-sm font-medium">Active Playbooks</CardTitle>
                    </CardHeader>
                    <CardContent>
                        <div className="text-2xl font-bold">{enabledCount}</div>
                        <p className="text-xs text-muted-foreground mt-1">Eligible for autonomous execution</p>
                    </CardContent>
                </Card>
                <Card>
                    <CardHeader className="pb-3">
                        <CardTitle className="text-sm font-medium">High-Risk Workflows</CardTitle>
                    </CardHeader>
                    <CardContent>
                        <div className="text-2xl font-bold">
                            {workspace.playbooks.filter((item) => item.riskLevel === "high").length}
                        </div>
                        <p className="text-xs text-muted-foreground mt-1">Should usually sit behind approval policy</p>
                    </CardContent>
                </Card>
                <Card>
                    <CardHeader className="pb-3">
                        <CardTitle className="text-sm font-medium">Admin Gated</CardTitle>
                    </CardHeader>
                    <CardContent>
                        <div className="text-2xl font-bold">
                            {workspace.playbooks.filter((item) => item.approvalPolicy === "admin-approval").length}
                        </div>
                        <p className="text-xs text-muted-foreground mt-1">Blocked from autonomous execution</p>
                    </CardContent>
                </Card>
            </div>

            <Card>
                <CardHeader>
                    <CardTitle>Create Playbook</CardTitle>
                    <CardDescription>
                        Define a new workflow with explicit approval policy and multi-step execution
                    </CardDescription>
                </CardHeader>
                <CardContent className="space-y-3">
                    <div className="grid gap-3 md:grid-cols-2">
                        <Input
                            value={newPlaybook.name}
                            onChange={(event) =>
                                setNewPlaybook((current) => ({ ...current, name: event.target.value }))
                            }
                            placeholder="Playbook name"
                        />
                        <Input
                            value={newPlaybook.successMetric}
                            onChange={(event) =>
                                setNewPlaybook((current) => ({
                                    ...current,
                                    successMetric: event.target.value,
                                }))
                            }
                            placeholder="Success metric"
                        />
                    </div>
                    <Textarea
                        value={newPlaybook.trigger}
                        onChange={(event) =>
                            setNewPlaybook((current) => ({ ...current, trigger: event.target.value }))
                        }
                        placeholder="Trigger condition"
                        rows={2}
                    />
                    <div className="grid gap-3 md:grid-cols-3">
                        <select
                            className="h-10 rounded-md border bg-background px-3 text-sm"
                            value={newPlaybook.riskLevel}
                            onChange={(event) =>
                                setNewPlaybook((current) => ({
                                    ...current,
                                    riskLevel: event.target.value as PlaybookInput["riskLevel"],
                                }))
                            }
                        >
                            <option value="low">Low risk</option>
                            <option value="medium">Medium risk</option>
                            <option value="high">High risk</option>
                        </select>
                        <select
                            className="h-10 rounded-md border bg-background px-3 text-sm"
                            value={newPlaybook.approvalPolicy}
                            onChange={(event) =>
                                setNewPlaybook((current) => ({
                                    ...current,
                                    approvalPolicy: event.target.value as PlaybookInput["approvalPolicy"],
                                }))
                            }
                        >
                            <option value="autonomous">Autonomous</option>
                            <option value="manager-approval">Manager approval</option>
                            <option value="admin-approval">Admin approval</option>
                        </select>
                        <div className="flex items-center justify-between rounded-md border px-3">
                            <span className="text-sm text-muted-foreground">Enabled</span>
                            <Switch
                                checked={newPlaybook.enabled}
                                onCheckedChange={(enabled) =>
                                    setNewPlaybook((current) => ({ ...current, enabled }))
                                }
                            />
                        </div>
                    </div>
                    <Textarea
                        value={newStepsText}
                        onChange={(event) => setNewStepsText(event.target.value)}
                        placeholder="type|target|config"
                        rows={4}
                    />
                    <div className="flex justify-end">
                        <Button onClick={handleCreate}>Create Playbook</Button>
                    </div>
                </CardContent>
            </Card>

            <Card>
                <CardHeader>
                    <CardTitle>Automation Library</CardTitle>
                    <CardDescription>
                        Playbooks translate signal detection into repeatable, measurable customer recovery actions
                    </CardDescription>
                </CardHeader>
                <CardContent className="space-y-4">
                    {workspace.playbooks.map((playbook) => (
                        <PlaybookEditor
                            key={playbook.id}
                            playbook={playbook}
                            onSave={updatePlaybook}
                            onRun={executePlaybook}
                            onDelete={deletePlaybook}
                            onRequestApproval={requestPlaybookApproval}
                        />
                    ))}
                </CardContent>
            </Card>
        </div>
    );
};

export default PlaybooksPage;
