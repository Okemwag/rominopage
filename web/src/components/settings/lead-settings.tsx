"use client";

import { NoAccess } from "@/components/settings/nav";
import { Field, FormError } from "@/components/forms/field";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardHeader } from "@/components/ui/card";
import { Checkbox, Input, Select } from "@/components/ui/input";
import { useOrg } from "@/components/workspace/org-context";
import { ListSkeleton, PageHeader, QueryError } from "@/components/workspace/states";
import { SOURCE_TYPES } from "@/constants/crm";
import { api, unwrap, type Schemas } from "@/lib/api/client";
import { errorMessage } from "@/lib/api/errors";
import { useLeadSources, useQualification } from "@/lib/api/hooks";
import { humanize } from "@/lib/format";
import { useQueryClient } from "@tanstack/react-query";
import { Plus, Trash2 } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";

type QField = Schemas["QualificationField"];

export function LeadSettings() {
    const { can } = useOrg();
    if (!can("lead.read")) return <NoAccess what="lead settings" />;
    return (
        <>
            <PageHeader title="Lead scoring and sources" description="How leads are qualified and scored, and where they come from." />
            <div className="space-y-6"><QualificationEditor /><Sources /></div>
        </>
    );
}

function QualificationEditor() {
    const { path, orgId, can } = useOrg();
    const queryClient = useQueryClient();
    const qual = useQualification();
    const [draft, setDraft] = useState<{ fields: QField[]; hot: number; warm: number } | null>(null);
    const [template, setTemplate] = useState("");
    const [error, setError] = useState<string>();
    const manage = can("organization.manage");
    if (qual.isPending) return <ListSkeleton rows={4} />;
    if (qual.isError) return <QueryError error={qual.error} retry={() => qual.refetch()} />;
    const q = qual.data;
    const d = draft ?? { fields: q.fields, hot: q.hot_threshold, warm: q.warm_threshold };
    const total = d.fields.reduce((n, f) => n + f.points, 0);
    const edit = (i: number, patch: Partial<QField>) => setDraft({ ...d, fields: d.fields.map((f, j) => (j === i ? { ...f, ...patch } : f)) });
    const save = async (body: Schemas["LeadQualificationInput"]) => {
        setError(undefined);
        try {
            await unwrap(api.PUT("/v1/organizations/{organization_id}/lead-qualification", { params: { path }, body }));
            setDraft(null); setTemplate("");
            toast.success("Qualification saved. Existing leads keep their score until requalified.");
            await queryClient.invalidateQueries({ queryKey: ["org", orgId, "qualification"] });
        } catch (e) { setError(errorMessage(e)); }
    };
    return (
        <Card>
            <CardHeader title={`Qualification · ${humanize(q.framework)}`} />
            <div className="space-y-4 p-4 text-sm">
                <FormError message={error} />
                <p className="text-muted-foreground">Each answered question adds its points. Leads at or above the hot threshold are hot; at or above warm are warm. Starred questions must be answered before converting a lead.</p>
                {manage && (
                    <div className="flex flex-wrap items-end gap-2">
                        <Field label="Replace with a template">{(p) => <Select {...p} className="w-56" value={template} onChange={(e) => setTemplate(e.target.value)}><option value="">Choose…</option>{q.templates.map((t) => <option key={t} value={t}>{humanize(t)}</option>)}</Select>}</Field>
                        <Button variant="outline" className="h-10" disabled={!template} onClick={() => save({ template })}>Apply template</Button>
                    </div>
                )}
                <div className="overflow-x-auto">
                    <table className="w-full text-left text-sm">
                        <thead className="text-xs text-muted-foreground"><tr><th className="py-2 pr-2 font-medium">Question</th><th className="px-2 font-medium">Type</th><th className="px-2 font-medium">Points</th><th className="px-2 font-medium">Needed to convert</th>{manage && <th />}</tr></thead>
                        <tbody>
                            {d.fields.map((f, i) => (
                                <tr key={f.key} className="border-t border-border">
                                    <td className="py-2 pr-2">{manage ? <Input aria-label="Question" className="h-9" value={f.label} onChange={(e) => edit(i, { label: e.target.value })} /> : f.label}</td>
                                    <td className="px-2">{manage ? (
                                        <Select aria-label="Answer type" className="h-9 w-28" value={f.type} onChange={(e) => edit(i, { type: e.target.value, options: e.target.value === "select" ? f.options ?? [] : undefined })}>
                                            {["boolean", "text", "number", "date", "select"].map((t) => <option key={t} value={t}>{t === "boolean" ? "Yes/no" : humanize(t)}</option>)}
                                        </Select>
                                    ) : humanize(f.type)}
                                        {manage && f.type === "select" && <Input aria-label="Options, comma separated" placeholder="Options, comma separated" className="mt-1 h-9" value={(f.options ?? []).join(", ")} onChange={(e) => edit(i, { options: e.target.value.split(",").map((x) => x.trim()).filter(Boolean) })} />}
                                    </td>
                                    <td className="px-2">{manage ? <Input aria-label="Points" type="number" min={0} max={100} className="h-9 w-20" value={f.points} onChange={(e) => edit(i, { points: Number(e.target.value) })} /> : f.points}</td>
                                    <td className="px-2">{manage ? <input type="checkbox" aria-label="Needed to convert" checked={f.required_for_conversion} onChange={(e) => edit(i, { required_for_conversion: e.target.checked })} /> : f.required_for_conversion ? "Yes" : "No"}</td>
                                    {manage && <td><Button size="icon" variant="ghost" className="size-8 hover:translate-y-0" aria-label={`Remove ${f.label}`} onClick={() => setDraft({ ...d, fields: d.fields.filter((_, j) => j !== i) })}><Trash2 /></Button></td>}
                                </tr>
                            ))}
                        </tbody>
                    </table>
                </div>
                <p className="text-xs text-muted-foreground">Maximum score {total}.</p>
                {manage && (
                    <div className="flex flex-wrap items-end gap-3">
                        <Button variant="outline" size="sm" onClick={() => setDraft({ ...d, fields: [...d.fields, { key: `custom_${Date.now().toString(36)}`, label: "New question", type: "boolean", points: 10, required_for_conversion: false }] })}><Plus /> Add question</Button>
                        <span className="flex-1" />
                        <Field label="Hot at">{(p) => <Input {...p} type="number" className="w-24" value={d.hot} onChange={(e) => setDraft({ ...d, hot: Number(e.target.value) })} />}</Field>
                        <Field label="Warm at">{(p) => <Input {...p} type="number" className="w-24" value={d.warm} onChange={(e) => setDraft({ ...d, warm: Number(e.target.value) })} />}</Field>
                        <Button variant="blue" className="h-10" disabled={!draft} onClick={() => save({ framework: "custom", fields: d.fields, hot_threshold: d.hot, warm_threshold: d.warm })}>Save questions</Button>
                    </div>
                )}
            </div>
        </Card>
    );
}

