"use client";

import { NoAccess } from "@/components/settings/nav";
import { FormError } from "@/components/forms/field";
import { Badge, type BadgeTone } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardHeader } from "@/components/ui/card";
import { Dialog, DialogContent, DialogTrigger } from "@/components/ui/dialog";
import { Select } from "@/components/ui/input";
import { ConfirmButton } from "@/components/workspace/confirm";
import { useOrg } from "@/components/workspace/org-context";
import { ListSkeleton, PageHeader, QueryError } from "@/components/workspace/states";
import { api, unwrap, unwrapList, type Schemas } from "@/lib/api/client";
import { errorMessage } from "@/lib/api/errors";
import { humanize, relativeTime } from "@/lib/format";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { CircleAlert, Facebook, Instagram, Link2, RefreshCw, Settings2 } from "lucide-react";
import { useRouter, useSearchParams } from "next/navigation";
import { useEffect, useState } from "react";
import { toast } from "sonner";

const PROVIDER = "meta_lead_ads";

const CALLBACK_ERRORS: Record<string, string> = {
    cancelled: "Connecting to Facebook was cancelled.",
    expired: "That Facebook sign-in link expired. Try connecting again.",
    page_taken: "Connected, but some of your Facebook pages already belong to another SalesFlow workspace and were left out. Disconnect them there first.",
    forbidden: "Your role can't connect integrations. Ask an owner or admin.",
    permissions: "Facebook didn't grant the permissions SalesFlow needs. Connect again and allow access to your pages and leads.",
    failed: "We couldn't finish connecting to Facebook. Try again in a moment.",
};

const STATUS_TONE: Record<string, BadgeTone> = { active: "success", reauthorization_required: "danger", error: "danger", disconnected: "neutral", pending: "warning" };

/** Labels for the CRM fields a lead form question can fill (lead.IntakeTargets). */
export function targetLabel(t: string): string {
    if (t === "ignore") return "Don't import";
    if (t.startsWith("custom:")) return `Custom: ${t.slice(7)}`;
    return humanize(t);
}

export function useIntegrations() {
    const { path, orgId, can } = useOrg();
    return useQuery({
        queryKey: ["org", orgId, "integrations"],
        queryFn: () => unwrapList(api.GET("/v1/organizations/{organization_id}/integrations", { params: { path } })),
        enabled: can("integration.manage"),
    });
}

/** Reads ?meta=connected|error&reason=… left by the OAuth callback, once. */
function useCallbackResult() {
    const params = useSearchParams();
    const router = useRouter();
    const result = params.get("meta");
    const reason = params.get("reason") ?? "failed";
    useEffect(() => {
        if (!result) return;
        if (result === "connected") toast.success("Facebook connected. New leads from your forms will arrive in SalesFlow within a minute.");
        else toast.error(CALLBACK_ERRORS[reason] ?? CALLBACK_ERRORS.failed);
        router.replace(window.location.pathname, { scroll: false });
    }, [result, reason, router]);
}

