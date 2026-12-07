"use client";

import { Field, FormError } from "@/components/forms/field";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardHeader } from "@/components/ui/card";
import { Select } from "@/components/ui/input";
import { useOrg } from "@/components/workspace/org-context";
import { PageHeader } from "@/components/workspace/states";
import { StatusBadge } from "@/components/workspace/status";
import { api, unwrap, type Schemas } from "@/lib/api/client";
import { errorMessage, toApiError } from "@/lib/api/errors";
import { humanize, relativeTime } from "@/lib/format";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Download, Upload } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";

const RUNNING = new Set(["pending", "queued", "processing", "running"]);

export function DataSettings() {
    const { can } = useOrg();
    return (
        <>
            <PageHeader title="Import and export" description="Bring in contacts or leads from a spreadsheet, or download your records as CSV." />
            <div className="space-y-6">
                {(can("contact.create") || can("lead.create")) && <ImportCard />}
                {can("data.export") && <ExportCard />}
            </div>
        </>
    );
}

/** Multipart upload; openapi-fetch's JSON body typing doesn't cover FormData, so this goes through fetch with the same proxy. */
async function upload<T>(path: string, form: FormData): Promise<T> {
    const res = await fetch(`/api${path}`, { method: "POST", body: form, credentials: "same-origin" });
    const json = await res.json().catch(() => null);
    if (!res.ok) throw toApiError(res.status, json);
    return (json as { data: T }).data;
}

function ImportCard() {
    const { orgId, can } = useOrg();
    const queryClient = useQueryClient();
    const base = `/v1/organizations/${orgId}/imports`;
    const [entity, setEntity] = useState(can("lead.create") ? "lead" : "contact");
    const [file, setFile] = useState<File | null>(null);
    const [preview, setPreview] = useState<Schemas["DataioPreview"] | null>(null);
    const [mapping, setMapping] = useState<Record<string, string>>({});
    const [strategy, setStrategy] = useState("skip");
    const [error, setError] = useState<string>();
    const [busy, setBusy] = useState(false);
    const imports = useQuery({
        queryKey: ["org", orgId, "imports"],
        queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/imports", { params: { path: { organization_id: orgId } } })),
        refetchInterval: (q) => (q.state.data?.some((i) => RUNNING.has(i.status)) ? 2000 : false),
    });
    const doPreview = async (f: File) => {
        setBusy(true); setError(undefined); setPreview(null);
        const form = new FormData();
        form.set("file", f); form.set("entity_type", entity);
        try {
            const p = await upload<Schemas["DataioPreview"]>(`${base}/preview`, form);
            setPreview(p); setMapping(p.suggested_mapping);
        } catch (e) { setError(errorMessage(e)); } finally { setBusy(false); }
    };
    const start = async () => {
        if (!file) return;
        setBusy(true); setError(undefined);
        const form = new FormData();
        form.set("file", file); form.set("entity_type", entity); form.set("duplicate_strategy", strategy);
        form.set("mapping", JSON.stringify(Object.fromEntries(Object.entries(mapping).filter(([, v]) => v))));
        try {
            await upload(`${base}`, form);
            toast.success("Import started. Rows are processed in the background.");
            setPreview(null); setFile(null);
            await queryClient.invalidateQueries({ queryKey: ["org", orgId, "imports"] });
        } catch (e) { setError(errorMessage(e)); } finally { setBusy(false); }
    };
    return (
        <Card>
            <CardHeader title="Import" />
            <div className="space-y-4 p-4 text-sm">
                <FormError message={error} />
                <div className="flex flex-wrap items-end gap-3">
                    <Field label="Import as">{(p) => <Select {...p} className="w-40" value={entity} onChange={(e) => { setEntity(e.target.value); setPreview(null); }}>{can("lead.create") && <option value="lead">Leads</option>}{can("contact.create") && <option value="contact">Contacts</option>}</Select>}</Field>
                    <Field label="CSV or Excel file" hint="First row must be column headings. Up to 5 MB.">
                        {(p) => <input {...p} type="file" accept=".csv,.xlsx,text/csv" className="block text-sm file:mr-3 file:rounded-md file:border file:border-border file:bg-muted file:px-3 file:py-2 file:text-foreground" onChange={(e) => { const f = e.target.files?.[0] ?? null; setFile(f); if (f) void doPreview(f); }} />}
                    </Field>
                </div>
                {busy && !preview && <p className="text-muted-foreground">Reading file…</p>}
                {preview && (
                    <div className="space-y-3">
                        <p>{preview.total_rows} rows found. Match each column to a field; unmatched columns are ignored.</p>
                        <ul className="grid gap-2 sm:grid-cols-2">
                            {preview.headers.map((h, i) => (
                                <li key={h} className="flex items-center gap-2">
                                    <span className="min-w-0 flex-1 truncate" title={h}>{h}<span className="block truncate text-xs text-muted-foreground">e.g. {preview.sample_rows[0]?.[i] || "—"}</span></span>
                                    <Select aria-label={`Field for column ${h}`} className="h-9 w-44" value={mapping[h] ?? ""} onChange={(e) => setMapping((m) => ({ ...m, [h]: e.target.value }))}>
                                        <option value="">Ignore</option>
                                        {preview.available_fields.map((f) => <option key={f} value={f}>{humanize(f.replace(/^custom\./, ""))}</option>)}
                                    </Select>
                                </li>
                            ))}
                        </ul>
                        <Field label="If a contact already exists (same phone or email)">{(p) => (
                            <Select {...p} className="max-w-sm" value={strategy} onChange={(e) => setStrategy(e.target.value)}>
                                <option value="skip">Skip the row</option><option value="update">Update the existing record</option><option value="create">Create anyway</option>
                            </Select>
                        )}</Field>
                        <div className="flex gap-2">
                            <Button variant="blue" disabled={busy || !Object.values(mapping).some(Boolean)} onClick={start}><Upload /> Import {preview.total_rows} rows</Button>
                            <Button variant="ghost" onClick={() => setPreview(null)}>Cancel</Button>
                        </div>
                    </div>
                )}
                <div>
                    <h3 className="mb-2 font-medium">Recent imports</h3>
                    <ul className="divide-y divide-border rounded-lg border border-border">
                        {(imports.data ?? []).map((i) => (
                            <li key={i.id} className="px-3 py-2.5">
                                <div className="flex flex-wrap items-center gap-2">
                                    <span className="min-w-0 flex-1 truncate font-medium">{i.filename}</span>
                                    <StatusBadge value={i.status} />
                                    <span className="text-xs text-muted-foreground">{relativeTime(i.created_at)}</span>
                                </div>
                                <p className="mt-1 text-xs text-muted-foreground">{humanize(i.entity_type)}s · {i.created_rows} created · {i.updated_rows} updated · {i.skipped_rows} skipped · {i.failed_rows} failed of {i.total_rows}</p>
                                {i.errors.length > 0 && (
                                    <details className="mt-1 text-xs"><summary className="cursor-pointer text-danger">{i.errors.length} row errors</summary>
                                        <ul className="mt-1 max-h-40 overflow-y-auto">{i.errors.map((e, n) => <li key={n}>Row {e.row}: {e.message}</li>)}</ul>
                                    </details>
                                )}
                            </li>
                        ))}
                        {imports.isSuccess && imports.data.length === 0 && <li className="px-3 py-4 text-center text-muted-foreground">No imports yet.</li>}
                    </ul>
                </div>
            </div>
        </Card>
    );
}