function Sources() {
    const { path, orgId, can } = useOrg();
    const queryClient = useQueryClient();
    const sources = useLeadSources();
    const [name, setName] = useState("");
    const [type, setType] = useState("other");
    const manage = can("organization.manage");
    const act = async (fn: () => Promise<unknown>) => {
        try { await fn(); } catch (e) { toast.error(errorMessage(e)); } finally { await queryClient.invalidateQueries({ queryKey: ["org", orgId, "lead-sources"] }); }
    };
    return (
        <Card>
            <CardHeader title="Lead sources" />
            <ul className="divide-y divide-border">
                {(sources.data ?? []).map((s) => (
                    <li key={s.id} className="flex items-center gap-3 px-4 py-2.5 text-sm">
                        <span className="min-w-0 flex-1">{s.name} <span className="text-xs text-muted-foreground">· {humanize(s.source_type)}</span></span>
                        {s.is_system && <Badge>Built in</Badge>}
                        {manage ? <Checkbox label="Active" checked={s.active} onChange={(e) => act(() => unwrap(api.PATCH("/v1/organizations/{organization_id}/lead-sources/{source_id}", { params: { path: { ...path, source_id: s.id } }, body: { name: s.name, source_type: s.source_type, active: e.target.checked } })))} />
                            : !s.active && <Badge>Inactive</Badge>}
                    </li>
                ))}
            </ul>
            {manage && (
                <form className="flex flex-wrap gap-2 border-t border-border p-4" onSubmit={(e) => { e.preventDefault(); void act(async () => { await unwrap(api.POST("/v1/organizations/{organization_id}/lead-sources", { params: { path }, body: { name: name.trim(), source_type: type, active: true } })); setName(""); }); }}>
                    <Input aria-label="Source name" placeholder="e.g. Nairobi Property Expo" className="min-w-48 flex-1" value={name} onChange={(e) => setName(e.target.value)} />
                    <Select aria-label="Source type" className="w-44" value={type} onChange={(e) => setType(e.target.value)}>{SOURCE_TYPES.map((t) => <option key={t} value={t}>{humanize(t)}</option>)}</Select>
                    <Button type="submit" variant="outline" className="h-10" disabled={!name.trim()}><Plus /> Add source</Button>
                </form>
            )}
        </Card>
    );
}
