"use client";

import { DealCreateDialog } from "@/components/crm/deals/deal-create";
import { useMoveDeal, type Deal, type Stage } from "@/components/crm/deals/move";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent } from "@/components/ui/dialog";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuLabel, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { Input, Select } from "@/components/ui/input";
import { useOrg } from "@/components/workspace/org-context";
import { EmptyState, ListSkeleton, PageHeader, QueryError } from "@/components/workspace/states";
import { api, unwrap, type Schemas } from "@/lib/api/client";
import { usePipelines } from "@/lib/api/hooks";
import { formatMoney } from "@/lib/format";
import { stageColor } from "@/constants/crm";
import { useFilters } from "@/lib/use-filters";
import { cn } from "@/lib";
import { DndContext, KeyboardSensor, PointerSensor, TouchSensor, useDraggable, useDroppable, useSensor, useSensors, type DragEndEvent } from "@dnd-kit/core";
import { CSS } from "@dnd-kit/utilities";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Clock, GripVertical, KanbanSquare, MoreHorizontal } from "lucide-react";
import Link from "next/link";
import { useState } from "react";

type Board = Schemas["Board"];

export function DealsBoard() {
    const { path, orgId, can } = useOrg();
    const pipelines = usePipelines();
    const filters = useFilters(["pipeline", "mine"] as const);
    const { org } = useOrg();
    const pipeline = pipelines.data?.find((p) => p.id === filters.values.pipeline) ?? pipelines.data?.find((p) => p.is_default) ?? pipelines.data?.[0];
    const boardKey = ["org", orgId, "deals", "board", pipeline?.id, filters.values.mine];
    const board = useQuery({
        queryKey: boardKey,
        queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/pipelines/{pipeline_id}/board", { params: { path: { ...path, pipeline_id: pipeline!.id }, query: filters.values.mine ? { owner_membership_id: org.membership_id } : {} } })),
        enabled: Boolean(pipeline),
    });
    const queryClient = useQueryClient();
    const move = useMoveDeal();
    const [pending, setPending] = useState<{ deal: Deal; stage: Stage } | null>(null);
    const sensors = useSensors(useSensor(PointerSensor, { activationConstraint: { distance: 6 } }), useSensor(TouchSensor, { activationConstraint: { delay: 200, tolerance: 6 } }), useSensor(KeyboardSensor));

    const requestMove = (deal: Deal, stage: Stage) => {
        if (deal.stage_id === stage.id) return;
        if (stage.stage_type !== "open") return setPending({ deal, stage }); // won/lost need a reason
        void optimisticMove(deal, stage);
    };

    const optimisticMove = async (deal: Deal, stage: Stage, reasons?: { win_reason?: string; loss_reason?: string }) => {
        await queryClient.cancelQueries({ queryKey: boardKey });
        const previous = queryClient.getQueryData<Board>(boardKey);
        if (previous && stage.stage_type === "open") {
            queryClient.setQueryData<Board>(boardKey, {
                ...previous,
                columns: previous.columns.map((c) => ({
                    ...c,
                    deals: c.stage.id === stage.id ? [{ ...deal, stage_id: stage.id, stage_name: stage.name }, ...c.deals] : c.deals.filter((d) => d.id !== deal.id),
                })),
            });
        }
        const ok = await move(deal, stage, reasons);
        if (!ok && previous) queryClient.setQueryData(boardKey, previous); // roll back first…
        await move.refresh(); // …then load the server's state (fresh versions after a conflict)
    };

    const onDragEnd = (e: DragEndEvent) => {
        const deal = e.active.data.current?.deal as Deal | undefined;
        const stage = e.over?.data.current?.stage as Stage | undefined;
        if (deal && stage) requestMove(deal, stage);
    };

    if (pipelines.isPending) return <ListSkeleton />;
    if (pipelines.isError) return <QueryError error={pipelines.error} retry={() => pipelines.refetch()} />;
    if (!pipeline) return <EmptyState icon={KanbanSquare} title="No pipelines yet" description="Create a pipeline in Settings → Pipelines." />;

    const totals = board.data?.totals ?? [];
    return (
        <>
            <PageHeader
                title="Deals"
                description={totals.length ? totals.map((t) => `${t.deal_count} open · ${formatMoney(t.value_minor, t.currency, { compact: true })} (weighted ${formatMoney(t.weighted_minor, t.currency, { compact: true })})`).join(" · ") : "Drag deals between stages as they progress."}
                actions={<>
                    {(pipelines.data?.length ?? 0) > 1 && (
                        <Select aria-label="Pipeline" className="w-auto" value={pipeline.id} onChange={(e) => filters.set({ pipeline: e.target.value })}>
                            {pipelines.data!.filter((p) => p.is_active).map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}
                        </Select>
                    )}
                    <Button variant={filters.values.mine ? "blue" : "outline"} aria-pressed={Boolean(filters.values.mine)} onClick={() => filters.set({ mine: filters.values.mine ? "" : "1" })}>My deals</Button>
                    {can("deal.create") && <DealCreateDialog pipelineId={pipeline.id} />}
                </>}
            />
            {board.isPending ? <ListSkeleton /> : board.isError ? <QueryError error={board.error} retry={() => board.refetch()} /> : (
                <DndContext sensors={sensors} onDragEnd={onDragEnd} accessibility={{ screenReaderInstructions: { draggable: "Press space to pick up a deal, use the arrow keys to choose a stage, and press space again to drop it. Or use the deal's Move menu." } }}>
                    <div className="-mx-4 flex gap-3 overflow-x-auto px-4 pb-4 md:-mx-8 md:px-8" role="list" aria-label={`${pipeline.name} stages`}>
                        {board.data.columns.map((col) => (
                            <Column key={col.stage.id} column={col} stages={pipeline.stages} onMove={requestMove} />
                        ))}
                    </div>
                </DndContext>
            )}
            {pending && <CloseReasonDialog pending={pending} pipeline={pipeline} onCancel={() => setPending(null)} onConfirm={async (reasons) => { const p = pending; setPending(null); await optimisticMove(p.deal, p.stage, reasons); }} />}
        </>
    );
}

