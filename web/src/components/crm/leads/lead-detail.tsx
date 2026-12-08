"use client";

import { useNow } from "@/hooks/use-now";
import { EnumSelect, OwnerSelect } from "@/components/crm/pickers";
import { assignmentReason, SlaBadge, SourceBadge } from "@/components/crm/leads/lead-badges";
import { RelatedTasks } from "@/components/crm/related";
import { Timeline } from "@/components/crm/timeline";
import { applyApiError, Field, FormError } from "@/components/forms/field";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardHeader } from "@/components/ui/card";
import { Dialog, DialogContent, DialogTrigger } from "@/components/ui/dialog";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { Checkbox, Input, Select, Textarea } from "@/components/ui/input";
import { ConfirmButton } from "@/components/workspace/confirm";
import { useOrg } from "@/components/workspace/org-context";
import { ListSkeleton, PageHeader, QueryError } from "@/components/workspace/states";
import { StatusBadge } from "@/components/workspace/status";
import { LEAD_MANUAL_TARGETS, PRIORITIES, TIMEFRAMES } from "@/constants/crm";
import { api, idempotencyKey, shouldRotateKey, unwrap, type Schemas } from "@/lib/api/client";
import { errorMessage } from "@/lib/api/errors";
import { useLeadSources, usePipelines, useQualification } from "@/lib/api/hooks";
import { formatDateTime, formatMoney, fromLocalInput, fromMinor, humanize, relativeTime, toLocalInput, toMinor } from "@/lib/format";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, ChevronDown, KanbanSquare, MessageCircle, Phone, Trash2 } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { Fragment, useState } from "react";
import { useForm } from "react-hook-form";
import { toast } from "sonner";

type Lead = Schemas["Lead"];

