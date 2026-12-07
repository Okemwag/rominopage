"use client";

import { Field, FormError } from "@/components/forms/field";
import { Button } from "@/components/ui/button";
import { Card, CardHeader } from "@/components/ui/card";
import { Dialog, DialogContent, DialogTrigger } from "@/components/ui/dialog";
import { Checkbox, Input, Select } from "@/components/ui/input";
import { ConfirmButton } from "@/components/workspace/confirm";
import { useOrg } from "@/components/workspace/org-context";
import { ListSkeleton, PageHeader, QueryError } from "@/components/workspace/states";
import { CUSTOM_FIELD_TYPES } from "@/constants/crm";
import { api, unwrap, type Schemas } from "@/lib/api/client";
import { errorMessage } from "@/lib/api/errors";
import { humanize } from "@/lib/format";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Plus } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";

type Def = Schemas["CustomfieldDefinition"];
const ENTITIES = [["contact", "Contacts"], ["company", "Companies"], ["lead", "Leads"], ["deal", "Deals"]] as const;

export function CustomFieldsSettings() {
    const { path, orgId, can } = useOrg();
    const queryClient = useQueryClient();
    const defs = useQuery({ queryKey: ["org", orgId, "custom-fields"], queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/custom-fields", { params: { path } })) });
    const manage = can("organization.manage");
    return (
        <>
            <PageHeader title="Custom fields" description="Extra details your business tracks, such as plot number, vehicle model or intake term." />
            {defs.isPending ? <ListSkeleton /> : defs.isError ? <QueryError error={defs.error} retry={() => defs.refetch()} /> : (
                <div className="grid gap-4 md:grid-cols-2">
                    {ENTITIES.map(([entity, label]) => {
                        const list = defs.data.filter((d) => d.entity_type === entity).sort((a, b) => a.position - b.position);
                        return (
                            <Card key={entity}>
                                <CardHeader title={label} action={manage && <FieldDialog entity={entity} position={list.length} />} />
                                <ul className="divide-y divide-border">
                                    {list.map((d) => (
                                        <li key={d.id} className="flex items-center gap-2 px-4 py-2.5 text-sm">
                                            <span className="min-w-0 flex-1">{d.label}{d.required && <span className="text-danger"> *</span>}<span className="block text-xs text-muted-foreground"><code>{d.key}</code> · {humanize(d.data_type)}{d.options?.length ? ` · ${d.options.join(", ")}` : ""}</span></span>
                                            {manage && <FieldDialog entity={entity} def={d} />}
                                            {manage && <ConfirmButton title={`Delete ${d.label}?`} description="Values already saved on records are kept but hidden." confirmLabel="Delete field" variant="ghost" size="xs"
                                                onConfirm={async () => { try { await unwrap(api.DELETE("/v1/organizations/{organization_id}/custom-fields/{field_id}", { params: { path: { ...path, field_id: d.id } } })); } catch (e) { toast.error(errorMessage(e)); } finally { await queryClient.invalidateQueries({ queryKey: ["org", orgId, "custom-fields"] }); } }}>Delete</ConfirmButton>}
                                        </li>
                                    ))}
                                    {list.length === 0 && <li className="px-4 py-5 text-center text-sm text-muted-foreground">No custom fields.</li>}
                                </ul>
                            </Card>
                        );
                    })}
                </div>
            )}
        </>
    );
}

function FieldDialog({ entity, def, position }: { entity: string; def?: Def; position?: number }) {
    const { path, orgId } = useOrg();
    const queryClient = useQueryClient();
    const [open, setOpen] = useState(false);
    const [label, setLabel] = useState(def?.label ?? "");
    const [key, setKey] = useState(def?.key ?? "");
    const [type, setType] = useState(def?.data_type ?? "text");
    const [options, setOptions] = useState((def?.options ?? []).join(", "));
    const [required, setRequired] = useState(def?.required ?? false);
    const [error, setError] = useState<string>();
    const derived = key || label.trim().toLowerCase().replace(/[^a-z0-9]+/g, "_").replace(/^_+|_+$/g, "").replace(/^(\d)/, "f_$1");
    const save = async () => {
        setError(undefined);
        const body = { entity_type: entity, key: derived, label: label.trim(), data_type: type, required, options: type.includes("select") ? options.split(",").map((o) => o.trim()).filter(Boolean) : undefined, position: def?.position ?? position ?? 0 };
        try {
            if (def) await unwrap(api.PATCH("/v1/organizations/{organization_id}/custom-fields/{field_id}", { params: { path: { ...path, field_id: def.id } }, body }));
            else await unwrap(api.POST("/v1/organizations/{organization_id}/custom-fields", { params: { path }, body }));
            await queryClient.invalidateQueries({ queryKey: ["org", orgId, "custom-fields"] });
            setOpen(false);
            if (!def) { setLabel(""); setKey(""); setOptions(""); setRequired(false); }
        } catch (e) { setError(errorMessage(e)); }
    };
    return (
        <Dialog open={open} onOpenChange={setOpen}>
            <DialogTrigger asChild>{def ? <Button size="xs" variant="ghost">Edit</Button> : <Button size="xs" variant="ghost"><Plus /> Add</Button>}</DialogTrigger>
            <DialogContent title={def ? `Edit ${def.label}` : `New ${humanize(entity).toLowerCase()} field`}>
                <form className="space-y-4" onSubmit={(e) => { e.preventDefault(); void save(); }}>
                    <FormError message={error} />
                    <Field label="Label" required>{(p) => <Input {...p} value={label} onChange={(e) => setLabel(e.target.value)} placeholder="e.g. Plot number" />}</Field>
                    <Field label="Key" hint={`Used in imports and the API: ${derived || "…"}`}>{(p) => <Input {...p} value={key} disabled={Boolean(def)} onChange={(e) => setKey(e.target.value)} placeholder="Derived from the label" />}</Field>
                    <Field label="Type">{(p) => <Select {...p} value={type} disabled={Boolean(def)} onChange={(e) => setType(e.target.value)}>{CUSTOM_FIELD_TYPES.map((t) => <option key={t} value={t}>{t === "boolean" ? "Yes/no" : humanize(t)}</option>)}</Select>}</Field>
                    {type.includes("select") && <Field label="Options" hint="Comma separated.">{(p) => <Input {...p} value={options} onChange={(e) => setOptions(e.target.value)} />}</Field>}
                    <Checkbox label="Required" checked={required} onChange={(e) => setRequired(e.target.checked)} />
                    <div className="flex justify-end gap-2">
                        <Button type="button" variant="outline" onClick={() => setOpen(false)}>Cancel</Button>
                        <Button type="submit" variant="blue" disabled={!label.trim()}>Save</Button>
                    </div>
                </form>
            </DialogContent>
        </Dialog>
    );
}
