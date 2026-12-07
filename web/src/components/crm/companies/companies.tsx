"use client";

import { OwnerSelect, SearchInput } from "@/components/crm/pickers";
import { RelatedDeals } from "@/components/crm/related";
import { Timeline } from "@/components/crm/timeline";
import { applyApiError, Field } from "@/components/forms/field";
import { Button } from "@/components/ui/button";
import { Card, CardHeader } from "@/components/ui/card";
import { Dialog, DialogContent, DialogTrigger } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Table, TBody, TD, TH, THead, TR } from "@/components/ui/table";
import { ConfirmButton } from "@/components/workspace/confirm";
import { useOrg } from "@/components/workspace/org-context";
import { EmptyState, ListSkeleton, LoadMore, PageHeader, QueryError } from "@/components/workspace/states";
import { api, idempotencyKey, shouldRotateKey, unwrap, unwrapList, type Schemas } from "@/lib/api/client";
import { errorMessage } from "@/lib/api/errors";
import { usePagedList } from "@/lib/api/hooks";
import { formatDate } from "@/lib/format";
import { useFilters } from "@/lib/use-filters";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, Building2, Plus } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { useForm } from "react-hook-form";
import { toast } from "sonner";

export function CompaniesList() {
    const { path, href, can } = useOrg();
    const filters = useFilters(["q"] as const);
    const list = usePagedList(["companies", filters.query], (cursor) =>
        unwrapList(api.GET("/v1/organizations/{organization_id}/companies", { params: { path, query: { ...filters.query, cursor, limit: 50 } } })),
    );
    return (
        <>
            <PageHeader title="Companies" description="Businesses you sell to and the people who decide." actions={can("contact.create") && <CompanyDialog />} />
            <div className="mb-4"><SearchInput label="Search companies" value={filters.values.q} onChange={(q) => filters.set({ q })} /></div>
            {list.isPending ? <ListSkeleton /> : list.isError ? <QueryError error={list.error} retry={() => list.refetch()} /> : list.items.length === 0 ? (
                <EmptyState icon={Building2} title={filters.values.q ? "No companies match" : "No companies yet"} description="Add a company, then link its people from their contact page." action={!filters.values.q && can("contact.create") ? <CompanyDialog /> : undefined} />
            ) : (
                <>
                    <Table label="Companies">
                        <THead><tr><TH>Name</TH><TH className="hidden sm:table-cell">Industry</TH><TH className="hidden md:table-cell">City</TH><TH>Contacts</TH><TH className="hidden md:table-cell">Added</TH></tr></THead>
                        <TBody>
                            {list.items.map((c) => (
                                <TR key={c.id}>
                                    <TD className="max-w-64 truncate font-medium"><Link className="hover:underline" href={href(`/companies/${c.id}`)}>{c.name}</Link></TD>
                                    <TD className="hidden sm:table-cell">{c.industry ?? "—"}</TD>
                                    <TD className="hidden md:table-cell">{c.city ?? "—"}</TD>
                                    <TD className="tabular-nums">{c.contact_count}</TD>
                                    <TD className="hidden text-muted-foreground md:table-cell">{formatDate(c.created_at)}</TD>
                                </TR>
                            ))}
                        </TBody>
                    </Table>
                    <LoadMore hasMore={Boolean(list.hasNextPage)} loading={list.isFetchingNextPage} onClick={() => list.fetchNextPage()} />
                </>
            )}
        </>
    );
}

const FIELDS = ["name", "industry", "website", "phone", "email", "city", "address", "registration_number", "owner_membership_id"] as const;

