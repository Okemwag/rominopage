"use client";

import { NoAccess } from "@/components/settings/nav";
import { targetLabel } from "@/components/settings/integrations";
import { Field, FormError } from "@/components/forms/field";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardHeader } from "@/components/ui/card";
import { Checkbox, Input, Select, Textarea } from "@/components/ui/input";
import { Table, TBody, TD, TH, THead, TR } from "@/components/ui/table";
import { ConfirmButton } from "@/components/workspace/confirm";
import { useOrg } from "@/components/workspace/org-context";
import { EmptyState, ListSkeleton, PageHeader, QueryError } from "@/components/workspace/states";
import { api, unwrap, unwrapList, type Schemas } from "@/lib/api/client";
import { ApiError, errorMessage } from "@/lib/api/errors";
import { embedSnippet } from "@/lib/embed";
import { relativeTime } from "@/lib/format";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowDown, ArrowLeft, ArrowUp, Check, Copy, ExternalLink, FileText, Plus, Trash2 } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { toast } from "sonner";

type WebForm = Schemas["Form"];
type FormField = Schemas["Field"];

const FIELD_TYPES = [
    { value: "text", label: "Short answer" },
    { value: "email", label: "Email" },
    { value: "phone", label: "Phone" },
    { value: "textarea", label: "Long answer" },
    { value: "select", label: "Choice" },
] as const;

const INTAKE_TARGETS = ["first_name", "last_name", "full_name", "email", "phone", "job_title", "city", "company", "message", "product_interest"];

/** A form most businesses can publish unchanged. */
const STARTER: Schemas["WebformInput"] = {
    name: "Website enquiry",
    title: "Talk to us",
    description: "Leave your details and we'll get back to you shortly.",
    fields: [
        { key: "name", label: "Your name", type: "text", required: true, maps_to: "full_name" },
        { key: "phone", label: "Phone (WhatsApp)", type: "phone", required: true, maps_to: "phone" },
        { key: "email", label: "Email", type: "email", required: false, maps_to: "email" },
        { key: "message", label: "How can we help?", type: "textarea", required: false, maps_to: "message" },
    ],
    submit_label: "Send",
};

const canManage = (can: (p: string) => boolean) => can("integration.manage") || can("campaign.manage");

export function WebFormsSettings() {
    const { path, orgId, href, can } = useOrg();
    const router = useRouter();
    const queryClient = useQueryClient();
    const forms = useQuery({
        queryKey: ["org", orgId, "web-forms"],
        queryFn: () => unwrapList(api.GET("/v1/organizations/{organization_id}/web-forms", { params: { path } })),
        enabled: canManage(can),
    });
    const create = useMutation({
        mutationFn: () => unwrap(api.POST("/v1/organizations/{organization_id}/web-forms", { params: { path }, body: STARTER })),
        onSuccess: async (f) => {
            await queryClient.invalidateQueries({ queryKey: ["org", orgId, "web-forms"] });
            router.push(href(`/settings/web-forms/${f.id}`));
        },
        onError: (e) => toast.error(errorMessage(e)),
    });
    if (!canManage(can)) return <NoAccess what="website forms" />;
    const newButton = <Button variant="blue" disabled={create.isPending} onClick={() => create.mutate()}><Plus /> {create.isPending ? "Creating…" : "New form"}</Button>;
    return (
        <>
            <PageHeader title="Website forms" description="A contact form for your website. Each response becomes a lead, assigned and timed like any other." actions={newButton} />
            {forms.isPending ? <ListSkeleton rows={3} /> : forms.isError ? <QueryError error={forms.error} retry={() => forms.refetch()} /> : forms.data.items.length === 0 ? (
                <EmptyState icon={FileText} title="No forms yet" description="Start from our enquiry form: name, phone, email and message. Share the link or paste it into your website." action={newButton} />
            ) : (
                <ul className="grid gap-4 md:grid-cols-2">
                    {forms.data.items.map((f) => (
                        <li key={f.id}>
                            <Link href={href(`/settings/web-forms/${f.id}`)} className="flex h-full items-start gap-4 rounded-2xl border border-border bg-card p-6 transition-colors hover:border-brand/50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand">
                                <span className="flex size-12 shrink-0 items-center justify-center rounded-2xl bg-brand/15 text-brand" aria-hidden="true"><FileText className="size-6" /></span>
                                <div className="min-w-0 flex-1">
                                    <div className="flex flex-wrap items-center gap-2">
                                        <h2 className="truncate font-semibold">{f.name}</h2>
                                        {f.active ? <Badge tone="success">Live</Badge> : <Badge>Closed</Badge>}
                                    </div>
                                    <p className="mt-1 text-sm text-muted-foreground">{f.submissions_count} {f.submissions_count === 1 ? "response" : "responses"} · {f.fields.length} fields · edited {relativeTime(f.updated_at)}</p>
                                </div>
                            </Link>
                        </li>
                    ))}
                </ul>
            )}
        </>
    );
}

