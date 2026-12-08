"use client";

import { sourceLabel } from "@/components/crm/leads/lead-badges";
import { NoAccess } from "@/components/settings/nav";
import { Field, FormError } from "@/components/forms/field";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Dialog, DialogContent, DialogTrigger } from "@/components/ui/dialog";
import { Checkbox, Input, Select } from "@/components/ui/input";
import { ConfirmButton } from "@/components/workspace/confirm";
import { useOrg } from "@/components/workspace/org-context";
import { EmptyState, ListSkeleton, PageHeader, QueryError } from "@/components/workspace/states";
import { PRIORITIES, SOURCE_TYPES } from "@/constants/crm";
import { api, unwrap, unwrapList, type Schemas } from "@/lib/api/client";
import { ApiError, errorMessage } from "@/lib/api/errors";
import { useMembers } from "@/lib/api/hooks";
import { humanize } from "@/lib/format";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowUp, Gauge, Pencil, RefreshCw, Shuffle, Timer, UserCheck, X } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";

type Rule = Schemas["Rule"];

const STRATEGIES = [
    { value: "round_robin", label: "Take turns", hint: "Each new lead goes to the next person in the list.", icon: RefreshCw },
    { value: "load_balanced", label: "Least busy first", hint: "The person with the fewest open leads gets the next one.", icon: Gauge },
    { value: "specific_member", label: "First available", hint: "The first person in the list, unless they're full.", icon: UserCheck },
] as const;

export function useAssignmentRules() {
    const { path, orgId } = useOrg();
    return useQuery({
        queryKey: ["org", orgId, "assignment-rules"],
        queryFn: () => unwrapList(api.GET("/v1/organizations/{organization_id}/assignment-rules", { params: { path } })),
    });
}

export function AssignmentSettings() {
    const { can } = useOrg();
    const rules = useAssignmentRules();
    if (!can("lead.assign")) return <NoAccess what="lead assignment" />;
    return (
        <>
            <PageHeader
                title="Assignment and reply time"
                description="Send each new lead to the right person automatically, and get alerted when nobody replies in time. The first matching rule wins."
                actions={<RuleDialog />}
            />
            {rules.isPending ? <ListSkeleton rows={3} /> : rules.isError ? <QueryError error={rules.error} retry={() => rules.refetch()} /> : rules.data.items.length === 0 ? (
                <EmptyState icon={Shuffle} title="No assignment rules yet"
                    description="Without a rule, new leads from Facebook and your website wait unassigned and admins are notified. Create one rule for your whole sales team to start."
                    action={<RuleDialog />} />
            ) : (
                <ol className="space-y-4">
                    {rules.data.items.map((r, i) => <li key={r.id}><RuleCard rule={r} position={i + 1} /></li>)}
                </ol>
            )}
        </>
    );
}