function Column({ column, stages, onMove }: { column: Board["columns"][number]; stages: Stage[]; onMove: (d: Deal, s: Stage) => void }) {
    const { setNodeRef, isOver } = useDroppable({ id: column.stage.id, data: { stage: column.stage } });
    const total = column.totals[0];
    return (
        <section role="listitem" aria-label={`${column.stage.name}, ${column.deals.length} deals`} ref={setNodeRef}
            className={cn("flex w-72 shrink-0 flex-col rounded-xl border bg-card/50", isOver ? "border-brand bg-brand/5" : "border-border")}>
            <header className="border-b border-border px-3 py-2.5">
                <div className="flex items-center gap-2">
                    <span aria-hidden="true" className="size-2.5 rounded-full" style={{ background: stageColor(column.stage.color) }} />
                    <h2 className="min-w-0 flex-1 truncate text-sm font-semibold">{column.stage.name}</h2>
                    <span className="text-xs text-muted-foreground">{column.stage.probability}%</span>
                </div>
                <p className="mt-0.5 text-xs text-muted-foreground">{column.deals.length} · {total ? formatMoney(total.value_minor, total.currency, { compact: true }) : "—"}</p>
            </header>
            <ul className="flex min-h-24 flex-1 flex-col gap-2 p-2">
                {column.deals.map((d) => <DealCard key={d.id} deal={d} stages={stages} onMove={onMove} />)}
                {column.deals.length === 0 && <li className="rounded-lg border border-dashed border-border p-3 text-center text-xs text-muted-foreground">Drop deals here</li>}
            </ul>
        </section>
    );
}