export function WebFormEditor({ id }: { id: string }) {
    const { path, orgId, href, can } = useOrg();
    const form = useQuery({
        queryKey: ["org", orgId, "web-forms", id],
        queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/web-forms/{form_id}", { params: { path: { ...path, form_id: id } } })),
        enabled: canManage(can),
    });
    if (!canManage(can)) return <NoAccess what="website forms" />;
    if (form.isPending) return <ListSkeleton rows={5} />;
    if (form.isError) return <QueryError error={form.error} retry={() => form.refetch()} />;
    return (
        <>
            <PageHeader
                back={<Link href={href("/settings/web-forms")} className="mb-2 inline-flex items-center gap-1 text-sm text-muted-foreground hover:text-foreground"><ArrowLeft className="size-4" /> Website forms</Link>}
                title={form.data.name}
                description={form.data.active ? "Live: responses become leads." : "Closed: the link shows a closed message."}
                actions={<Button asChild variant="outline"><a href={form.data.hosted_url} target="_blank" rel="noopener noreferrer"><ExternalLink /> Open form</a></Button>}
            />
            <div className="grid gap-6 2xl:grid-cols-[minmax(0,1.4fr)_minmax(0,1fr)]">
                {/* Not keyed on version: a background refetch must not wipe unsaved edits. */}
                <Builder form={form.data} />
                <div className="space-y-6">
                    <Share form={form.data} />
                    <Submissions formId={form.data.id} />
                </div>
            </div>
        </>
    );
}