function RuleCard({ rule: r, position }: { rule: Rule; position: number }) {
    const { path, orgId } = useOrg();
    const queryClient = useQueryClient();
    const strategy = STRATEGIES.find((s) => s.value === r.strategy) ?? STRATEGIES[0];
    const conditions = [...r.conditions.source_types.map(sourceLabel), ...r.conditions.priorities.map((p) => `${humanize(p)} priority`)];
    return (
        <Card className="p-6">
            <div className="flex flex-wrap items-start gap-4">
                <span className="flex size-12 shrink-0 items-center justify-center rounded-2xl bg-brand/15 text-brand" aria-hidden="true"><strategy.icon className="size-6" /></span>
                <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-2">
                        <h2 className="text-lg font-semibold">{r.name}</h2>
                        <Badge>#{position}</Badge>
                        {!r.active && <Badge tone="warning">Paused</Badge>}
                    </div>
                    <p className="mt-1 text-sm text-muted-foreground">
                        {strategy.label} · {conditions.length ? `Only ${conditions.join(", ")}` : "All new leads"}
                    </p>
                </div>
                <div className="flex gap-2">
                    <RuleDialog rule={r} />
                    <ConfirmButton title={`Delete “${r.name}”?`} description="Leads already assigned keep their owner. New leads skip this rule." confirmLabel="Delete rule" variant="ghost" size="sm"
                        onConfirm={async () => {
                            try {
                                await unwrap(api.DELETE("/v1/organizations/{organization_id}/assignment-rules/{rule_id}", { params: { path: { ...path, rule_id: r.id } } }));
                            } catch (e) { toast.error(errorMessage(e)); }
                            await queryClient.invalidateQueries({ queryKey: ["org", orgId, "assignment-rules"] });
                        }}>Delete</ConfirmButton>
                </div>
            </div>
            <div className="mt-5 grid gap-4 md:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]">
                <div>
                    <h3 className="mb-2 text-sm font-medium text-muted-foreground">People</h3>
                    <ul className="flex flex-wrap gap-2">
                        {r.members.map((m) => (
                            <li key={m.membership_id} className="rounded-xl border border-border px-3 py-2 text-sm">
                                <span className={m.active ? "font-medium" : "text-muted-foreground line-through"}>{m.full_name}</span>
                                {!m.active && <span className="ml-1 text-xs text-muted-foreground">(inactive)</span>}
                                <span className="ml-2 text-xs text-muted-foreground tabular-nums">{m.open_leads}{m.max_open_leads ? ` / ${m.max_open_leads}` : ""} open</span>
                            </li>
                        ))}
                    </ul>
                </div>
                <div className="rounded-xl bg-muted/40 p-4 text-sm">
                    <p className="flex items-center gap-2 font-medium"><Timer className="size-4" aria-hidden="true" /> Reply time</p>
                    <p className="mt-1 text-muted-foreground">
                        {r.sla_minutes ? <>Within {formatMinutes(r.sla_minutes)}, then {r.sla_action === "reassign" ? "hand the lead to the next person" : "alert the owner and admins"}.</> : "No reply timer."}
                    </p>
                </div>
            </div>
        </Card>
    );
}

function formatMinutes(m: number) {
    if (m % 1440 === 0) return `${m / 1440} ${m === 1440 ? "day" : "days"}`;
    if (m % 60 === 0) return `${m / 60} ${m === 60 ? "hour" : "hours"}`;
    return `${m} minutes`;
}

type MemberRow = { membership_id: string; max_open_leads: string };