export function IntegrationsSettings() {
    const { path, orgId, can } = useOrg();
    const queryClient = useQueryClient();
    useCallbackResult();
    const integrations = useIntegrations();
    const overview = useQuery({
        queryKey: ["org", orgId, "integrations", "meta"],
        queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/integrations/meta", { params: { path } })),
        enabled: can("integration.manage"),
    });
    const connect = useMutation({
        mutationFn: () => unwrap(api.POST("/v1/organizations/{organization_id}/integrations/meta/connect", { params: { path } })),
        onSuccess: (r) => { window.location.assign(r.authorize_url); },
        onError: (e) => toast.error(errorMessage(e)),
    });
    const sync = useMutation({
        mutationFn: () => unwrap(api.POST("/v1/organizations/{organization_id}/integrations/meta/sync", { params: { path } })),
        onSuccess: (data) => { queryClient.setQueryData(["org", orgId, "integrations", "meta"], data); toast.success("Pages and forms refreshed."); },
        onError: (e) => toast.error(errorMessage(e)),
    });
    if (!can("integration.manage")) return <NoAccess what="integrations" />;
    if (integrations.isPending || overview.isPending) return <ListSkeleton rows={3} />;
    if (integrations.isError) return <QueryError error={integrations.error} retry={() => integrations.refetch()} />;
    if (overview.isError) return <QueryError error={overview.error} retry={() => overview.refetch()} />;

    const meta = integrations.data.items.find((i) => i.provider === PROVIDER && i.status !== "disconnected");
    const needsReconnect = meta && meta.status !== "active";

    return (
        <>
            <PageHeader title="Facebook and Instagram" description="Leads from your Facebook and Instagram lead ads arrive here within seconds, matched to the right contact and assigned automatically." />

            <Card className="p-6">
                <div className="flex flex-wrap items-center gap-5">
                    <span className="flex size-14 shrink-0 items-center justify-center rounded-2xl bg-info/15 text-info" aria-hidden="true"><Facebook className="size-7" /></span>
                    <div className="min-w-0 flex-1">
                        <div className="flex flex-wrap items-center gap-2">
                            <h2 className="text-lg font-semibold">Meta Lead Ads</h2>
                            {meta ? <Badge tone={STATUS_TONE[meta.status] ?? "neutral"}>{humanize(meta.status)}</Badge> : <Badge>Not connected</Badge>}
                        </div>
                        <p className="mt-1 text-sm text-muted-foreground">
                            {meta ? <>Connected as {meta.display_name}{meta.connected_by_name && ` by ${meta.connected_by_name}`}{meta.last_synced_at && ` · last lead ${relativeTime(meta.last_synced_at)}`}.</> : "Facebook pages, lead forms and Instagram lead ads."}
                        </p>
                    </div>
                    <div className="flex flex-wrap gap-2">
                        {(!meta || needsReconnect) && (
                            <Button variant="blue" className="h-11" disabled={!overview.data.configured || connect.isPending} onClick={() => connect.mutate()}>
                                <Link2 /> {connect.isPending ? "Opening Facebook…" : meta ? "Reconnect" : "Connect Facebook"}
                            </Button>
                        )}
                        {meta && !needsReconnect && <Button variant="outline" className="h-11" disabled={sync.isPending} onClick={() => sync.mutate()}><RefreshCw className={sync.isPending ? "animate-spin" : ""} /> Refresh forms</Button>}
                        {meta && (
                            <ConfirmButton title="Disconnect Facebook?" description="SalesFlow stops receiving new leads from your Facebook and Instagram forms and deletes the stored access. Existing leads stay." confirmLabel="Disconnect"
                                onConfirm={async () => {
                                    try {
                                        await unwrap(api.POST("/v1/organizations/{organization_id}/integrations/{integration_id}/disconnect", { params: { path: { ...path, integration_id: meta.id } } }));
                                        toast.success("Facebook disconnected.");
                                    } catch (e) { toast.error(errorMessage(e)); }
                                    await queryClient.invalidateQueries({ queryKey: ["org", orgId, "integrations"] });
                                }}>Disconnect</ConfirmButton>
                        )}
                    </div>
                </div>
                {!overview.data.configured && (
                    <p className="mt-5 flex gap-2 rounded-xl border border-warning/40 bg-warning/10 p-4 text-sm">
                        <CircleAlert className="mt-0.5 size-4 shrink-0 text-warning" aria-hidden="true" />
                        Facebook isn’t set up on this SalesFlow server yet. The server administrator needs to add the Meta app ID and secret.
                    </p>
                )}
                {needsReconnect && (
                    <p role="alert" className="mt-5 flex gap-2 rounded-xl border border-danger/40 bg-danger/10 p-4 text-sm">
                        <CircleAlert className="mt-0.5 size-4 shrink-0 text-danger" aria-hidden="true" />
                        Facebook stopped accepting SalesFlow’s access{meta.last_error ? ` (${meta.last_error})` : ""}. New leads are not arriving. Reconnect to resume; we’ll catch up on leads from the last few days.
                    </p>
                )}
            </Card>

            {meta && (
                <section aria-labelledby="meta-pages" className="mt-8">
                    <h2 id="meta-pages" className="mb-4 text-lg font-semibold">Pages and lead forms</h2>
                    {overview.data.pages.length === 0 ? (
                        <p className="rounded-xl border border-dashed border-border p-8 text-center text-sm text-muted-foreground">No Facebook pages were shared with SalesFlow. Reconnect and choose the pages that run your lead ads.</p>
                    ) : (
                        <div className="space-y-6">
                            {overview.data.pages.map((pg) => <PageCard key={pg.id} page={pg} targets={overview.data.targets} />)}
                        </div>
                    )}
                </section>
            )}
        </>
    );
}

function PageCard({ page, targets }: { page: Schemas["PageView"]; targets: string[] }) {
    return (
        <Card>
            <CardHeader className="px-6 py-4" title={<span className="flex items-center gap-2">{page.name}{!page.subscribed && <Badge tone="danger">Not receiving leads</Badge>}</span>} />
            {page.forms.length === 0 ? <p className="px-6 py-6 text-sm text-muted-foreground">This page has no lead forms yet.</p> : (
                <ul className="divide-y divide-border">
                    {page.forms.map((f) => <FormRow key={f.id} form={f} targets={targets} />)}
                </ul>
            )}
        </Card>
    );
}