function Builder({ form }: { form: WebForm }) {
    const { path, orgId, href } = useOrg();
    const router = useRouter();
    const queryClient = useQueryClient();
    const [draft, setDraft] = useState({
        name: form.name, title: form.title, description: form.description, submit_label: form.submit_label, success_message: form.success_message,
        redirect_url: form.redirect_url ?? "", consent_text: form.consent_text ?? "", allowed_origins: form.allowed_origins.join("\n"), tags: form.tags.join(", "), active: form.active,
    });
    const [fields, setFields] = useState<FormField[]>(form.fields);
    const [error, setError] = useState<string>();
    const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
    // The version these edits started from; moves only when we save.
    const [baseVersion, setBaseVersion] = useState(form.version);
    const set = (patch: Partial<typeof draft>) => setDraft({ ...draft, ...patch });
    const setField = (i: number, patch: Partial<FormField>) => setFields(fields.map((f, j) => j === i ? { ...f, ...patch } : f));
    const move = (i: number, by: number) => {
        const next = [...fields];
        [next[i], next[i + by]] = [next[i + by], next[i]];
        setFields(next);
    };
    const save = useMutation({
        mutationFn: () => unwrap(api.PATCH("/v1/organizations/{organization_id}/web-forms/{form_id}", {
            params: { path: { ...path, form_id: form.id } },
            body: {
                expected_version: baseVersion, name: draft.name, title: draft.title, description: draft.description, submit_label: draft.submit_label,
                success_message: draft.success_message, redirect_url: draft.redirect_url || undefined, consent_text: draft.consent_text || undefined, active: draft.active,
                allowed_origins: draft.allowed_origins.split(/[\s,]+/).filter(Boolean), tags: draft.tags.split(",").map((t) => t.trim()).filter(Boolean),
                fields: fields.map((f) => ({ ...f, options: f.type === "select" ? f.options : undefined })),
            },
        })),
        onSuccess: (f) => {
            setBaseVersion(f.version);
            queryClient.setQueryData(["org", orgId, "web-forms", form.id], f);
            void queryClient.invalidateQueries({ queryKey: ["org", orgId, "web-forms"], exact: true });
            setError(undefined);
            setFieldErrors({});
            toast.success("Form saved.");
        },
        onError: (e) => {
            setFieldErrors({});
            if (e instanceof ApiError && e.code === "VERSION_CONFLICT") {
                setError("Someone else saved this form while you were editing. Copy anything you need, then reload the page to see their version.");
                return;
            }
            // Errors for inputs on this page go under them; the rest in the banner.
            const mine = ["redirect_url", "allowed_origins", "name", "title", "consent_text", "tags"];
            const placed = e instanceof ApiError ? e.fieldErrors.filter((f) => mine.includes(f.field)) : [];
            setFieldErrors(Object.fromEntries(placed.map((f) => [f.field, f.message])));
            const rest = e instanceof ApiError ? e.fieldErrors.filter((f) => !mine.includes(f.field)) : [];
            setError(rest[0]?.message ?? (placed.length ? undefined : errorMessage(e)));
        },
    });
    const remove = async () => {
        try {
            await unwrap(api.DELETE("/v1/organizations/{organization_id}/web-forms/{form_id}", { params: { path: { ...path, form_id: form.id } } }));
            await queryClient.invalidateQueries({ queryKey: ["org", orgId, "web-forms"] });
            router.push(href("/settings/web-forms"));
        } catch (e) { toast.error(errorMessage(e)); }
    };
    const addField = () => {
        let n = fields.length + 1;
        while (fields.some((f) => f.key === `question_${n}`)) n++;
        setFields([...fields, { key: `question_${n}`, label: "New question", type: "text", required: false }]);
    };

    return (
        <form className="space-y-6" onSubmit={(e) => { e.preventDefault(); save.mutate(); }} noValidate>
            <FormError message={error} />
            <Card>
                <CardHeader className="px-6 py-4" title="What visitors see" />
                <div className="grid gap-4 p-6 sm:grid-cols-2">
                    <Field label="Internal name" required error={fieldErrors.name}>{(p) => <Input {...p} value={draft.name} maxLength={100} onChange={(e) => set({ name: e.target.value })} />}</Field>
                    <Field label="Heading">{(p) => <Input {...p} value={draft.title} maxLength={200} onChange={(e) => set({ title: e.target.value })} />}</Field>
                    <Field label="Introduction" className="sm:col-span-2">{(p) => <Textarea {...p} value={draft.description} maxLength={1000} onChange={(e) => set({ description: e.target.value })} />}</Field>
                    <Field label="Button text">{(p) => <Input {...p} value={draft.submit_label} maxLength={40} onChange={(e) => set({ submit_label: e.target.value })} />}</Field>
                    <Field label="Thank-you message">{(p) => <Input {...p} value={draft.success_message} maxLength={500} onChange={(e) => set({ success_message: e.target.value })} />}</Field>
                </div>
            </Card>

            <Card>
                <CardHeader className="px-6 py-4" title="Questions" action={<Button type="button" size="sm" variant="outline" onClick={addField}><Plus /> Add question</Button>} />
                <ol className="divide-y divide-border">
                    {fields.map((f, i) => (
                        <li key={i} className="space-y-3 px-6 py-5">
                            <div className="grid gap-3 sm:grid-cols-2">
                                <Field label="Question" className="sm:col-span-2">{(p) => <Input {...p} value={f.label} maxLength={100} onChange={(e) => setField(i, { label: e.target.value })} />}</Field>
                                <Field label="Type">{(p) => (
                                    <Select {...p} value={f.type} onChange={(e) => setField(i, { type: e.target.value, maps_to: e.target.value === "email" ? "email" : e.target.value === "phone" ? "phone" : f.maps_to })}>
                                        {FIELD_TYPES.map((t) => <option key={t.value} value={t.value}>{t.label}</option>)}
                                    </Select>
                                )}</Field>
                                <Field label="Save answer as">{(p) => (
                                    <Select {...p} value={f.maps_to ?? ""} onChange={(e) => setField(i, { maps_to: e.target.value || undefined })}>
                                        <option value="">A note on the lead</option>
                                        {INTAKE_TARGETS.map((t) => <option key={t} value={t}>{targetLabel(t)}</option>)}
                                        <option value={`custom:${f.key}`}>Custom field “{f.key}”</option>
                                    </Select>
                                )}</Field>
                            </div>
                            {f.type === "select" && (
                                <Field label="Choices" hint="One per line.">{(p) => <Textarea {...p} value={(f.options ?? []).join("\n")} onChange={(e) => setField(i, { options: e.target.value.split("\n").map((o) => o.trim()).filter(Boolean) })} />}</Field>
                            )}
                            <div className="flex flex-wrap items-center gap-2">
                                <Checkbox label="Required" checked={f.required} onChange={(e) => setField(i, { required: e.target.checked })} />
                                <Input aria-label={`Key for ${f.label}`} className="ml-2 h-9 w-40 font-mono text-xs" value={f.key} maxLength={40}
                                    onChange={(e) => {
                                        const key = e.target.value.toLowerCase().replace(/[^a-z0-9_]/g, "_");
                                        // A custom-field mapping follows its question's key.
                                        setField(i, { key, maps_to: f.maps_to === `custom:${f.key}` ? `custom:${key}` : f.maps_to });
                                    }} />
                                <div className="ml-auto flex gap-1">
                                    <Button type="button" size="xs" variant="ghost" aria-label={`Move ${f.label} up`} disabled={i === 0} onClick={() => move(i, -1)}><ArrowUp /></Button>
                                    <Button type="button" size="xs" variant="ghost" aria-label={`Move ${f.label} down`} disabled={i === fields.length - 1} onClick={() => move(i, 1)}><ArrowDown /></Button>
                                    <Button type="button" size="xs" variant="ghost" aria-label={`Remove ${f.label}`} disabled={fields.length === 1} onClick={() => setFields(fields.filter((_, j) => j !== i))}><Trash2 /></Button>
                                </div>
                            </div>
                        </li>
                    ))}
                </ol>
            </Card>

            <Card>
                <CardHeader className="px-6 py-4" title="After sending and privacy" />
                <div className="grid gap-4 p-6 sm:grid-cols-2">
                    <Field label="Send visitors to (optional)" hint="An https:// page on one of your websites (listed below), instead of the thank-you message." error={fieldErrors.redirect_url}>{(p) => <Input {...p} type="url" placeholder="https://example.co.ke/thank-you" value={draft.redirect_url} onChange={(e) => set({ redirect_url: e.target.value })} />}</Field>
                    <Field label="Tags for new leads" hint="Separate with commas." error={fieldErrors.tags}>{(p) => <Input {...p} value={draft.tags} onChange={(e) => set({ tags: e.target.value })} />}</Field>
                    <Field label="Consent checkbox (optional)" hint="Visitors must tick it to send, e.g. agreeing to be contacted on WhatsApp." className="sm:col-span-2" error={fieldErrors.consent_text}>{(p) => <Textarea {...p} maxLength={500} value={draft.consent_text} onChange={(e) => set({ consent_text: e.target.value })} />}</Field>
                    <Field label="Your websites" hint="Needed for a thank-you page on your site, or if your developer posts to the form directly. One per line." className="sm:col-span-2" error={fieldErrors.allowed_origins}>{(p) => <Textarea {...p} placeholder="https://www.example.co.ke" value={draft.allowed_origins} onChange={(e) => set({ allowed_origins: e.target.value })} />}</Field>
                    <Checkbox label="Form is live and accepting responses" checked={draft.active} onChange={(e) => set({ active: e.target.checked })} className="sm:col-span-2" />
                </div>
            </Card>

            <div className="flex flex-wrap justify-between gap-2">
                <ConfirmButton title={`Delete “${form.name}”?`} description="The link and embedded copies stop working. Leads it created stay." confirmLabel="Delete form" onConfirm={remove}><Trash2 /> Delete form</ConfirmButton>
                <Button type="submit" variant="blue" className="h-11 px-6" disabled={save.isPending}>{save.isPending ? "Saving…" : "Save form"}</Button>
            </div>
        </form>
    );
}