function ExportCard() {
    const { path, orgId } = useOrg();
    const queryClient = useQueryClient();
    const [entity, setEntity] = useState("contact");
    const exports = useQuery({
        queryKey: ["org", orgId, "exports"],
        queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/exports", { params: { path } })),
        refetchInterval: (q) => (q.state.data?.some((e) => RUNNING.has(e.status)) ? 2000 : false),
    });
    const start = async () => {
        try {
            await unwrap(api.POST("/v1/organizations/{organization_id}/exports", { params: { path }, body: { entity_type: entity } }));
            toast.success("Export started. It'll be ready to download in a moment.");
        } catch (e) { toast.error(errorMessage(e)); } finally { await queryClient.invalidateQueries({ queryKey: ["org", orgId, "exports"] }); }
    };
    return (
        <Card>
            <CardHeader title="Export" />
            <div className="space-y-4 p-4 text-sm">
                <p className="text-muted-foreground">Exports include only records you can see. Files are kept for 7 days and every download is audited.</p>
                <div className="flex gap-2">
                    <Select aria-label="What to export" className="w-40" value={entity} onChange={(e) => setEntity(e.target.value)}><option value="contact">Contacts</option><option value="lead">Leads</option><option value="deal">Deals</option></Select>
                    <Button variant="outline" className="h-10" onClick={start}>Start export</Button>
                </div>
                <ul className="divide-y divide-border rounded-lg border border-border">
                    {(exports.data ?? []).map((e) => (
                        <li key={e.id} className="flex flex-wrap items-center gap-2 px-3 py-2.5">
                            <span className="min-w-0 flex-1">{humanize(e.entity_type)}s <span className="text-xs text-muted-foreground">· {relativeTime(e.created_at)}{e.status === "completed" ? ` · ${e.row_count} rows` : ""}</span>{e.error && <span className="block text-xs text-danger">{e.error}</span>}</span>
                            {e.status === "completed" && new Date(e.expires_at) > new Date()
                                ? <Button asChild size="sm" variant="ghost"><a href={`/api/v1/organizations/${orgId}/exports/${e.id}/download`} download><Download /> Download</a></Button>
                                : e.status === "completed" ? <Badge>Expired</Badge> : <StatusBadge value={e.status} />}
                        </li>
                    ))}
                    {exports.isSuccess && exports.data.length === 0 && <li className="px-3 py-4 text-center text-muted-foreground">No exports yet.</li>}
                </ul>
            </div>
        </Card>
    );
}
