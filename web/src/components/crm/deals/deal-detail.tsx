"use client";

import { useMoveDeal } from "@/components/crm/deals/move";
import { OwnerSelect } from "@/components/crm/pickers";
import { RelatedTasks } from "@/components/crm/related";
import { Timeline } from "@/components/crm/timeline";
import { applyApiError, Field } from "@/components/forms/field";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardHeader } from "@/components/ui/card";
import { Dialog, DialogContent, DialogTrigger } from "@/components/ui/dialog";
import { Input, Select, Textarea } from "@/components/ui/input";
import { ConfirmButton } from "@/components/workspace/confirm";
import { useOrg } from "@/components/workspace/org-context";
import { ListSkeleton, PageHeader, QueryError } from "@/components/workspace/states";
import { StatusBadge } from "@/components/workspace/status";
import { api, unwrap, type Schemas } from "@/lib/api/client";
import { ApiError, errorMessage } from "@/lib/api/errors";
import { usePipelines } from "@/lib/api/hooks";
import { formatDate, formatDateTime, formatMoney, fromMinor, humanize, relativeTime, toMinor } from "@/lib/format";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, Clock } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { useForm } from "react-hook-form";
import { toast } from "sonner";

type Deal = Schemas["Deal"];

export function DealDetail({ id }: { id: string }) {
    const { path, orgId, href, can, org } = useOrg();
    const router = useRouter();
    const queryClient = useQueryClient();
    const pipelines = usePipelines();
    const did = { ...path, deal_id: id };
    const deal = useQuery({ queryKey: ["org", orgId, "deals", "detail", id], queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/deals/{deal_id}", { params: { path: did } })) });
    const history = useQuery({ queryKey: ["org", orgId, "deals", "history", id], queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/deals/{deal_id}/history", { params: { path: did } })) });
    const move = useMoveDeal();
    const refresh = () => Promise.all(["deals", "timeline", "contacts"].map((k) => queryClient.invalidateQueries({ queryKey: ["org", orgId, k] })));

    if (deal.isPending) return <ListSkeleton rows={4} />;
    if (deal.isError) return <QueryError error={deal.error} retry={() => deal.refetch()} />;
    const d = deal.data;
    const pipeline = pipelines.data?.find((p) => p.id === d.pipeline_id);
    const openStages = pipeline?.stages.filter((s) => s.stage_type === "open") ?? [];
    const isOpen = d.status === "open";

    return (
        <>
            <PageHeader
                back={<Link href={href("/deals")} className="mb-2 inline-flex items-center gap-1 text-sm text-muted-foreground hover:text-foreground"><ArrowLeft className="size-4" /> Deals</Link>}
                title={d.title}
                description={
                    <span className="inline-flex flex-wrap items-center gap-2">
                        <StatusBadge value={d.status} />
                        <span className="text-base font-semibold text-foreground tabular-nums">{formatMoney(d.value_minor, d.currency)}</span>
                        <span>{d.pipeline_name} · {d.stage_name} · {d.probability}%</span>
                        {d.is_stagnant && <Badge tone="warning"><Clock className="size-3" aria-hidden="true" /> In stage since {relativeTime(d.stage_entered_at)}</Badge>}
                    </span>
                }
                actions={<>
                    {isOpen && can("deal.update") && openStages.length > 0 && (
                        <Select aria-label="Move to stage" className="h-9 w-auto" value={d.stage_id} onChange={async (e) => { const s = openStages.find((x) => x.id === e.target.value); if (s) { await move(d, s); await refresh(); } }}>
                            {openStages.map((s) => <option key={s.id} value={s.id}>{s.name}</option>)}
                        </Select>
                    )}
                    {isOpen && can("deal.close") && pipeline && <CloseDialog deal={d} outcome="won" reasons={pipeline.win_reasons} onDone={refresh} />}
                    {isOpen && can("deal.close") && pipeline && <CloseDialog deal={d} outcome="lost" reasons={pipeline.loss_reasons} onDone={refresh} />}
                    {!isOpen && can("deal.close") && (
                        <Button size="sm" variant="outline" onClick={async () => {
                            try { await unwrap(api.POST("/v1/organizations/{organization_id}/deals/{deal_id}/reopen", { params: { path: did }, body: { expected_version: d.version } })); await refresh(); }
                            catch (e) { toast.error(e instanceof ApiError && e.code === "VERSION_CONFLICT" ? "This deal changed. Reloaded; try again." : errorMessage(e)); await refresh(); }
                        }}>Reopen</Button>
                    )}
                </>}
            />
            <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_minmax(0,1.3fr)]">
                <div className="space-y-6">
                    <Card>
                        <CardHeader title="Details" action={can("deal.update") && <EditDeal deal={d} onSaved={refresh} />} />
                        <dl className="grid grid-cols-[9rem_1fr] gap-x-3 gap-y-2 p-4 text-sm">
                            <dt className="text-muted-foreground">Contact</dt><dd><Link className="hover:underline" href={href(`/contacts/${d.contact_id}`)}>{d.contact_name}</Link></dd>
                            {d.company_id && <><dt className="text-muted-foreground">Company</dt><dd><Link className="hover:underline" href={href(`/companies/${d.company_id}`)}>View company</Link></dd></>}
                            <dt className="text-muted-foreground">Owner</dt><dd>{d.owner_name ?? "Unassigned"}</dd>
                            <dt className="text-muted-foreground">Weighted value</dt><dd className="tabular-nums">{formatMoney(d.weighted_minor, d.currency)}</dd>
                            <dt className="text-muted-foreground">Expected close</dt><dd>{formatDate(d.expected_close_date)}</dd>
                            {d.lead_id && <><dt className="text-muted-foreground">From lead</dt><dd><Link className="hover:underline" href={href(`/leads/${d.lead_id}`)}>Open lead</Link></dd></>}
                            {d.win_reason && <><dt className="text-muted-foreground">Won because</dt><dd>{d.win_reason}</dd></>}
                            {d.loss_reason && <><dt className="text-muted-foreground">Lost because</dt><dd>{d.loss_reason}</dd></>}
                            {d.competitors && <><dt className="text-muted-foreground">Competitors</dt><dd>{d.competitors}</dd></>}
                            <dt className="text-muted-foreground">Description</dt><dd className="whitespace-pre-wrap break-words">{d.description ?? "—"}</dd>
                        </dl>
                    </Card>
                    <RelatedTasks query={{ deal_id: d.id }} />
                    <Card>
                        <CardHeader title="Stage history" />
                        <ol className="space-y-2 p-4 text-sm">
                            {(history.data ?? []).map((h, i) => (
                                <li key={i} className="flex gap-2">
                                    <time className="w-32 shrink-0 text-xs text-muted-foreground" dateTime={h.changed_at}>{formatDateTime(h.changed_at, org.timezone)}</time>
                                    <span>{h.from_stage_name ? `${h.from_stage_name} → ` : ""}{h.to_stage_name}{h.to_status !== "open" ? ` (${humanize(h.to_status)})` : ""}{h.reason ? ` · ${h.reason}` : ""}{h.changed_by_name && <span className="text-muted-foreground"> · {h.changed_by_name}</span>}</span>
                                </li>
                            ))}
                        </ol>
                    </Card>
                    {can("deal.update") && (
                        <ConfirmButton title="Delete this deal?" description="The deal moves to deleted records and leaves the pipeline totals." confirmLabel="Delete deal"
                            onConfirm={async () => {
                                try { await unwrap(api.DELETE("/v1/organizations/{organization_id}/deals/{deal_id}", { params: { path: did } })); await refresh(); router.push(href("/deals")); }
                                catch (e) { toast.error(errorMessage(e)); }
                            }}>Delete deal</ConfirmButton>
                    )}
                </div>
                <Timeline entityType="deal" entityId={d.id} />
            </div>
        </>
    );
}

function CloseDialog({ deal: d, outcome, reasons, onDone }: { deal: Deal; outcome: "won" | "lost"; reasons: string[]; onDone: () => void }) {
    const { path } = useOrg();
    const [open, setOpen] = useState(false);
    const [reason, setReason] = useState(reasons[0] ?? "");
    const [other, setOther] = useState("");
    const final = reason === "__other" ? other.trim() : reason;
    const close = useMutation({
        mutationFn: () => {
            const opts = { params: { path: { ...path, deal_id: d.id } }, body: { expected_version: d.version, reason: final || undefined } };
            return unwrap(outcome === "won" ? api.POST("/v1/organizations/{organization_id}/deals/{deal_id}/won", opts) : api.POST("/v1/organizations/{organization_id}/deals/{deal_id}/lost", opts));
        },
        onSuccess: () => { setOpen(false); toast.success(outcome === "won" ? "Deal won. Nice work." : "Deal marked lost."); onDone(); },
        onError: (e) => { toast.error(e instanceof ApiError && e.code === "VERSION_CONFLICT" ? "This deal changed. Reloaded; try again." : errorMessage(e)); onDone(); },
    });
    return (
        <Dialog open={open} onOpenChange={setOpen}>
            <DialogTrigger asChild><Button size="sm" variant={outcome === "won" ? "blue" : "outline"}>{outcome === "won" ? "Mark won" : "Mark lost"}</Button></DialogTrigger>
            <DialogContent title={outcome === "won" ? "Mark deal won" : "Mark deal lost"} description={outcome === "won" ? "A won deal makes the contact a customer." : "A reason is required so you can see why deals are lost."}>
                <form className="space-y-4" onSubmit={(e) => { e.preventDefault(); close.mutate(); }}>
                    <Select aria-label="Reason" value={reason} onChange={(e) => setReason(e.target.value)}>
                        {reasons.map((r) => <option key={r} value={r}>{r}</option>)}
                        <option value="__other">Other…</option>
                    </Select>
                    {reason === "__other" && <Input aria-label="Other reason" value={other} onChange={(e) => setOther(e.target.value)} maxLength={200} />}
                    <div className="flex justify-end gap-2">
                        <Button type="button" variant="outline" onClick={() => setOpen(false)}>Cancel</Button>
                        <Button type="submit" variant={outcome === "won" ? "blue" : "destructive"} disabled={close.isPending || (outcome === "lost" && !final)}>Confirm</Button>
                    </div>
                </form>
            </DialogContent>
        </Dialog>
    );
}

function EditDeal({ deal: d, onSaved }: { deal: Deal; onSaved: () => void }) {
    const { path } = useOrg();
    const [open, setOpen] = useState(false);
    const form = useForm({
        values: { title: d.title, value: fromMinor(d.value_minor, d.currency), probability: d.probability_manual ? String(d.probability) : "", expected_close_date: d.expected_close_date ?? "", owner_membership_id: d.owner_membership_id ?? "", competitors: d.competitors ?? "", description: d.description ?? "" },
    });
    const err = form.formState.errors;
    const save = form.handleSubmit(async (v) => {
        const minor = toMinor(v.value || "0", d.currency);
        if (minor === null) return form.setError("value", { message: "Enter an amount like 250000." });
        try {
            await unwrap(api.PATCH("/v1/organizations/{organization_id}/deals/{deal_id}", {
                params: { path: { ...path, deal_id: d.id } },
                body: {
                    expected_version: d.version, title: v.title, value_minor: minor, expected_close_date: v.expected_close_date || undefined,
                    owner_membership_id: v.owner_membership_id || undefined, competitors: v.competitors, description: v.description,
                    probability: v.probability ? Number(v.probability) : undefined, clear_probability: !v.probability && d.probability_manual,
                },
            }));
            setOpen(false);
            onSaved();
        } catch (e) {
            if (e instanceof ApiError && e.code === "VERSION_CONFLICT") { toast.error("Someone else changed this deal. Reloaded; review and save again."); onSaved(); return; }
            applyApiError(e, form.setError, ["title", "expected_close_date", "owner_membership_id", "competitors", "description", "probability"]);
        }
    });
    return (
        <Dialog open={open} onOpenChange={setOpen}>
            <DialogTrigger asChild><Button variant="ghost" size="xs">Edit</Button></DialogTrigger>
            <DialogContent title="Edit deal" wide>
                <form onSubmit={save} noValidate className="grid gap-4 sm:grid-cols-2">
                    <Field label="Title" required error={err.title?.message} className="sm:col-span-2">{(p) => <Input {...p} {...form.register("title", { required: "Enter a title." })} />}</Field>
                    <Field label={`Value (${d.currency})`} error={err.value?.message}>{(p) => <Input {...p} inputMode="decimal" {...form.register("value")} />}</Field>
                    <Field label="Win probability (%)" hint="Leave empty to use the stage's probability." error={err.probability?.message}>{(p) => <Input {...p} type="number" min={0} max={100} {...form.register("probability")} />}</Field>
                    <Field label="Expected close date">{(p) => <Input {...p} type="date" {...form.register("expected_close_date")} />}</Field>
                    <Field label="Owner">{(p) => <OwnerSelect {...p} {...form.register("owner_membership_id")} />}</Field>
                    <Field label="Competitors" className="sm:col-span-2">{(p) => <Input {...p} {...form.register("competitors")} />}</Field>
                    <Field label="Description" className="sm:col-span-2">{(p) => <Textarea {...p} {...form.register("description")} />}</Field>
                    <div className="flex justify-end gap-2 sm:col-span-2">
                        <Button type="button" variant="outline" onClick={() => setOpen(false)}>Cancel</Button>
                        <Button type="submit" variant="blue" disabled={form.formState.isSubmitting}>Save</Button>
                    </div>
                </form>
            </DialogContent>
        </Dialog>
    );
}
