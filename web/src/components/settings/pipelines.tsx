"use client";

import { NoAccess } from "@/components/settings/nav";
import { Field, FormError } from "@/components/forms/field";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardHeader } from "@/components/ui/card";
import { Dialog, DialogContent, DialogTrigger } from "@/components/ui/dialog";
import { Checkbox, Input, Select, Textarea } from "@/components/ui/input";
import { ConfirmButton } from "@/components/workspace/confirm";
import { useOrg } from "@/components/workspace/org-context";
import { ListSkeleton, PageHeader, QueryError } from "@/components/workspace/states";
import { INDUSTRIES, stageColor } from "@/constants/crm";
import { api, unwrap, type Schemas } from "@/lib/api/client";
import { ApiError, errorMessage } from "@/lib/api/errors";
import { usePipelines } from "@/lib/api/hooks";
import { useQueryClient } from "@tanstack/react-query";
import { ArrowDown, ArrowUp, Plus } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";

type Pipeline = Schemas["Pipeline"];
type Stage = Schemas["Stage"];
const COLORS = ["gray", "red", "orange", "yellow", "green", "teal", "blue", "purple", "pink"] as const;
const lines = (s: string) => s.split("\n").map((x) => x.trim()).filter(Boolean);

function useRefresh() {
    const { orgId } = useOrg();
    const queryClient = useQueryClient();
    return () => Promise.all([queryClient.invalidateQueries({ queryKey: ["org", orgId, "pipelines"] }), queryClient.invalidateQueries({ queryKey: ["org", orgId, "deals"] })]);
}

export function PipelinesSettings() {
    const { can } = useOrg();
    const pipelines = usePipelines();
    if (!can("deal.read")) return <NoAccess what="pipelines" />;
    const manage = can("pipeline.manage");
    return (
        <>
            <PageHeader title="Pipelines" description="Stages, win probabilities and win/loss reasons. The default pipeline receives converted leads." actions={manage && <PipelineDialog />} />
            {pipelines.isPending ? <ListSkeleton /> : pipelines.isError ? <QueryError error={pipelines.error} retry={() => pipelines.refetch()} /> : (
                <div className="space-y-6">{pipelines.data.map((p) => <PipelineCard key={p.id} pipeline={p} manage={manage} />)}</div>
            )}
        </>
    );
}