function FormRow({ form: f, targets }: { form: Schemas["FormView"]; targets: string[] }) {
    const { path, orgId } = useOrg();
    const queryClient = useQueryClient();
    const toggle = useMutation({
        mutationFn: (enabled: boolean) => unwrap(api.PATCH("/v1/organizations/{organization_id}/integrations/meta/forms/{form_id}", { params: { path: { ...path, form_id: f.id } }, body: { enabled, mapping: f.mapping, expected_version: f.version } })),
        onSettled: () => queryClient.invalidateQueries({ queryKey: ["org", orgId, "integrations", "meta"] }),
        onError: (e) => toast.error(errorMessage(e)),
    });
    return (
        <li className="flex flex-wrap items-center gap-4 px-6 py-4">
            <div className="min-w-0 flex-1">
                <p className="truncate font-medium">{f.name}</p>
                <p className="mt-0.5 text-sm text-muted-foreground">
                    {f.leads_received} {f.leads_received === 1 ? "lead" : "leads"} received · {f.questions.length} questions{f.status !== "ACTIVE" && f.status ? ` · ${humanize(f.status.toLowerCase())} on Facebook` : ""}
                </p>
            </div>
            <MappingDialog form={f} targets={targets} />
            <button type="button" role="switch" aria-checked={f.enabled} aria-label={`Import leads from ${f.name}`} disabled={toggle.isPending}
                onClick={() => toggle.mutate(!f.enabled)}
                className="group flex min-h-11 min-w-11 shrink-0 items-center justify-center rounded-full focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand">
                <span aria-hidden className={`relative h-7 w-12 rounded-full border transition-colors ${f.enabled ? "border-brand bg-brand" : "border-input bg-muted"}`}>
                    <span className={`absolute top-[3px] size-5 rounded-full bg-white shadow transition-all ${f.enabled ? "left-6" : "left-[3px]"}`} />
                </span>
            </button>
        </li>
    );
}

function MappingDialog({ form: f, targets }: { form: Schemas["FormView"]; targets: string[] }) {
    const { path, orgId } = useOrg();
    const queryClient = useQueryClient();
    const [open, setOpen] = useState(false);
    const [mapping, setMapping] = useState<Record<string, string>>(f.mapping);
    const [error, setError] = useState<string>();
    const save = useMutation({
        mutationFn: () => unwrap(api.PATCH("/v1/organizations/{organization_id}/integrations/meta/forms/{form_id}", { params: { path: { ...path, form_id: f.id } }, body: { enabled: f.enabled, mapping: Object.fromEntries(Object.entries(mapping).filter(([, t]) => t)), expected_version: f.version } })),
        onSuccess: async () => { await queryClient.invalidateQueries({ queryKey: ["org", orgId, "integrations", "meta"] }); setOpen(false); toast.success("Field mapping saved."); },
        onError: (e) => setError(errorMessage(e)),
    });
    return (
        <Dialog open={open} onOpenChange={(o) => { setOpen(o); if (o) { setMapping(f.mapping); setError(undefined); } }}>
            <DialogTrigger asChild><Button variant="outline" size="sm"><Settings2 /> Fields</Button></DialogTrigger>
            <DialogContent wide title={`Fields for “${f.name}”`} description="Choose where each answer goes. Answers you don't map are kept as notes on the lead.">
                <form className="space-y-4" onSubmit={(e) => { e.preventDefault(); save.mutate(); }}>
                    <FormError message={error} />
                    <ul className="divide-y divide-border rounded-xl border border-border">
                        {f.questions.map((q) => (
                            <li key={q.key} className="grid items-center gap-2 p-4 sm:grid-cols-2">
                                <label htmlFor={`map-${q.key}`} className="text-sm">
                                    <span className="font-medium">{q.label || q.key}</span>
                                    <span className="block text-xs text-muted-foreground">{humanize(q.type.toLowerCase())}</span>
                                </label>
                                <Select id={`map-${q.key}`} value={mapping[q.key] ?? ""} onChange={(e) => setMapping({ ...mapping, [q.key]: e.target.value })}>
                                    <option value="">Keep as a note</option>
                                    {targets.map((t) => <option key={t} value={t}>{targetLabel(t)}</option>)}
                                    <option value={`custom:${q.key}`}>Custom field “{q.key}”</option>
                                </Select>
                            </li>
                        ))}
                    </ul>
                    <p className="flex items-center gap-2 text-xs text-muted-foreground"><Instagram className="size-3.5" aria-hidden="true" /> The same mapping applies to Instagram leads from this form.</p>
                    <div className="flex justify-end gap-2">
                        <Button type="button" variant="outline" onClick={() => setOpen(false)}>Cancel</Button>
                        <Button type="submit" variant="blue" disabled={save.isPending}>{save.isPending ? "Saving…" : "Save fields"}</Button>
                    </div>
                </form>
            </DialogContent>
        </Dialog>
    );
}