function RuleDialog({ rule }: { rule?: Rule }) {
    const { path, orgId } = useOrg();
    const queryClient = useQueryClient();
    const members = useMembers();
    const [open, setOpen] = useState(false);
    const [name, setName] = useState(rule?.name ?? "");
    const [strategy, setStrategy] = useState(rule?.strategy ?? "round_robin");
    const [rows, setRows] = useState<MemberRow[]>(rule?.members.map((m) => ({ membership_id: m.membership_id, max_open_leads: m.max_open_leads ? String(m.max_open_leads) : "" })) ?? []);
    const [sources, setSources] = useState<string[]>(rule?.conditions.source_types ?? []);
    const [priorities, setPriorities] = useState<string[]>(rule?.conditions.priorities ?? []);
    const [sla, setSla] = useState(rule?.sla_minutes ? String(rule.sla_minutes) : "15");
    const [slaAction, setSlaAction] = useState(rule?.sla_action ?? "notify");
    const [active, setActive] = useState(rule?.active ?? true);
    const [priority, setPriority] = useState(String(rule?.priority ?? 100));
    const [error, setError] = useState<string>();
    const [saving, setSaving] = useState(false);
    // The version the form was filled from: saving against it turns another
    // admin's change into a conflict instead of silently overwriting it.
    const [openedVersion, setOpenedVersion] = useState(rule?.version ?? 0);
    const chosen = new Set(rows.map((r) => r.membership_id));

    /** Every open starts from the rule as it is now, or from a blank rule. */
    const reset = () => {
        setName(rule?.name ?? "");
        setStrategy(rule?.strategy ?? "round_robin");
        setRows(rule?.members.map((m) => ({ membership_id: m.membership_id, max_open_leads: m.max_open_leads ? String(m.max_open_leads) : "" })) ?? []);
        setSources(rule?.conditions.source_types ?? []);
        setPriorities(rule?.conditions.priorities ?? []);
        setSla(rule ? (rule.sla_minutes ? String(rule.sla_minutes) : "") : "15");
        setSlaAction(rule?.sla_action ?? "notify");
        setActive(rule?.active ?? true);
        setPriority(String(rule?.priority ?? 100));
        setOpenedVersion(rule?.version ?? 0);
        setError(undefined);
    };
    const toggle = (list: string[], set: (v: string[]) => void, v: string) => set(list.includes(v) ? list.filter((x) => x !== v) : [...list, v]);

    const save = async () => {
        setError(undefined);
        setSaving(true);
        const body = {
            name, strategy, active, priority: priority.trim() === "" ? 100 : Number(priority),
            members: rows.map((r) => ({ membership_id: r.membership_id, max_open_leads: r.max_open_leads ? Number(r.max_open_leads) : undefined })),
            conditions: { source_types: sources, priorities },
            sla_minutes: sla ? Number(sla) : undefined,
            sla_action: slaAction,
        };
        try {
            if (rule) {
                await unwrap(api.PATCH("/v1/organizations/{organization_id}/assignment-rules/{rule_id}", { params: { path: { ...path, rule_id: rule.id } }, body: { ...body, expected_version: openedVersion } }));
            } else {
                await unwrap(api.POST("/v1/organizations/{organization_id}/assignment-rules", { params: { path }, body }));
            }
            await queryClient.invalidateQueries({ queryKey: ["org", orgId, "assignment-rules"] });
            toast.success(rule ? "Rule saved." : "Rule created. New leads are assigned automatically.");
            setOpen(false);
        } catch (e) {
            setError(e instanceof ApiError && e.code === "VERSION_CONFLICT"
                ? "Someone else changed this rule while you were editing. Close this window and open it again to see their changes."
                : errorMessage(e));
        } finally {
            setSaving(false);
        }
    };

    return (
        <Dialog open={open} onOpenChange={(o) => { if (o) reset(); setOpen(o); }}>
            <DialogTrigger asChild>
                {rule ? <Button variant="outline" size="sm"><Pencil /> Edit</Button> : <Button variant="blue"><Shuffle /> New rule</Button>}
            </DialogTrigger>
            <DialogContent wide title={rule ? `Edit “${rule.name}”` : "New assignment rule"} description="Rules are checked in order; the first one that matches a new lead assigns it.">
                <form className="space-y-6" onSubmit={(e) => { e.preventDefault(); void save(); }}>
                    <FormError message={error} />
                    <div className="grid gap-4 sm:grid-cols-[minmax(0,1fr)_8rem]">
                        <Field label="Name" required>{(p) => <Input {...p} value={name} onChange={(e) => setName(e.target.value)} placeholder="e.g. Nairobi sales floor" />}</Field>
                        <Field label="Order" hint="Lower runs first.">{(p) => <Input {...p} type="number" min={0} max={10000} value={priority} onChange={(e) => setPriority(e.target.value)} />}</Field>
                    </div>

                    <fieldset>
                        <legend className="mb-2 text-sm font-medium">How to share leads</legend>
                        <div className="grid gap-3 sm:grid-cols-3">
                            {STRATEGIES.map((s) => (
                                <label key={s.value} className={`flex cursor-pointer flex-col gap-2 rounded-xl border p-4 text-sm has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-brand ${strategy === s.value ? "border-brand bg-brand/10" : "border-border"}`}>
                                    <input type="radio" name="strategy" className="sr-only" value={s.value} checked={strategy === s.value} onChange={() => setStrategy(s.value)} />
                                    <s.icon className="size-6 text-brand" aria-hidden="true" />
                                    <span className="font-medium">{s.label}</span>
                                    <span className="text-muted-foreground">{s.hint}</span>
                                </label>
                            ))}
                        </div>
                    </fieldset>

                    <fieldset>
                        <legend className="mb-2 text-sm font-medium">People {strategy !== "load_balanced" && <span className="font-normal text-muted-foreground">(in order)</span>}</legend>
                        <ul className="space-y-2">
                            {rows.map((r, i) => {
                                const m = members.data?.find((x) => x.id === r.membership_id);
                                return (
                                    <li key={r.membership_id} className="flex flex-wrap items-center gap-2 rounded-xl border border-border p-2 pl-4">
                                        <span className="min-w-0 flex-1 truncate text-sm font-medium">{m?.full_name ?? "Former member"}</span>
                                        <label className="flex items-center gap-2 text-xs text-muted-foreground">
                                            Max open leads
                                            <Input className="h-9 w-24" type="number" min={1} max={10000} placeholder="Any" aria-label={`Maximum open leads for ${m?.full_name ?? "member"}`}
                                                value={r.max_open_leads} onChange={(e) => setRows(rows.map((x, j) => j === i ? { ...x, max_open_leads: e.target.value } : x))} />
                                        </label>
                                        <Button type="button" size="icon" variant="ghost" className="size-11" disabled={i === 0} aria-label={`Move ${m?.full_name ?? "this person"} up`}
                                            onClick={() => setRows(rows.map((x, j) => j === i - 1 ? rows[i] : j === i ? rows[i - 1] : x))}><ArrowUp aria-hidden="true" /></Button>
                                        <Button type="button" size="icon" variant="ghost" className="size-11" aria-label={`Remove ${m?.full_name ?? "this person"}`}
                                            onClick={() => setRows(rows.filter((_, j) => j !== i))}><X aria-hidden="true" /></Button>
                                    </li>
                                );
                            })}
                        </ul>
                        <Select className="mt-2" aria-label="Add a person" value="" onChange={(e) => e.target.value && setRows([...rows, { membership_id: e.target.value, max_open_leads: "" }])}>
                            <option value="">{rows.length ? "Add another person…" : "Add a person…"}</option>
                            {members.data?.filter((m) => m.status === "active" && !chosen.has(m.id)).map((m) => <option key={m.id} value={m.id}>{m.full_name}</option>)}
                        </Select>
                    </fieldset>

                    <fieldset>
                        <legend className="mb-1 text-sm font-medium">Which leads <span className="font-normal text-muted-foreground">(leave empty for all)</span></legend>
                        <div className="flex flex-wrap gap-x-5 gap-y-2 rounded-xl border border-border p-4">
                            {SOURCE_TYPES.filter((t) => t !== "import").map((t) => <Checkbox key={t} label={sourceLabel(t)} checked={sources.includes(t)} onChange={() => toggle(sources, setSources, t)} />)}
                        </div>
                        <div className="mt-2 flex flex-wrap gap-x-5 gap-y-2 px-4">
                            {PRIORITIES.map((p) => <Checkbox key={p} label={`${humanize(p)} priority`} checked={priorities.includes(p)} onChange={() => toggle(priorities, setPriorities, p)} />)}
                        </div>
                    </fieldset>

                    <div className="grid gap-4 sm:grid-cols-2">
                        <Field label="Reply within" hint="Minutes before the lead counts as overdue.">
                            {(p) => (
                                <Select {...p} value={sla} onChange={(e) => setSla(e.target.value)}>
                                    <option value="">No reply timer</option>
                                    {[5, 10, 15, 30, 60, 120, 240, 1440].map((m) => <option key={m} value={m}>{formatMinutes(m)}</option>)}
                                    {sla && ![5, 10, 15, 30, 60, 120, 240, 1440].includes(Number(sla)) && <option value={sla}>{formatMinutes(Number(sla))}</option>}
                                </Select>
                            )}
                        </Field>
                        <Field label="When time runs out">
                            {(p) => (
                                <Select {...p} value={slaAction} disabled={!sla} onChange={(e) => setSlaAction(e.target.value)}>
                                    <option value="notify">Alert the owner and admins</option>
                                    <option value="reassign">Give it to the next person</option>
                                </Select>
                            )}
                        </Field>
                    </div>
                    <Checkbox label="Rule is active" checked={active} onChange={(e) => setActive(e.target.checked)} />

                    <div className="flex flex-wrap items-center justify-end gap-2">
                        {rows.length === 0 && <p className="mr-auto text-sm text-muted-foreground">Add at least one person to save the rule.</p>}
                        <Button type="button" variant="outline" onClick={() => setOpen(false)}>Cancel</Button>
                        <Button type="submit" variant="blue" disabled={!name.trim() || rows.length === 0 || saving}>{saving ? "Saving…" : "Save rule"}</Button>
                    </div>
                </form>
            </DialogContent>
        </Dialog>
    );
}