export function LeadDetail({ id }: { id: string }) {
    const { path, orgId, href, can, org } = useOrg();
    const router = useRouter();
    const queryClient = useQueryClient();
    const now = useNow();
    const lid = { ...path, lead_id: id };
    const lead = useQuery({ queryKey: ["org", orgId, "leads", "detail", id], queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/leads/{lead_id}", { params: { path: lid } })) });
    const contact = useQuery({
        queryKey: ["org", orgId, "contacts", "detail", lead.data?.contact_id],
        queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/contacts/{contact_id}", { params: { path: { ...path, contact_id: lead.data!.contact_id } } })),
        enabled: Boolean(lead.data?.contact_id),
    });
    const refresh = () => Promise.all(["leads", "timeline", "tasks"].map((k) => queryClient.invalidateQueries({ queryKey: ["org", orgId, k] })));
    const act = async (fn: () => Promise<unknown>, ok?: string) => {
        try {
            await fn();
            if (ok) toast.success(ok);
            await refresh();
        } catch (e) {
            toast.error(errorMessage(e));
        }
    };

    if (lead.isPending) return <ListSkeleton rows={4} />;
    if (lead.isError) return <QueryError error={lead.error} retry={() => lead.refetch()} />;
    const l = lead.data;
    const closed = l.status === "converted" || l.status === "archived" || Boolean(l.deleted_at);
    const targets = LEAD_MANUAL_TARGETS[l.status] ?? [];
    const phone = contact.data?.primary_phone;

    return (
        <>
            <PageHeader
                back={<Link href={href("/leads")} className="mb-2 inline-flex items-center gap-1 text-sm text-muted-foreground hover:text-foreground"><ArrowLeft className="size-4" /> Leads</Link>}
                title={l.title}
                description={
                    <span className="inline-flex flex-wrap items-center gap-2">
                        <StatusBadge value={l.status} />
                        {l.temperature !== "unclassified" && <StatusBadge value={l.temperature} />}
                        <Badge>Score {l.score}</Badge>
                        <SourceBadge type={l.source_type} name={l.source_name} />
                        <SlaBadge lead={l} now={now} />
                        <span>{l.owner_name ? `Owned by ${l.owner_name}` : "Unassigned"}</span>
                    </span>
                }
                actions={
                    <>
                        {phone && <Button asChild variant="outline" size="sm"><a href={`tel:${phone}`}><Phone /> Call</a></Button>}
                        {phone && <Button asChild variant="outline" size="sm"><a href={`https://wa.me/${phone.replace("+", "")}`} target="_blank" rel="noreferrer"><MessageCircle /> WhatsApp</a></Button>}
                        {l.converted_deal_id && <Button asChild variant="outline" size="sm"><Link href={href(`/deals/${l.converted_deal_id}`)}><KanbanSquare /> Open deal</Link></Button>}
                        {!closed && can("lead.update") && targets.length > 0 && (
                            <DropdownMenu>
                                <DropdownMenuTrigger asChild><Button variant="outline" size="sm">Change status <ChevronDown /></Button></DropdownMenuTrigger>
                                <DropdownMenuContent>
                                    {targets.filter((t) => t !== "unqualified").map((t) => (
                                        <DropdownMenuItem key={t} onSelect={() => act(() => unwrap(api.POST("/v1/organizations/{organization_id}/leads/{lead_id}/status", { params: { path: lid }, body: { status: t } })))}>{humanize(t)}</DropdownMenuItem>
                                    ))}
                                </DropdownMenuContent>
                            </DropdownMenu>
                        )}
                        {!closed && can("lead.update") && <QualifyDialog lead={l} onSaved={refresh} />}
                        {!closed && can("lead.convert") && <ConvertDialog lead={l} onDone={refresh} />}
                    </>
                }
            />
            <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_minmax(0,1.3fr)]">
                <div className="space-y-6">
                    <Card>
                        <CardHeader title="Details" action={!closed && can("lead.update") && <EditLead lead={l} onSaved={refresh} />} />
                        <dl className="grid grid-cols-[9rem_1fr] gap-x-3 gap-y-2 p-4 text-sm">
                            <dt className="text-muted-foreground">Contact</dt>
                            <dd><Link className="underline-offset-4 hover:underline" href={href(`/contacts/${l.contact_id}`)}>{l.contact_name}</Link>{phone && <span className="ml-2 text-muted-foreground tabular-nums">{phone}</span>}</dd>
                            <dt className="text-muted-foreground">Budget</dt><dd className="tabular-nums">{formatMoney(l.budget_minor, l.currency)}</dd>
                            <dt className="text-muted-foreground">Source</dt><dd>{l.source_name ?? humanize(l.source_type)}</dd>
                            <dt className="text-muted-foreground">Priority</dt><dd>{humanize(l.priority)}</dd>
                            <dt className="text-muted-foreground">Timeframe</dt><dd>{humanize(l.purchase_timeframe)}</dd>
                            <dt className="text-muted-foreground">Interest</dt><dd className="break-words">{l.product_interest ?? "—"}</dd>
                            <dt className="text-muted-foreground">Requirements</dt><dd className="whitespace-pre-wrap break-words">{l.requirements ?? "—"}</dd>
                            <dt className="text-muted-foreground">Next follow-up</dt>
                            <dd className={l.next_follow_up_at && new Date(l.next_follow_up_at) < new Date() ? "font-medium text-danger" : ""}>{l.next_follow_up_at ? `${formatDateTime(l.next_follow_up_at, org.timezone)} (${relativeTime(l.next_follow_up_at)})` : "—"}</dd>
                            <dt className="text-muted-foreground">First response</dt><dd>{l.first_response_at ? relativeTime(l.first_response_at) : <span className="text-warning">Not yet contacted</span>}</dd>
                            {l.disqualification_reason && <><dt className="text-muted-foreground">Disqualified</dt><dd>{l.disqualification_reason}</dd></>}
                        </dl>
                    </Card>
                    <AttributionCard attribution={l.attribution} />
                    {can("lead.assign") && !closed && <AssignCard lead={l} onSaved={refresh} />}
                    <QualificationCard lead={l} />
                    <RelatedTasks query={{ lead_id: l.id }} />
                    <Histories leadId={l.id} />
                    {can("lead.update") && (
                        <Card>
                            <CardHeader title="More actions" />
                            <div className="flex flex-wrap gap-2 p-4">
                                {!closed && targets.includes("unqualified") && <DisqualifyButton leadId={l.id} onDone={refresh} />}
                                {l.status === "archived" ? (
                                    <Button size="sm" variant="outline" onClick={() => act(() => unwrap(api.POST("/v1/organizations/{organization_id}/leads/{lead_id}/unarchive", { params: { path: lid } })), "Lead restored from the archive.")}>Unarchive</Button>
                                ) : l.status !== "converted" && (
                                    <ConfirmButton title="Archive this lead?" description="Archived leads leave active views but keep their history. You can unarchive later." confirmLabel="Archive" destructive={false}
                                        onConfirm={() => act(() => unwrap(api.POST("/v1/organizations/{organization_id}/leads/{lead_id}/archive", { params: { path: lid } })))}>Archive</ConfirmButton>
                                )}
                                <ConfirmButton title="Delete this lead?" description="The lead moves to deleted records and can be restored by an admin." confirmLabel="Delete lead"
                                    onConfirm={async () => {
                                        try {
                                            await unwrap(api.DELETE("/v1/organizations/{organization_id}/leads/{lead_id}", { params: { path: lid } }));
                                            await refresh();
                                            router.push(href("/leads"));
                                        } catch (e) { toast.error(errorMessage(e)); }
                                    }}><Trash2 /> Delete</ConfirmButton>
                            </div>
                        </Card>
                    )}
                </div>
                <Timeline entityType="lead" entityId={l.id} />
            </div>
        </>
    );
}

function EditLead({ lead: l, onSaved }: { lead: Lead; onSaved: () => void }) {
    const { path, org } = useOrg();
    const sources = useLeadSources();
    const [open, setOpen] = useState(false);
    const form = useForm({
        values: {
            title: l.title, budget: fromMinor(l.budget_minor, l.currency), priority: l.priority, purchase_timeframe: l.purchase_timeframe ?? "", source_id: l.source_id ?? "",
            product_interest: l.product_interest ?? "", requirements: l.requirements ?? "", next_follow_up_at: toLocalInput(l.next_follow_up_at, org.timezone), next_action: l.next_action ?? "",
        },
    });
    const err = form.formState.errors;
    const save = form.handleSubmit(async (v) => {
        const budget = v.budget ? toMinor(v.budget, l.currency) : null;
        if (v.budget && budget === null) return form.setError("budget", { message: "Enter an amount like 250000." });
        try {
            await unwrap(api.PATCH("/v1/organizations/{organization_id}/leads/{lead_id}", {
                params: { path: { ...path, lead_id: l.id } },
                body: {
                    expected_version: l.version, title: v.title, budget_minor: budget ?? undefined, priority: v.priority, purchase_timeframe: v.purchase_timeframe || undefined,
                    source_id: v.source_id || undefined, product_interest: v.product_interest, requirements: v.requirements, next_action: v.next_action,
                    next_follow_up_at: fromLocalInput(v.next_follow_up_at, org.timezone), clear_follow_up: !v.next_follow_up_at && Boolean(l.next_follow_up_at),
                },
            }));
            setOpen(false);
            onSaved();
        } catch (e) {
            applyApiError(e, form.setError, ["title", "priority", "purchase_timeframe", "source_id", "product_interest", "requirements", "next_follow_up_at", "next_action"]);
        }
    });
    return (
        <Dialog open={open} onOpenChange={setOpen}>
            <DialogTrigger asChild><Button variant="ghost" size="xs">Edit</Button></DialogTrigger>
            <DialogContent title="Edit lead" wide>
                <form onSubmit={save} noValidate className="grid gap-4 sm:grid-cols-2">
                    <Field label="Title" required error={err.title?.message} className="sm:col-span-2">{(p) => <Input {...p} {...form.register("title", { required: "Enter a title." })} />}</Field>
                    <Field label={`Budget (${l.currency || org.currency})`} error={err.budget?.message}>{(p) => <Input {...p} inputMode="decimal" {...form.register("budget")} />}</Field>
                    <Field label="Priority">{(p) => <EnumSelect {...p} values={PRIORITIES} {...form.register("priority")} />}</Field>
                    <Field label="Timeframe">{(p) => <EnumSelect {...p} values={TIMEFRAMES} emptyLabel="Not known" {...form.register("purchase_timeframe")} />}</Field>
                    <Field label="Source">{(p) => <Select {...p} {...form.register("source_id")}><option value="">Not set</option>{sources.data?.map((s) => <option key={s.id} value={s.id}>{s.name}</option>)}</Select>}</Field>
                    <Field label="Next follow-up" error={err.next_follow_up_at?.message}>{(p) => <Input {...p} type="datetime-local" {...form.register("next_follow_up_at")} />}</Field>
                    <Field label="Next action">{(p) => <Input {...p} placeholder="e.g. Send floor plans" {...form.register("next_action")} />}</Field>
                    <Field label="Product interest" className="sm:col-span-2">{(p) => <Input {...p} {...form.register("product_interest")} />}</Field>
                    <Field label="Requirements" className="sm:col-span-2">{(p) => <Textarea {...p} {...form.register("requirements")} />}</Field>
                    <div className="flex justify-end gap-2 sm:col-span-2">
                        <Button type="button" variant="outline" onClick={() => setOpen(false)}>Cancel</Button>
                        <Button type="submit" variant="blue" disabled={form.formState.isSubmitting}>Save</Button>
                    </div>
                </form>
            </DialogContent>
        </Dialog>
    );
}

/** Attribution keys in display order, with labels (ADR 0007 §8). */
const ATTRIBUTION_FIELDS: [string, string][] = [
    ["campaign_name", "Campaign"], ["ad_name", "Ad"], ["form_name", "Form"], ["page_name", "Facebook page"], ["platform", "Platform"],
    ["utm_source", "UTM source"], ["utm_medium", "UTM medium"], ["utm_campaign", "UTM campaign"], ["utm_term", "UTM term"], ["utm_content", "UTM content"],
    ["page_url", "Submitted on"], ["referrer", "Referrer"], ["submitted_at", "Submitted"],
];

/** Where an automatically captured lead came from: ad, campaign, form or web page. */
function AttributionCard({ attribution }: { attribution: Lead["attribution"] }) {
    const values = attribution as Record<string, string>;
    const rows = ATTRIBUTION_FIELDS.filter(([k]) => values[k]);
    if (rows.length === 0) return null;
    return (
        <Card>
            <CardHeader title="Where this lead came from" />
            <dl className="grid grid-cols-[9rem_1fr] gap-x-3 gap-y-2 p-4 text-sm">
                {rows.map(([k, label]) => (
                    <Fragment key={k}>
                        <dt className="text-muted-foreground">{label}</dt>
                        <dd className="min-w-0 break-words">
                            {k === "page_url" || k === "referrer" ? (
                                <a className="underline-offset-4 hover:underline" href={values[k]} target="_blank" rel="noopener noreferrer nofollow">{values[k]}</a>
                            ) : k === "platform" ? (values[k] === "ig" ? "Instagram" : "Facebook")
                                : k === "submitted_at" ? relativeTime(values[k]) : values[k]}
                        </dd>
                    </Fragment>
                ))}
            </dl>
        </Card>
    );
}

function AssignCard({ lead: l, onSaved }: { lead: Lead; onSaved: () => void }) {
    const { path } = useOrg();
    const [owner, setOwner] = useState(l.owner_membership_id ?? "");
    const [reason, setReason] = useState("");
    const assign = useMutation({
        mutationFn: () => unwrap(api.POST("/v1/organizations/{organization_id}/leads/{lead_id}/assign", { params: { path: { ...path, lead_id: l.id } }, body: { owner_membership_id: owner || undefined, reason: reason || undefined } })),
        onSuccess: () => { toast.success("Lead reassigned."); setReason(""); onSaved(); },
        onError: (e) => toast.error(errorMessage(e)),
    });
    return (
        <Card>
            <CardHeader title="Assignment" />
            <form className="flex flex-wrap gap-2 p-4" onSubmit={(e) => { e.preventDefault(); assign.mutate(); }}>
                <OwnerSelect aria-label="Assign to" emptyLabel="Choose a person" value={owner} onChange={(e) => setOwner(e.target.value)} className="min-w-40 flex-1" />
                <Input aria-label="Reason (optional)" placeholder="Reason (optional)" value={reason} onChange={(e) => setReason(e.target.value)} className="min-w-40 flex-1" />
                <Button type="submit" size="sm" variant="outline" className="h-10" disabled={!owner || owner === l.owner_membership_id || assign.isPending}>Assign</Button>
            </form>
        </Card>
    );
}

function QualificationCard({ lead: l }: { lead: Lead }) {
    const qual = useQualification();
    const data = (l.qualification_data ?? {}) as Record<string, unknown>;
    if (!qual.data) return null;
    return (
        <Card>
            <CardHeader title={`Qualification · ${humanize(qual.data.framework)}`} />
            <dl className="grid grid-cols-[1fr_auto] gap-x-3 gap-y-2 p-4 text-sm">
                {qual.data.fields.map((f) => {
                    const v = data[f.key];
                    const shown = v === undefined || v === null || v === "" ? <span className="text-muted-foreground">—</span> : typeof v === "boolean" ? (v ? "Yes" : "No") : String(v);
                    return (
                        <div key={f.key} className="contents">
                            <dt className="text-muted-foreground">{f.label}{f.required_for_conversion && <span className="text-danger" title="Needed before conversion"> *</span>}</dt>
                            <dd className="text-right">{shown}</dd>
                        </div>
                    );
                })}
            </dl>
        </Card>
    );
}

function QualifyDialog({ lead: l, onSaved }: { lead: Lead; onSaved: () => void }) {
    const { path } = useOrg();
    const qual = useQualification();
    const [open, setOpen] = useState(false);
    const [values, setValues] = useState<Record<string, unknown>>(() => ({ ...(l.qualification_data as Record<string, unknown>) }));
    const [mark, setMark] = useState(true);
    const [error, setError] = useState<string>();
    const save = useMutation({
        mutationFn: () => {
            const clean = Object.fromEntries(Object.entries(values).filter(([, v]) => v !== "" && v !== undefined));
            return unwrap(api.POST("/v1/organizations/{organization_id}/leads/{lead_id}/qualify", { params: { path: { ...path, lead_id: l.id } }, body: { qualification_data: clean, mark_qualified: mark } }));
        },
        onSuccess: (res) => { toast.success(`Saved. Score ${res.score}, ${humanize(res.temperature).toLowerCase()}.`); setOpen(false); onSaved(); },
        onError: (e) => setError(errorMessage(e)),
    });
    const set = (k: string, v: unknown) => setValues((s) => ({ ...s, [k]: v }));
    return (
        <Dialog open={open} onOpenChange={(o) => { setOpen(o); setError(undefined); }}>
            <DialogTrigger asChild><Button variant="outline" size="sm">Qualify</Button></DialogTrigger>
            <DialogContent title="Qualify lead" description="Answers score the lead and set its temperature. Starred questions are needed before converting it to a deal." wide>
                <form className="grid gap-4 sm:grid-cols-2" onSubmit={(e) => { e.preventDefault(); save.mutate(); }}>
                    <div className="sm:col-span-2 empty:hidden"><FormError message={error} /></div>
                    {qual.data?.fields.map((f) => {
                        const label = f.label + (f.required_for_conversion ? " *" : "");
                        const v = values[f.key];
                        if (f.type === "boolean") {
                            return (
                                <Field key={f.key} label={label}>
                                    {(p) => (
                                        <Select {...p} value={v === true ? "yes" : v === false ? "no" : ""} onChange={(e) => set(f.key, e.target.value === "" ? undefined : e.target.value === "yes")}>
                                            <option value="">Not known</option><option value="yes">Yes</option><option value="no">No</option>
                                        </Select>
                                    )}
                                </Field>
                            );
                        }
                        if (f.type === "select") {
                            return <Field key={f.key} label={label}>{(p) => <Select {...p} value={(v as string) ?? ""} onChange={(e) => set(f.key, e.target.value || undefined)}><option value="">Not known</option>{f.options?.map((o) => <option key={o} value={o}>{o}</option>)}</Select>}</Field>;
                        }
                        return (
                            <Field key={f.key} label={label}>
                                {(p) => (
                                    <Input {...p} type={f.type === "number" ? "number" : f.type === "date" ? "date" : "text"} value={v === undefined || v === null ? "" : String(v)}
                                        onChange={(e) => set(f.key, f.type === "number" ? (e.target.value === "" ? undefined : Number(e.target.value)) : e.target.value)} />
                                )}
                            </Field>
                        );
                    })}
                    <Checkbox className="sm:col-span-2" label="Mark as qualified" checked={mark} onChange={(e) => setMark(e.target.checked)} />
                    <div className="flex justify-end gap-2 sm:col-span-2">
                        <Button type="button" variant="outline" onClick={() => setOpen(false)}>Cancel</Button>
                        <Button type="submit" variant="blue" disabled={save.isPending}>{save.isPending ? "Saving…" : "Save answers"}</Button>
                    </div>
                </form>
            </DialogContent>
        </Dialog>
    );
}

function ConvertDialog({ lead: l, onDone }: { lead: Lead; onDone: () => void }) {
    const { path, href, orgId } = useOrg();
    const router = useRouter();
    const queryClient = useQueryClient();
    const pipelines = usePipelines();
    const [open, setOpen] = useState(false);
    const [pipelineId, setPipelineId] = useState("");
    const [stageId, setStageId] = useState("");
    const [title, setTitle] = useState(l.title);
    const [value, setValue] = useState(fromMinor(l.budget_minor, l.currency));
    const [error, setError] = useState<string>();
    const [idemKey, setIdemKey] = useState(() => idempotencyKey());
    const pipeline = pipelines.data?.find((p) => p.id === pipelineId) ?? pipelines.data?.find((p) => p.is_default) ?? pipelines.data?.[0];
    const stages = pipeline?.stages.filter((s) => s.stage_type === "open") ?? [];
    const convert = useMutation({
        mutationFn: () => {
            const minor = value ? toMinor(value, l.currency) : null;
            if (value && minor === null) throw new Error("Enter a deal value like 250000.");
            return unwrap(api.POST("/v1/organizations/{organization_id}/leads/{lead_id}/convert", {
                params: { path: { ...path, lead_id: l.id } },
                headers: { "Idempotency-Key": idemKey },
                body: { deal_title: title, pipeline_id: pipeline?.id, stage_id: stageId || undefined, value_minor: minor ?? undefined },
            }));
        },
        onSuccess: async (res) => {
            toast.success(res.created ? "Deal created." : "This lead was already converted; opening its deal.");
            await queryClient.invalidateQueries({ queryKey: ["org", orgId, "deals"] });
            onDone();
            router.push(href(`/deals/${res.deal.id}`));
        },
        onError: (e) => {
            if (shouldRotateKey(e)) setIdemKey(idempotencyKey());
            setError(e instanceof Error && !("code" in e) ? e.message : errorMessage(e));
        },
    });
    return (
        <Dialog open={open} onOpenChange={(o) => { setOpen(o); setError(undefined); }}>
            <DialogTrigger asChild><Button variant="blue" size="sm">Convert to deal</Button></DialogTrigger>
            <DialogContent title="Convert to deal" description="Creates a deal in your pipeline and marks the lead converted. Converting twice opens the same deal.">
                <form className="space-y-4" onSubmit={(e) => { e.preventDefault(); convert.mutate(); }}>
                    <FormError message={error} />
                    <Field label="Deal title">{(p) => <Input {...p} value={title} onChange={(e) => setTitle(e.target.value)} />}</Field>
                    <Field label={`Value (${l.currency})`}>{(p) => <Input {...p} inputMode="decimal" value={value} onChange={(e) => setValue(e.target.value)} />}</Field>
                    <Field label="Pipeline">{(p) => <Select {...p} value={pipeline?.id ?? ""} onChange={(e) => { setPipelineId(e.target.value); setStageId(""); }}>{pipelines.data?.filter((x) => x.is_active).map((x) => <option key={x.id} value={x.id}>{x.name}</option>)}</Select>}</Field>
                    <Field label="Stage">{(p) => <Select {...p} value={stageId} onChange={(e) => setStageId(e.target.value)}><option value="">First stage</option>{stages.map((s) => <option key={s.id} value={s.id}>{s.name}</option>)}</Select>}</Field>
                    <div className="flex justify-end gap-2">
                        <Button type="button" variant="outline" onClick={() => setOpen(false)}>Cancel</Button>
                        <Button type="submit" variant="blue" disabled={convert.isPending || !title.trim()}>{convert.isPending ? "Converting…" : "Create deal"}</Button>
                    </div>
                </form>
            </DialogContent>
        </Dialog>
    );
}

function DisqualifyButton({ leadId, onDone }: { leadId: string; onDone: () => void }) {
    const { path } = useOrg();
    const [open, setOpen] = useState(false);
    const [reason, setReason] = useState("");
    const save = useMutation({
        mutationFn: () => unwrap(api.POST("/v1/organizations/{organization_id}/leads/{lead_id}/disqualify", { params: { path: { ...path, lead_id: leadId } }, body: { reason } })),
        onSuccess: () => { setOpen(false); onDone(); },
        onError: (e) => toast.error(errorMessage(e)),
    });
    return (
        <Dialog open={open} onOpenChange={setOpen}>
            <DialogTrigger asChild><Button size="sm" variant="outline">Disqualify</Button></DialogTrigger>
            <DialogContent title="Disqualify lead" description="Say why, so reports show where leads are lost. You can requalify later.">
                <form className="space-y-4" onSubmit={(e) => { e.preventDefault(); save.mutate(); }}>
                    <Field label="Reason" required>{(p) => <Textarea {...p} value={reason} onChange={(e) => setReason(e.target.value)} placeholder="e.g. Budget too low, not a decision-maker" />}</Field>
                    <div className="flex justify-end gap-2">
                        <Button type="button" variant="outline" onClick={() => setOpen(false)}>Cancel</Button>
                        <Button type="submit" variant="destructive" disabled={!reason.trim() || save.isPending}>Disqualify</Button>
                    </div>
                </form>
            </DialogContent>
        </Dialog>
    );
}

function Histories({ leadId }: { leadId: string }) {
    const { path, orgId, org } = useOrg();
    const lid = { ...path, lead_id: leadId };
    const statuses = useQuery({ queryKey: ["org", orgId, "leads", "status-history", leadId], queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/leads/{lead_id}/status-history", { params: { path: lid } })) });
    const assigns = useQuery({ queryKey: ["org", orgId, "leads", "assignment-history", leadId], queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/leads/{lead_id}/assignment-history", { params: { path: lid } })) });
    return (
        <Card>
            <CardHeader title="History" />
            <ol className="space-y-2 p-4 text-sm">
                {[
                    ...(statuses.data ?? []).map((s) => ({ at: s.changed_at, text: `${s.previous_status ? `${humanize(s.previous_status)} → ${humanize(s.new_status)}` : `Created as ${humanize(s.new_status).toLowerCase()}`}${s.reason && s.reason !== "created" ? ` · ${s.reason}` : ""}`, by: s.changed_by_name })),
                    ...(assigns.data ?? []).map((a) => ({ at: a.assigned_at, text: `Assigned to ${a.assigned_name ?? "team"}${a.previous_name ? ` (was ${a.previous_name})` : ""}${a.reason ? ` · ${assignmentReason(a.reason)}` : ""}`, by: a.assigned_by_name ?? (a.reason?.startsWith("rule:") || a.reason === "sla_escalation" ? "Automatic" : undefined) })),
                ]
                    .sort((a, b) => b.at.localeCompare(a.at))
                    .map((h, i) => (
                        <li key={i} className="flex gap-2">
                            <time className="w-32 shrink-0 text-xs text-muted-foreground" dateTime={h.at}>{formatDateTime(h.at, org.timezone)}</time>
                            <span>{h.text}{h.by && <span className="text-muted-foreground"> · {h.by}</span>}</span>
                        </li>
                    ))}
            </ol>
        </Card>
    );
}