function CompanyDialog({ company }: { company?: Schemas["Company"] }) {
    const { path, orgId, href, org } = useOrg();
    const router = useRouter();
    const queryClient = useQueryClient();
    const [open, setOpen] = useState(false);
    const [idemKey, setIdemKey] = useState(() => idempotencyKey());
    const form = useForm({
        values: {
            name: company?.name ?? "", industry: company?.industry ?? "", website: company?.website ?? "", phone: company?.phone ?? "", email: company?.email ?? "",
            city: company?.city ?? "", address: company?.address ?? "", registration_number: company?.registration_number ?? "",
            owner_membership_id: company ? company.owner_membership_id ?? "" : org.membership_id,
        },
    });
    const err = form.formState.errors;
    const save = form.handleSubmit(async (v) => {
        const body = { ...Object.fromEntries(Object.entries(v).filter(([, x]) => x !== "")), name: v.name.trim() } as Schemas["CompanyInput"];
        try {
            if (company) {
                await unwrap(api.PATCH("/v1/organizations/{organization_id}/companies/{company_id}", { params: { path: { ...path, company_id: company.id } }, body: { ...body, expected_version: company.version } }));
            } else {
                const created = await unwrap(api.POST("/v1/organizations/{organization_id}/companies", { params: { path }, body, headers: { "Idempotency-Key": idemKey } }));
                router.push(href(`/companies/${created.id}`));
            }
            await queryClient.invalidateQueries({ queryKey: ["org", orgId, "companies"] });
            setOpen(false);
        } catch (e) {
            if (shouldRotateKey(e)) setIdemKey(idempotencyKey());
            applyApiError(e, form.setError, FIELDS);
        }
    });
    return (
        <Dialog open={open} onOpenChange={setOpen}>
            <DialogTrigger asChild>{company ? <Button variant="outline" size="sm">Edit</Button> : <Button variant="blue"><Plus /> New company</Button>}</DialogTrigger>
            <DialogContent title={company ? "Edit company" : "New company"} wide>
                <form onSubmit={save} noValidate className="grid gap-4 sm:grid-cols-2">
                    <Field label="Name" required error={err.name?.message} className="sm:col-span-2">{(p) => <Input {...p} {...form.register("name", { required: "Enter the company name." })} />}</Field>
                    <Field label="Industry" error={err.industry?.message}>{(p) => <Input {...p} {...form.register("industry")} />}</Field>
                    <Field label="Website" error={err.website?.message}>{(p) => <Input {...p} type="url" placeholder="https://" {...form.register("website")} />}</Field>
                    <Field label="Phone" error={err.phone?.message}>{(p) => <Input {...p} type="tel" {...form.register("phone")} />}</Field>
                    <Field label="Email" error={err.email?.message}>{(p) => <Input {...p} type="email" {...form.register("email")} />}</Field>
                    <Field label="City" error={err.city?.message}>{(p) => <Input {...p} {...form.register("city")} />}</Field>
                    <Field label="KRA PIN or registration no." error={err.registration_number?.message}>{(p) => <Input {...p} {...form.register("registration_number")} />}</Field>
                    <Field label="Address" error={err.address?.message}>{(p) => <Input {...p} {...form.register("address")} />}</Field>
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

export function CompanyDetail({ id }: { id: string }) {
    const { path, orgId, href, can } = useOrg();
    const router = useRouter();
    const queryClient = useQueryClient();
    const company = useQuery({ queryKey: ["org", orgId, "companies", "detail", id], queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/companies/{company_id}", { params: { path: { ...path, company_id: id } } })) });
    const people = useQuery({ queryKey: ["org", orgId, "contacts", "company", id], queryFn: () => unwrapList(api.GET("/v1/organizations/{organization_id}/contacts", { params: { path, query: { company_id: id, limit: 50 } } })) });
    if (company.isPending) return <ListSkeleton rows={4} />;
    if (company.isError) return <QueryError error={company.error} retry={() => company.refetch()} />;
    const c = company.data;
    return (
        <>
            <PageHeader
                back={<Link href={href("/companies")} className="mb-2 inline-flex items-center gap-1 text-sm text-muted-foreground hover:text-foreground"><ArrowLeft className="size-4" /> Companies</Link>}
                title={c.name}
                description={[c.industry, c.city].filter(Boolean).join(" · ") || undefined}
                actions={<>
                    {can("contact.update") && <CompanyDialog company={c} />}
                    {can("contact.delete") && (
                        <ConfirmButton title={`Delete ${c.name}?`} description="The company moves to deleted records. Its contacts and deals stay." confirmLabel="Delete company"
                            onConfirm={async () => {
                                try {
                                    await unwrap(api.DELETE("/v1/organizations/{organization_id}/companies/{company_id}", { params: { path: { ...path, company_id: id } } }));
                                    await queryClient.invalidateQueries({ queryKey: ["org", orgId, "companies"] });
                                    router.push(href("/companies"));
                                } catch (e) { toast.error(errorMessage(e)); }
                            }}>Delete</ConfirmButton>
                    )}
                </>}
            />
            <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_minmax(0,1.3fr)]">
                <div className="space-y-6">
                    <Card>
                        <CardHeader title="Details" />
                        <dl className="grid grid-cols-[9rem_1fr] gap-x-3 gap-y-2 p-4 text-sm">
                            <dt className="text-muted-foreground">Website</dt><dd className="truncate">{c.website ? <a className="underline underline-offset-4" href={c.website} target="_blank" rel="noreferrer">{c.website}</a> : "—"}</dd>
                            <dt className="text-muted-foreground">Phone</dt><dd>{c.phone ?? "—"}</dd>
                            <dt className="text-muted-foreground">Email</dt><dd className="truncate">{c.email ?? "—"}</dd>
                            <dt className="text-muted-foreground">Registration</dt><dd>{c.registration_number ?? "—"}</dd>
                            <dt className="text-muted-foreground">Address</dt><dd>{c.address ?? "—"}</dd>
                        </dl>
                    </Card>
                    <Card>
                        <CardHeader title={`People (${c.contact_count})`} />
                        <ul className="divide-y divide-border">
                            {(people.data?.items ?? []).map((p) => (
                                <li key={p.id} className="flex gap-2 px-4 py-3 text-sm">
                                    <Link className="min-w-0 flex-1 truncate hover:underline" href={href(`/contacts/${p.id}`)}>{p.display_name}</Link>
                                    <span className="text-muted-foreground">{p.job_title}</span>
                                </li>
                            ))}
                            {people.data?.items.length === 0 && <li className="px-4 py-3 text-sm text-muted-foreground">No contacts linked. Set the company on a contact&apos;s page.</li>}
                        </ul>
                    </Card>
                    <RelatedDeals query={{ company_id: id }} />
                </div>
                <Timeline entityType="company" entityId={id} />
            </div>
        </>
    );
}