function DealCard({ deal: d, stages, onMove }: { deal: Deal; stages: Stage[]; onMove: (d: Deal, s: Stage) => void }) {
    const { href } = useOrg();
    const { attributes, listeners, setNodeRef, transform, isDragging } = useDraggable({ id: d.id, data: { deal: d } });
    return (
        <li ref={setNodeRef} style={{ transform: CSS.Translate.toString(transform) }} className={cn("rounded-lg border border-border bg-card p-3 shadow-sm", isDragging && "z-10 opacity-80 ring-2 ring-brand")}>
            <div className="flex items-start gap-1">
                <button type="button" {...listeners} {...attributes} aria-label={`Drag ${d.title} to another stage`}
                    className="-ml-1 mt-0.5 flex h-6 w-4 shrink-0 cursor-grab touch-none items-center justify-center rounded text-muted-foreground hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand active:cursor-grabbing">
                    <GripVertical className="size-4" aria-hidden="true" />
                </button>
                <div className="min-w-0 flex-1">
                    <Link href={href(`/deals/${d.id}`)} className="block truncate text-sm font-medium hover:underline">{d.title}</Link>
                    <p className="truncate text-xs text-muted-foreground">{d.contact_name}</p>
                </div>
                <DropdownMenu>
                    <DropdownMenuTrigger asChild><Button variant="ghost" size="icon" aria-label={`Move ${d.title}`} className="hover:translate-y-0"><MoreHorizontal /></Button></DropdownMenuTrigger>
                    <DropdownMenuContent>
                        <DropdownMenuLabel>Move to</DropdownMenuLabel>
                        {stages.filter((s) => s.id !== d.stage_id).map((s) => <DropdownMenuItem key={s.id} onSelect={() => onMove(d, s)}>{s.name}</DropdownMenuItem>)}
                    </DropdownMenuContent>
                </DropdownMenu>
            </div>
            <div className="mt-2 flex items-center justify-between gap-2 text-xs">
                <span className="font-medium tabular-nums">{formatMoney(d.value_minor, d.currency)}</span>
                <span className="flex items-center gap-1">
                    {d.is_stagnant && <Badge tone="warning"><Clock className="size-3" aria-hidden="true" /> Stalled</Badge>}
                    <span className="max-w-24 truncate text-muted-foreground">{d.owner_name ?? "Unassigned"}</span>
                </span>
            </div>
        </li>
    );
}

function CloseReasonDialog({ pending, pipeline, onCancel, onConfirm }: { pending: { deal: Deal; stage: Stage }; pipeline: Schemas["Pipeline"]; onCancel: () => void; onConfirm: (r: { win_reason?: string; loss_reason?: string }) => void }) {
    const won = pending.stage.stage_type === "won";
    const options = won ? pipeline.win_reasons : pipeline.loss_reasons;
    const [reason, setReason] = useState(options[0] ?? "");
    const [other, setOther] = useState("");
    const final = reason === "__other" ? other.trim() : reason;
    return (
        <Dialog open onOpenChange={(o) => !o && onCancel()}>
            <DialogContent title={won ? `Mark “${pending.deal.title}” won` : `Mark “${pending.deal.title}” lost`} description={won ? "What made them buy? This feeds win/loss reports." : "Why was it lost? This feeds win/loss reports."}>
                <form className="space-y-4" onSubmit={(e) => { e.preventDefault(); onConfirm(won ? { win_reason: final } : { loss_reason: final }); }}>
                    <Select aria-label="Reason" value={reason} onChange={(e) => setReason(e.target.value)}>
                        {options.map((o) => <option key={o} value={o}>{o}</option>)}
                        <option value="__other">Other…</option>
                    </Select>
                    {reason === "__other" && <Input aria-label="Other reason" value={other} onChange={(e) => setOther(e.target.value)} maxLength={200} autoFocus />}
                    <div className="flex justify-end gap-2">
                        <Button type="button" variant="outline" onClick={onCancel}>Cancel</Button>
                        <Button type="submit" variant={won ? "blue" : "destructive"} disabled={!won && !final}>{won ? "Mark won" : "Mark lost"}</Button>
                    </div>
                </form>
            </DialogContent>
        </Dialog>
    );
}