function PipelineCard({ pipeline: p, manage }: { pipeline: Pipeline; manage: boolean }) {
    const { path } = useOrg();
    const refresh = useRefresh();
    const pp = { ...path, pipeline_id: p.id };
    const act = async (fn: () => Promise<unknown>, ok?: string) => {
        try { await fn(); if (ok) toast.success(ok); }
        catch (e) { toast.error(e instanceof ApiError && e.code === "VERSION_CONFLICT" ? "This pipeline changed meanwhile. Reloaded; try again." : errorMessage(e)); }
        finally { await refresh(); }
    };
    const stages = [...p.stages].sort((a, b) => a.position - b.position);
    const reorder = (i: number, dir: -1 | 1) => {
        const ids = stages.map((s) => s.id);
        [ids[i], ids[i + dir]] = [ids[i + dir], ids[i]];
        return act(() => unwrap(api.POST("/v1/organizations/{organization_id}/pipelines/{pipeline_id}/stages/reorder", { params: { path: pp }, body: { stage_ids: ids } })));
    };
    return (
        <Card>
            <CardHeader
                title={<span className="flex items-center gap-2">{p.name}{p.is_default && <Badge tone="info">Default</Badge>}{!p.is_active && <Badge>Inactive</Badge>}</span>}
                action={manage && (
                    <div className="flex flex-wrap gap-1">
                        {!p.is_default && p.is_active && <Button size="xs" variant="ghost" onClick={() => act(() => unwrap(api.PATCH("/v1/organizations/{organization_id}/pipelines/{pipeline_id}", { params: { path: pp }, body: { make_default: true, expected_version: p.version } })), `${p.name} is now the default.`)}>Make default</Button>}
                        <PipelineDialog pipeline={p} />
                        {!p.is_default && <ConfirmButton title={`Delete ${p.name}?`} description="Only pipelines without open deals can be deleted." confirmLabel="Delete pipeline" variant="ghost" size="xs"
                            onConfirm={() => act(() => unwrap(api.DELETE("/v1/organizations/{organization_id}/pipelines/{pipeline_id}", { params: { path: pp } })))}>Delete</ConfirmButton>}
                    </div>
                )}
            />
            <ol className="divide-y divide-border">
                {stages.map((s, i) => (
                    <li key={s.id} className="flex flex-wrap items-center gap-3 px-4 py-2.5 text-sm">
                        <span aria-hidden="true" className="size-3 rounded-full" style={{ background: stageColor(s.color) }} />
                        <span className="min-w-0 flex-1 font-medium">{s.name}</span>
                        {s.stage_type !== "open" && <Badge tone={s.stage_type === "won" ? "success" : "danger"}>{s.stage_type === "won" ? "Won" : "Lost"}</Badge>}
                        <span className="w-12 text-right tabular-nums text-muted-foreground">{s.probability}%</span>
                        <span className="hidden w-28 text-xs text-muted-foreground sm:inline">{s.rotting_days ? `stalls after ${s.rotting_days}d` : "no stall alert"}</span>
                        {manage && (
                            <span className="flex gap-0.5">
                                <Button size="icon" variant="ghost" className="size-8 hover:translate-y-0" aria-label={`Move ${s.name} up`} disabled={i === 0} onClick={() => reorder(i, -1)}><ArrowUp /></Button>
                                <Button size="icon" variant="ghost" className="size-8 hover:translate-y-0" aria-label={`Move ${s.name} down`} disabled={i === stages.length - 1} onClick={() => reorder(i, 1)}><ArrowDown /></Button>
                                <StageDialog pipelineId={p.id} stage={s} />
                                <ConfirmButton title={`Delete stage ${s.name}?`} description="Only empty stages can be deleted." confirmLabel="Delete stage" variant="ghost" size="xs"
                                    onConfirm={() => act(() => unwrap(api.DELETE("/v1/organizations/{organization_id}/pipelines/{pipeline_id}/stages/{stage_id}", { params: { path: { ...pp, stage_id: s.id } } })))}>Delete</ConfirmButton>
                            </span>
                        )}
                    </li>
                ))}
            </ol>
            <div className="grid gap-4 border-t border-border p-4 text-sm sm:grid-cols-2">
                <div><p className="mb-1 font-medium">Win reasons</p><p className="text-muted-foreground">{p.win_reasons.join(", ") || "—"}</p></div>
                <div><p className="mb-1 font-medium">Loss reasons</p><p className="text-muted-foreground">{p.loss_reasons.join(", ") || "—"}</p></div>
                {manage && <div className="sm:col-span-2"><StageDialog pipelineId={p.id} position={stages.length} /></div>}
            </div>
        </Card>
    );
}

function PipelineDialog({ pipeline }: { pipeline?: Pipeline }) {
    const { path, org } = useOrg();
    const refresh = useRefresh();
    const [open, setOpen] = useState(false);
    const [name, setName] = useState(pipeline?.name ?? "");
    const [description, setDescription] = useState(pipeline?.description ?? "");
    const [template, setTemplate] = useState(org.industry ?? "default");
    const [win, setWin] = useState((pipeline?.win_reasons ?? []).join("\n"));
    const [loss, setLoss] = useState((pipeline?.loss_reasons ?? []).join("\n"));
    const [active, setActive] = useState(pipeline?.is_active ?? true);
    const [error, setError] = useState<string>();
    const save = async () => {
        setError(undefined);
        try {
            if (pipeline) {
                await unwrap(api.PATCH("/v1/organizations/{organization_id}/pipelines/{pipeline_id}", { params: { path: { ...path, pipeline_id: pipeline.id } }, body: { name, description, win_reasons: lines(win), loss_reasons: lines(loss), is_active: active, expected_version: pipeline.version } }));
            } else {
                await unwrap(api.POST("/v1/organizations/{organization_id}/pipelines", { params: { path }, body: { name, description: description || undefined, template, win_reasons: win ? lines(win) : undefined, loss_reasons: loss ? lines(loss) : undefined } }));
            }
            await refresh();
            setOpen(false);
        } catch (e) { setError(errorMessage(e)); await refresh(); }
    };
    return (
        <Dialog open={open} onOpenChange={setOpen}>
            <DialogTrigger asChild>{pipeline ? <Button size="xs" variant="ghost">Edit</Button> : <Button variant="blue"><Plus /> New pipeline</Button>}</DialogTrigger>
            <DialogContent title={pipeline ? `Edit ${pipeline.name}` : "New pipeline"} wide>
                <form className="grid gap-4 sm:grid-cols-2" onSubmit={(e) => { e.preventDefault(); void save(); }}>
                    <div className="sm:col-span-2 empty:hidden"><FormError message={error} /></div>
                    <Field label="Name" required>{(p) => <Input {...p} value={name} onChange={(e) => setName(e.target.value)} />}</Field>
                    {!pipeline ? (
                        <Field label="Start from" hint="Stages for your industry; edit them afterwards.">{(p) => <Select {...p} value={template} onChange={(e) => setTemplate(e.target.value)}><option value="default">General sales</option>{INDUSTRIES.map(([v, l]) => <option key={v} value={v}>{l}</option>)}</Select>}</Field>
                    ) : <Checkbox className="self-end pb-2" label="Active" checked={active} disabled={pipeline.is_default} onChange={(e) => setActive(e.target.checked)} />}
                    <Field label="Description" className="sm:col-span-2">{(p) => <Input {...p} value={description} onChange={(e) => setDescription(e.target.value)} />}</Field>
                    <Field label="Win reasons" hint="One per line.">{(p) => <Textarea {...p} rows={5} value={win} onChange={(e) => setWin(e.target.value)} />}</Field>
                    <Field label="Loss reasons" hint="One per line.">{(p) => <Textarea {...p} rows={5} value={loss} onChange={(e) => setLoss(e.target.value)} />}</Field>
                    <div className="flex justify-end gap-2 sm:col-span-2">
                        <Button type="button" variant="outline" onClick={() => setOpen(false)}>Cancel</Button>
                        <Button type="submit" variant="blue" disabled={!name.trim()}>Save</Button>
                    </div>
                </form>
            </DialogContent>
        </Dialog>
    );
}