function CopyBox({ label, value, copyLabel }: { label: string; value: string; copyLabel: string }) {
    const [copied, setCopied] = useState(false);
    return (
        <div className="space-y-2">
            <div className="flex items-center justify-between gap-2">
                <span className="text-sm font-medium">{label}</span>
                <Button type="button" size="sm" variant="ghost" aria-label={copyLabel} onClick={async () => {
                    try { await navigator.clipboard.writeText(value); setCopied(true); setTimeout(() => setCopied(false), 2000); } catch { toast.error("Copy failed. Select the text and copy it."); }
                }}><span aria-live="polite" className="inline-flex items-center gap-1.5">{copied ? <><Check aria-hidden="true" /> Copied</> : <><Copy aria-hidden="true" /> Copy</>}</span></Button>
            </div>
            <pre className="overflow-x-auto whitespace-pre-wrap break-all rounded-xl border border-border bg-muted/40 p-3 font-mono text-xs">{value}</pre>
        </div>
    );
}

function Share({ form }: { form: WebForm }) {
    const iframe = embedSnippet(form.hosted_url, form.title || form.name, form.public_key);
    return (
        <Card>
            <CardHeader className="px-6 py-4" title="Share and embed" />
            <div className="space-y-5 p-6">
                <CopyBox label="Link (WhatsApp status, Instagram bio, SMS)" value={form.hosted_url} copyLabel="Copy link" />
                <CopyBox label="Embed on your website" value={iframe} copyLabel="Copy embed code" />
                <p className="text-xs text-muted-foreground">UTM tags (utm_source, utm_campaign…) on the link, or on the page where the form is embedded, are saved with each lead, so you can see which campaign brought it in.</p>
            </div>
        </Card>
    );
}

