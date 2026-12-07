"use client";

import { EnumSelect, OwnerSelect, SearchInput } from "@/components/crm/pickers";
import { ContactCreateDialog } from "@/components/crm/contacts/contact-create";
import { StatusBadge } from "@/components/workspace/status";
import { EmptyState, ListSkeleton, LoadMore, PageHeader, QueryError } from "@/components/workspace/states";
import { useOrg } from "@/components/workspace/org-context";
import { Table, TBody, TD, TH, THead, TR } from "@/components/ui/table";
import { LIFECYCLES } from "@/constants/crm";
import { api, unwrapList } from "@/lib/api/client";
import { usePagedList } from "@/lib/api/hooks";
import { relativeTime } from "@/lib/format";
import { useFilters } from "@/lib/use-filters";
import { Users } from "lucide-react";
import Link from "next/link";

const KEYS = ["q", "lifecycle_status", "owner_membership_id"] as const;

export function ContactsList() {
    const { path, href, can } = useOrg();
    const filters = useFilters(KEYS);
    const list = usePagedList(["contacts", filters.query], (cursor) =>
        unwrapList(api.GET("/v1/organizations/{organization_id}/contacts", { params: { path, query: { ...filters.query, cursor, limit: 50 } } })),
    );
    const filtered = Object.keys(filters.query).length > 0;

    return (
        <>
            <PageHeader title="Contacts" description="Everyone you sell to, with their phone numbers, emails and history." actions={can("contact.create") && <ContactCreateDialog />} />
            <div className="mb-4 flex flex-wrap gap-2">
                <SearchInput label="Search contacts" placeholder="Search name, phone or email" value={filters.values.q} onChange={(q) => filters.set({ q })} />
                <EnumSelect aria-label="Lifecycle" className="w-auto" values={LIFECYCLES} emptyLabel="Any lifecycle" value={filters.values.lifecycle_status} onChange={(e) => filters.set({ lifecycle_status: e.target.value })} />
                <OwnerSelect aria-label="Owner" className="w-auto" emptyLabel="Any owner" value={filters.values.owner_membership_id} onChange={(e) => filters.set({ owner_membership_id: e.target.value })} />
            </div>
            {list.isPending ? (
                <ListSkeleton />
            ) : list.isError ? (
                <QueryError error={list.error} retry={() => list.refetch()} />
            ) : list.items.length === 0 ? (
                <EmptyState
                    icon={Users}
                    title={filtered ? "No contacts match these filters" : "No contacts yet"}
                    description={filtered ? "Try a different search or clear the filters." : "Add the people you're selling to, or import them from a spreadsheet."}
                    action={!filtered && can("contact.create") ? <ContactCreateDialog /> : undefined}
                />
            ) : (
                <>
                    <Table label="Contacts">
                        <THead>
                            <tr><TH>Name</TH><TH>Phone</TH><TH className="hidden md:table-cell">Email</TH><TH className="hidden lg:table-cell">Company</TH><TH>Lifecycle</TH><TH className="hidden md:table-cell">Last contacted</TH></tr>
                        </THead>
                        <TBody>
                            {list.items.map((c) => (
                                <TR key={c.id}>
                                    <TD className="max-w-56 truncate font-medium"><Link className="hover:underline focus-visible:underline" href={href(`/contacts/${c.id}`)}>{c.display_name}</Link></TD>
                                    <TD className="whitespace-nowrap tabular-nums">{c.primary_phone || "—"}</TD>
                                    <TD className="hidden max-w-56 truncate md:table-cell">{c.primary_email || "—"}</TD>
                                    <TD className="hidden max-w-48 truncate lg:table-cell">{c.company_name || "—"}</TD>
                                    <TD><StatusBadge value={c.lifecycle_status} /></TD>
                                    <TD className="hidden whitespace-nowrap text-muted-foreground md:table-cell">{relativeTime(c.last_contacted_at)}</TD>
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