function StageDialog({ pipelineId, stage, position }: { pipelineId: string; stage?: Stage; position?: number }) {
    const { path } = useOrg();
    const refresh = useRefresh();
    const [open, setOpen] = useState(false);
    const [v, setV] = useState({ name: stage?.name ?? "", probability: String(stage?.probability ?? 50), stage_type: stage?.stage_type ?? "open", color: stage?.color ?? "blue", rotting_days: stage?.rotting_days ? String(stage.rotting_days) : "" });
    const [error, setError] = useState<string>();
    const set = (k: keyof typeof v) => (e: { target: { value: string } }) => setV((s) => ({ ...s, [k]: e.target.value }));
    const save = async () => {
        setError(undefined);
        const body = { name: v.name.trim(), probability: Number(v.probability), stage_type: v.stage_type, color: v.color, rotting_days: v.rotting_days ? Number(v.rotting_days) : undefined };
        try {
            if (stage) await unwrap(api.PATCH("/v1/organizations/{organization_id}/pipelines/{pipeline_id}/stages/{stage_id}", { params: { path: { ...path, pipeline_id: pipelineId, stage_id: stage.id } }, body }));
            else await unwrap(api.POST("/v1/organizations/{organization_id}/pipelines/{pipeline_id}/stages", { params: { path: { ...path, pipeline_id: pipelineId } }, body: { ...body, position } }));
            await refresh();
            setOpen(false);
        } catch (e) { setError(errorMessage(e)); }
    };
    return (
        <Dialog open={open} onOpenChange={setOpen}>
            <DialogTrigger asChild>{stage ? <Button size="xs" variant="ghost">Edit</Button> : <Button size="sm" variant="outline"><Plus /> Add stage</Button>}</DialogTrigger>
            <DialogContent title={stage ? `Edit ${stage.name}` : "Add stage"}>
                <form className="grid gap-4 sm:grid-cols-2" onSubmit={(e) => { e.preventDefault(); void save(); }}>
                    <div className="sm:col-span-2 empty:hidden"><FormError message={error} /></div>
                    <Field label="Name" required className="sm:col-span-2">{(p) => <Input {...p} value={v.name} onChange={set("name")} />}</Field>
                    <Field label="Type">{(p) => <Select {...p} value={v.stage_type} onChange={set("stage_type")}><option value="open">Open</option><option value="won">Won</option><option value="lost">Lost</option></Select>}</Field>
                    <Field label="Win probability (%)">{(p) => <Input {...p} type="number" min={0} max={100} value={v.probability} onChange={set("probability")} />}</Field>
                    <Field label="Color">{(p) => <Select {...p} value={v.color} onChange={set("color")}>{COLORS.map((c) => <option key={c} value={c}>{c[0].toUpperCase() + c.slice(1)}</option>)}</Select>}</Field>
                    <Field label="Stalled after (days)" hint="Flag deals sitting here longer.">{(p) => <Input {...p} type="number" min={1} value={v.rotting_days} onChange={set("rotting_days")} />}</Field>
                    <div className="flex justify-end gap-2 sm:col-span-2">
                        <Button type="button" variant="outline" onClick={() => setOpen(false)}>Cancel</Button>
                        <Button type="submit" variant="blue" disabled={!v.name.trim()}>Save</Button>
                    </div>
                </form>
            </DialogContent>
        </Dialog>
    );
}