function Submissions({ formId }: { formId: string }) {
    const { path, orgId, href } = useOrg();
    const subs = useQuery({
        queryKey: ["org", orgId, "web-forms", formId, "submissions"],
        queryFn: () => unwrapList(api.GET("/v1/organizations/{organization_id}/web-forms/{form_id}/submissions", { params: { path: { ...path, form_id: formId }, query: { limit: 20 } } })),
    });
    return (
        <Card>
            <CardHeader className="px-6 py-4" title="Latest responses" />
            {subs.isPending ? <div className="p-6"><ListSkeleton rows={3} /></div> : subs.isError ? <div className="p-6"><QueryError error={subs.error} retry={() => subs.refetch()} /></div> : subs.data.items.length === 0 ? (
                <p className="px-6 py-8 text-center text-sm text-muted-foreground">No responses yet. Open the form and send a test.</p>
            ) : (
                <Table label="Latest responses">
                    <THead><tr><TH>Lead</TH><TH>Received</TH></tr></THead>
                    <TBody>
                        {subs.data.items.map((s) => (
                            <TR key={s.id}>
                                <TD className="max-w-56 truncate">{s.lead_id ? <Link className="hover:underline" href={href(`/leads/${s.lead_id}`)}>{s.contact_name ?? s.lead_title}</Link> : <span className="text-muted-foreground">Not linked</span>}</TD>
                                <TD className="whitespace-nowrap text-muted-foreground">{relativeTime(s.created_at)}</TD>
                            </TR>
                        ))}
                    </TBody>
                </Table>
            )}
        </Card>
    );
}
