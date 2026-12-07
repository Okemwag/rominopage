"use client";

import { EnumSelect, OwnerSelect } from "@/components/crm/pickers";
import { RelatedLeads, RelatedTasks } from "@/components/crm/related";
import { Timeline } from "@/components/crm/timeline";
import { applyApiError, Field } from "@/components/forms/field";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardHeader } from "@/components/ui/card";
import { Dialog, DialogContent, DialogTrigger } from "@/components/ui/dialog";
import { Input, Select } from "@/components/ui/input";
import { ConfirmButton } from "@/components/workspace/confirm";
import { useOrg } from "@/components/workspace/org-context";
import { ListSkeleton, PageHeader, QueryError } from "@/components/workspace/states";
import { StatusBadge } from "@/components/workspace/status";
import { LIFECYCLES } from "@/constants/crm";
import { api, unwrap, type Schemas } from "@/lib/api/client";
import { errorMessage } from "@/lib/api/errors";
import { useMembers } from "@/lib/api/hooks";
import { formatDate, humanize } from "@/lib/format";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, BadgeCheck, Download, Mail, MessageCircle, Phone, Plus, Trash2, X } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { useForm } from "react-hook-form";
import { toast } from "sonner";

type Contact = Schemas["Contact"];

export function ContactDetail({ id }: { id: string }) {
    const { path, orgId, href, can } = useOrg();
    const router = useRouter();
    const queryClient = useQueryClient();
    const key = ["org", orgId, "contacts", "detail", id];
    const contact = useQuery({ queryKey: key, queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/contacts/{contact_id}", { params: { path: { ...path, contact_id: id } } })) });
    const refresh = () => queryClient.invalidateQueries({ queryKey: ["org", orgId, "contacts"] });
    const members = useMembers();

    if (contact.isPending) return <ListSkeleton rows={4} />;
    if (contact.isError) return <QueryError error={contact.error} retry={() => contact.refetch()} />;
    const c = contact.data;
    const owner = members.data?.find((m) => m.id === c.owner_membership_id);
    const cid = { ...path, contact_id: id };

    return (
        <>
            <PageHeader
                back={<Link href={href("/contacts")} className="mb-2 inline-flex items-center gap-1 text-sm text-muted-foreground hover:text-foreground"><ArrowLeft className="size-4" /> Contacts</Link>}
                title={c.display_name}
                description={<span className="inline-flex flex-wrap items-center gap-2"><StatusBadge value={c.lifecycle_status} />{c.job_title}{c.company_name && <> at {c.company_id ? <Link className="underline underline-offset-4" href={href(`/companies/${c.company_id}`)}>{c.company_name}</Link> : c.company_name}</>}</span>}
                actions={
                    <>
                        {c.primary_phone && <Button asChild variant="outline" size="sm"><a href={`tel:${c.primary_phone}`}><Phone /> Call</a></Button>}
                        {c.primary_phone && <Button asChild variant="outline" size="sm"><a href={`https://wa.me/${c.primary_phone.replace("+", "")}`} target="_blank" rel="noreferrer"><MessageCircle /> WhatsApp</a></Button>}
                        {can("lead.create") && <Button asChild variant="blue" size="sm"><Link href={href(`/leads?new=1&contact_id=${c.id}`)}><Plus /> New lead</Link></Button>}
                        {can("contact.update") && <EditContact contact={c} onSaved={refresh} />}
                    </>
                }
            />
            <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_minmax(0,1.3fr)]">
                <div className="space-y-6">
                    <Card>
                        <CardHeader title="Details" />
                        <dl className="grid grid-cols-[8rem_1fr] gap-x-3 gap-y-2 p-4 text-sm">
                            <dt className="text-muted-foreground">Owner</dt><dd>{owner?.full_name ?? (c.owner_membership_id ? "—" : "Unassigned")}</dd>
                            <dt className="text-muted-foreground">Source</dt><dd>{humanize(c.source_type)}</dd>
                            <dt className="text-muted-foreground">City</dt><dd>{c.city ?? "—"}</dd>
                            <dt className="text-muted-foreground">Address</dt><dd className="break-words">{c.address ?? "—"}</dd>
                            <dt className="text-muted-foreground">Added</dt><dd>{formatDate(c.created_at)}</dd>
                            {Object.entries(c.custom_fields ?? {}).map(([k, v]) => (
                                <div key={k} className="contents"><dt className="text-muted-foreground">{humanize(k)}</dt><dd className="break-words">{String(v)}</dd></div>
                            ))}
                        </dl>
                    </Card>
                    <Identities contact={c} onChange={refresh} />
                    <Tags contact={c} onChange={refresh} />
                    <Duplicates contactId={c.id} onMerged={refresh} />
                    <RelatedLeads query={{ contact_id: c.id }} />
                    <RelatedTasks query={{ contact_id: c.id }} />
                    <Consents contactId={c.id} />
                    <Card>
                        <CardHeader title="Privacy" />
                        <div className="flex flex-wrap gap-2 p-4">
                            {can("data.export") && (
                                <Button variant="outline" size="sm" onClick={async () => {
                                    try {
                                        const data = await unwrap(api.GET("/v1/organizations/{organization_id}/contacts/{contact_id}/data-export", { params: { path: cid } }));
                                        const url = URL.createObjectURL(new Blob([JSON.stringify(data, null, 2)], { type: "application/json" }));
                                        Object.assign(document.createElement("a"), { href: url, download: `contact-${c.id}.json` }).click();
                                        URL.revokeObjectURL(url);
                                    } catch (e) { toast.error(errorMessage(e)); }
                                }}><Download /> Export data</Button>
                            )}
                            {can("contact.delete") && (
                                <ConfirmButton title={`Delete ${c.display_name}?`} description="The contact moves to deleted records and can be restored. Their leads and deals stay." confirmLabel="Delete contact"
                                    onConfirm={async () => {
                                        try {
                                            await unwrap(api.DELETE("/v1/organizations/{organization_id}/contacts/{contact_id}", { params: { path: cid } }));
                                            await refresh();
                                            router.push(href("/contacts"));
                                        } catch (e) { toast.error(errorMessage(e)); }
                                    }}><Trash2 /> Delete</ConfirmButton>
                            )}
                            {can("data.export") && can("contact.delete") && (
                                <ConfirmButton title={`Erase ${c.display_name}'s personal data?`} description="Names, phone numbers, emails and notes are permanently removed to honour a deletion request. Sales records keep anonymous totals. This can't be undone." confirmLabel="Erase permanently"
                                    onConfirm={async () => {
                                        try {
                                            await unwrap(api.POST("/v1/organizations/{organization_id}/contacts/{contact_id}/erase", { params: { path: cid } }));
                                            toast.success("Personal data erased.");
                                            await refresh();
                                            router.push(href("/contacts"));
                                        } catch (e) { toast.error(errorMessage(e)); }
                                    }}>Erase personal data</ConfirmButton>
                            )}
                        </div>
                    </Card>
                </div>
                <Timeline entityType="contact" entityId={c.id} />
            </div>
        </>
    );
}

function EditContact({ contact: c, onSaved }: { contact: Contact; onSaved: () => void }) {
    const { path } = useOrg();
    const [open, setOpen] = useState(false);
    const companies = useQuery({
        queryKey: ["org", path.organization_id, "companies", "picker"],
        queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/companies", { params: { path, query: { limit: 100 } } })),
        enabled: open,
    });
    const form = useForm({
        values: {
            first_name: c.first_name ?? "", last_name: c.last_name ?? "", job_title: c.job_title ?? "", city: c.city ?? "", address: c.address ?? "",
            lifecycle_status: c.lifecycle_status, owner_membership_id: c.owner_membership_id ?? "", company_id: c.company_id ?? "",
        },
    });
    const save = form.handleSubmit(async (v) => {
        try {
            await unwrap(api.PATCH("/v1/organizations/{organization_id}/contacts/{contact_id}", {
                params: { path: { ...path, contact_id: c.id } },
                body: {
                    expected_version: c.version, first_name: v.first_name, last_name: v.last_name, job_title: v.job_title, city: v.city, address: v.address,
                    lifecycle_status: v.lifecycle_status, owner_membership_id: v.owner_membership_id || undefined,
                    company_id: v.company_id || undefined, clear_company: !v.company_id && Boolean(c.company_id),
                },
            }));
            setOpen(false);
            onSaved();
        } catch (e) {
            applyApiError(e, form.setError, ["first_name", "last_name", "job_title", "city", "address", "lifecycle_status", "owner_membership_id", "company_id"]);
        }
    });
    const err = form.formState.errors;
    return (
        <Dialog open={open} onOpenChange={setOpen}>
            <DialogTrigger asChild><Button variant="outline" size="sm">Edit</Button></DialogTrigger>
            <DialogContent title="Edit contact" wide>
                <form onSubmit={save} noValidate className="grid gap-4 sm:grid-cols-2">
                    <Field label="First name" error={err.first_name?.message}>{(p) => <Input {...p} {...form.register("first_name")} />}</Field>
                    <Field label="Last name" error={err.last_name?.message}>{(p) => <Input {...p} {...form.register("last_name")} />}</Field>
                    <Field label="Job title" error={err.job_title?.message}>{(p) => <Input {...p} {...form.register("job_title")} />}</Field>
                    <Field label="Company" error={err.company_id?.message}>
                        {(p) => <Select {...p} {...form.register("company_id")}><option value="">No company</option>{companies.data?.map((co) => <option key={co.id} value={co.id}>{co.name}</option>)}</Select>}
                    </Field>
                    <Field label="City" error={err.city?.message}>{(p) => <Input {...p} {...form.register("city")} />}</Field>
                    <Field label="Address" error={err.address?.message}>{(p) => <Input {...p} {...form.register("address")} />}</Field>
                    <Field label="Lifecycle" error={err.lifecycle_status?.message}>{(p) => <EnumSelect {...p} values={LIFECYCLES} {...form.register("lifecycle_status")} />}</Field>
                    <Field label="Owner" error={err.owner_membership_id?.message}>{(p) => <OwnerSelect {...p} {...form.register("owner_membership_id")} />}</Field>
                    <div className="flex justify-end gap-2 sm:col-span-2">
                        <Button type="button" variant="outline" onClick={() => setOpen(false)}>Cancel</Button>
                        <Button type="submit" variant="blue" disabled={form.formState.isSubmitting}>Save</Button>
                    </div>
                </form>
            </DialogContent>
        </Dialog>
    );
}

const IDENTITY_ICONS: Record<string, typeof Phone> = { phone: Phone, email: Mail, whatsapp: MessageCircle };

function Identities({ contact: c, onChange }: { contact: Contact; onChange: () => void }) {
    const { path, can } = useOrg();
    const [adding, setAdding] = useState(false);
    const [type, setType] = useState("phone");
    const [value, setValue] = useState("");
    const [verifying, setVerifying] = useState<string | null>(null);
    const [code, setCode] = useState("");
    const cid = { ...path, contact_id: c.id };
    const run = async (fn: () => Promise<unknown>, ok?: string) => {
        try {
            await fn();
            if (ok) toast.success(ok);
            onChange();
            return true;
        } catch (e) {
            toast.error(errorMessage(e));
            return false;
        }
    };
    return (
        <Card>
            <CardHeader title="Phone numbers and emails" action={can("contact.update") && !adding && <Button variant="ghost" size="xs" onClick={() => setAdding(true)}><Plus /> Add</Button>} />
            <ul className="divide-y divide-border">
                {(c.identities ?? []).map((i) => {
                    const Icon = IDENTITY_ICONS[i.type] ?? Phone;
                    return (
                        <li key={i.id} className="px-4 py-3 text-sm">
                            <div className="flex items-center gap-2">
                                <Icon className="size-4 shrink-0 text-muted-foreground" aria-label={humanize(i.type)} />
                                <span className="min-w-0 flex-1 truncate tabular-nums">{i.display_value || i.value}</span>
                                {i.is_primary && <Badge>Primary</Badge>}
                                {i.verified_at ? <Badge tone="success"><BadgeCheck className="size-3" aria-hidden="true" /> Verified</Badge> : i.type === "email" && can("contact.update") && (
                                    <Button variant="ghost" size="xs" onClick={() => run(async () => {
                                        await unwrap(api.POST("/v1/organizations/{organization_id}/contacts/{contact_id}/identities/{identity_id}/verification", { params: { path: { ...cid, identity_id: i.id } } }));
                                        setVerifying(i.id);
                                        setCode("");
                                    }, `We emailed a 6-digit code to ${i.value}.`)}>Verify</Button>
                                )}
                                {can("contact.update") && (
                                    <Button variant="ghost" size="icon" aria-label={`Remove ${i.value}`} onClick={() => run(() => unwrap(api.DELETE("/v1/organizations/{organization_id}/contacts/{contact_id}/identities/{identity_id}", { params: { path: { ...cid, identity_id: i.id } } })))}><X /></Button>
                                )}
                            </div>
                            {verifying === i.id && (
                                <form className="mt-2 flex gap-2" onSubmit={async (e) => {
                                    e.preventDefault();
                                    if (await run(() => unwrap(api.POST("/v1/organizations/{organization_id}/contacts/{contact_id}/identities/{identity_id}/verification/confirm", { params: { path: { ...cid, identity_id: i.id } }, body: { code: code.trim() } })), "Email verified.")) setVerifying(null);
                                }}>
                                    <Input aria-label="Verification code from the contact" placeholder="6-digit code the contact received" inputMode="numeric" maxLength={6} value={code} onChange={(e) => setCode(e.target.value)} className="h-9" />
                                    <Button type="submit" size="sm" variant="blue" disabled={code.trim().length !== 6}>Confirm</Button>
                                </form>
                            )}
                        </li>
                    );
                })}
                {(c.identities ?? []).length === 0 && <li className="px-4 py-3 text-sm text-muted-foreground">No phone numbers or emails yet.</li>}
            </ul>
            {adding && (
                <form className="flex flex-wrap gap-2 border-t border-border p-4" onSubmit={async (e) => {
                    e.preventDefault();
                    if (await run(() => unwrap(api.POST("/v1/organizations/{organization_id}/contacts/{contact_id}/identities", { params: { path: cid }, body: { type, value: value.trim() } })))) {
                        setAdding(false);
                        setValue("");
                    }
                }}>
                    <Select aria-label="Type" value={type} onChange={(e) => setType(e.target.value)} className="w-32"><option value="phone">Phone</option><option value="whatsapp">WhatsApp</option><option value="email">Email</option></Select>
                    <Input aria-label="Value" value={value} onChange={(e) => setValue(e.target.value)} className="min-w-40 flex-1" type={type === "email" ? "email" : "tel"} />
                    <Button type="submit" size="sm" variant="blue" disabled={!value.trim()}>Add</Button>
                    <Button type="button" size="sm" variant="ghost" onClick={() => setAdding(false)}>Cancel</Button>
                </form>
            )}
        </Card>
    );
}

function Tags({ contact: c, onChange }: { contact: Contact; onChange: () => void }) {
    const { path, can } = useOrg();
    const [name, setName] = useState("");
    const cid = { ...path, contact_id: c.id };
    const editable = can("contact.update");
    return (
        <Card>
            <CardHeader title="Tags" />
            <div className="flex flex-wrap items-center gap-2 p-4">
                {(c.tags ?? []).map((t) => (
                    <Badge key={t.id} tone="brand">
                        {t.name}
                        {editable && (
                            <button type="button" aria-label={`Remove tag ${t.name}`} className="ml-0.5 rounded-full hover:text-foreground" onClick={async () => {
                                try { await unwrap(api.DELETE("/v1/organizations/{organization_id}/contacts/{contact_id}/tags/{tag_id}", { params: { path: { ...cid, tag_id: t.id } } })); onChange(); } catch (e) { toast.error(errorMessage(e)); }
                            }}><X className="size-3" /></button>
                        )}
                    </Badge>
                ))}
                {(c.tags ?? []).length === 0 && !editable && <span className="text-sm text-muted-foreground">No tags.</span>}
                {editable && (
                    <form className="flex gap-1" onSubmit={async (e) => {
                        e.preventDefault();
                        if (!name.trim()) return;
                        try { await unwrap(api.POST("/v1/organizations/{organization_id}/contacts/{contact_id}/tags", { params: { path: cid }, body: { name: name.trim() } })); setName(""); onChange(); } catch (err) { toast.error(errorMessage(err)); }
                    }}>
                        <Input aria-label="New tag" placeholder="Add tag" value={name} onChange={(e) => setName(e.target.value)} maxLength={50} className="h-8 w-32" />
                    </form>
                )}
            </div>
        </Card>
    );
}

function Duplicates({ contactId, onMerged }: { contactId: string; onMerged: () => void }) {
    const { path, orgId, href, can } = useOrg();
    const dups = useQuery({
        queryKey: ["org", orgId, "contacts", "duplicates", contactId],
        queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/contacts/{contact_id}/duplicates", { params: { path: { ...path, contact_id: contactId } } })),
    });
    const unique = [...new Map((dups.data ?? []).map((d) => [d.contact_id, d])).values()];
    if (unique.length === 0) return null;
    return (
        <Card className="border-warning/40">
            <CardHeader title="Possible duplicates" />
            <ul className="divide-y divide-border">
                {unique.map((d) => (
                    <li key={d.contact_id} className="flex items-center gap-2 px-4 py-3 text-sm">
                        <Link className="min-w-0 flex-1 truncate underline-offset-4 hover:underline" href={href(`/contacts/${d.contact_id}`)}>{d.display_name}</Link>
                        <span className="hidden text-muted-foreground sm:inline">shares {d.value}</span>
                        {can("contact.merge") && (
                            <ConfirmButton title={`Merge ${d.display_name} into this contact?`} description="Their phone numbers, emails, tags, leads, deals, tasks, notes and consent move here, and the duplicate is removed. The merge is recorded in history." confirmLabel="Merge" destructive={false}
                                onConfirm={async () => {
                                    try {
                                        await unwrap(api.POST("/v1/organizations/{organization_id}/contacts/merge", { params: { path }, body: { surviving_contact_id: contactId, merged_contact_id: d.contact_id } }));
                                        toast.success("Contacts merged.");
                                        onMerged();
                                    } catch (e) { toast.error(errorMessage(e)); }
                                }}>Merge here</ConfirmButton>
                        )}
                    </li>
                ))}
            </ul>
        </Card>
    );
}

function Consents({ contactId }: { contactId: string }) {
    const { path, orgId, can } = useOrg();
    const queryClient = useQueryClient();
    const key = ["org", orgId, "contacts", "consents", contactId];
    const cid = { ...path, contact_id: contactId };
    const consents = useQuery({ queryKey: key, queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/contacts/{contact_id}/consents", { params: { path: cid } })) });
    const [channel, setChannel] = useState<"whatsapp" | "sms" | "email" | "phone">("whatsapp");
    const [purpose, setPurpose] = useState<"marketing" | "service" | "transactional">("marketing");
    const record = useMutation({
        mutationFn: (status: "granted" | "withdrawn") => unwrap(api.POST("/v1/organizations/{organization_id}/contacts/{contact_id}/consents", { params: { path: cid }, body: { channel, purpose, status, lawful_basis: "consent", source: "manual" } })),
        onSuccess: () => queryClient.invalidateQueries({ queryKey: key }),
        onError: (e) => toast.error(errorMessage(e)),
    });
    return (
        <Card>
            <CardHeader title="Consent" />
            <div className="p-4 text-sm">
                {consents.data && consents.data.length > 0 ? (
                    <ul className="mb-3 space-y-1">
                        {consents.data.map((x) => (
                            <li key={x.id} className="flex flex-wrap items-center gap-2">
                                <Badge tone={x.status === "granted" ? "success" : "danger"}>{humanize(x.status)}</Badge>
                                {humanize(x.channel)} · {humanize(x.purpose)} <span className="text-muted-foreground">{formatDate(x.captured_at)}</span>
                            </li>
                        ))}
                    </ul>
                ) : (
                    <p className="mb-3 text-muted-foreground">No consent recorded. Marketing messages need recorded consent.</p>
                )}
                {can("contact.update") && (
                    <div className="flex flex-wrap gap-2">
                        <Select aria-label="Channel" className="h-9 w-auto" value={channel} onChange={(e) => setChannel(e.target.value as typeof channel)}><option value="whatsapp">WhatsApp</option><option value="sms">SMS</option><option value="email">Email</option><option value="phone">Phone</option></Select>
                        <Select aria-label="Purpose" className="h-9 w-auto" value={purpose} onChange={(e) => setPurpose(e.target.value as typeof purpose)}><option value="marketing">Marketing</option><option value="service">Service</option><option value="transactional">Transactional</option></Select>
                        <Button size="sm" variant="outline" disabled={record.isPending} onClick={() => record.mutate("granted")}>Record opt-in</Button>
                        <Button size="sm" variant="outline" disabled={record.isPending} onClick={() => record.mutate("withdrawn")}>Record opt-out</Button>
                    </div>
                )}
            </div>
        </Card>
    );
}
