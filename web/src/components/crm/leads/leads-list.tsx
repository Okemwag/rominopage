"use client";

import { useNow } from "@/hooks/use-now";
import { LeadCreateDialog } from "@/components/crm/leads/lead-create";
import { EnumSelect, OwnerSelect, SearchInput } from "@/components/crm/pickers";
import { Table, TBody, TD, TH, THead, TR } from "@/components/ui/table";
import { useOrg } from "@/components/workspace/org-context";
import { EmptyState, ListSkeleton, LoadMore, PageHeader, QueryError } from "@/components/workspace/states";
import { StatusBadge } from "@/components/workspace/status";
import { LEAD_STATUSES, SOURCE_TYPES, TEMPERATURES } from "@/constants/crm";
import { SlaBadge, SourceBadge } from "@/components/crm/leads/lead-badges";
import { api, unwrapList } from "@/lib/api/client";
import { usePagedList } from "@/lib/api/hooks";
import { formatMoney, relativeTime } from "@/lib/format";
import { useFilters } from "@/lib/use-filters";
import { cn } from "@/lib";
import { Briefcase } from "lucide-react";
import Link from "next/link";

const KEYS = ["view", "q", "status", "temperature", "owner_membership_id", "source_type", "new", "contact_id"] as const;

const VIEWS = [
    { key: "", label: "All" },
    { key: "mine", label: "Mine" },
    { key: "unassigned", label: "Unassigned" },
    { key: "overdue", label: "Reply overdue" },
    { key: "follow_up", label: "Follow-up due" },
    { key: "hot", label: "Hot" },
] as const;

export function LeadsList() {
    const { path, href, can, org } = useOrg();
    const filters = useFilters(KEYS);
    const { view, q, status, temperature, owner_membership_id, source_type } = filters.values;
    const query = {
        q: q || undefined,
        status: status || undefined,
        temperature: (view === "hot" ? "hot" : temperature) || undefined,
        owner_membership_id: (view === "mine" ? org.membership_id : owner_membership_id) || undefined,
        unassigned: view === "unassigned" ? "true" : undefined,
        follow_up_due: view === "follow_up" ? "true" : undefined,
        sla_breached: view === "overdue" ? "true" : undefined,
        source_type: source_type || undefined,
    };
    const list = usePagedList(["leads", query], (cursor) =>
        unwrapList(api.GET("/v1/organizations/{organization_id}/leads", { params: { path, query: { ...query, cursor, limit: 50 } } })),
    );
    const filtered = Object.values(query).some(Boolean);
    const now = useNow();

    return (
        <>
            <PageHeader
                title="Leads"
                description="Every enquiry, who owns it and what happens next."
                actions={can("lead.create") && <LeadCreateDialog autoOpen={filters.values.new === "1"} contactId={filters.values.contact_id || undefined} onClose={() => filters.set({ new: "", contact_id: "" })} />}
            />
            <nav aria-label="Lead views" className="mb-3 flex gap-1 overflow-x-auto">
                {VIEWS.map((v) => (
                    <button
                        key={v.key}
                        type="button"
                        aria-pressed={view === v.key}
                        onClick={() => filters.set({ view: v.key })}
                        className={cn("whitespace-nowrap rounded-full border px-3 py-1.5 text-sm", view === v.key ? "border-brand bg-brand/10 text-foreground" : "border-border text-muted-foreground hover:text-foreground")}
                    >
                        {v.label}
                    </button>
                ))}
            </nav>
            <div className="mb-4 flex flex-wrap gap-2">
                <SearchInput label="Search leads" placeholder="Search title or contact" value={q} onChange={(v) => filters.set({ q: v })} />
                <EnumSelect aria-label="Status" className="w-auto" values={LEAD_STATUSES} emptyLabel="Any status" value={status} onChange={(e) => filters.set({ status: e.target.value })} />
                {view !== "hot" && <EnumSelect aria-label="Temperature" className="w-auto" values={TEMPERATURES} emptyLabel="Any temperature" value={temperature} onChange={(e) => filters.set({ temperature: e.target.value })} />}
                <EnumSelect aria-label="Source" className="w-auto" values={SOURCE_TYPES} emptyLabel="Any source" value={source_type} onChange={(e) => filters.set({ source_type: e.target.value })} />
                {view === "" && <OwnerSelect aria-label="Owner" className="w-auto" emptyLabel="Any owner" value={owner_membership_id} onChange={(e) => filters.set({ owner_membership_id: e.target.value })} />}
            </div>
            {list.isPending ? <ListSkeleton /> : list.isError ? <QueryError error={list.error} retry={() => list.refetch()} /> : list.items.length === 0 ? (
                <EmptyState icon={Briefcase} title={filtered ? "No leads in this view" : "No leads yet"} description={filtered ? "Try another view or clear the filters." : "Add an enquiry by hand, or import a spreadsheet from Settings → Import and export."} />
            ) : (
                <>
                    <Table label="Leads">
                        <THead>
                            <tr><TH>Lead</TH><TH className="hidden sm:table-cell">Contact</TH><TH>Status</TH><TH className="hidden md:table-cell">Temperature</TH><TH className="hidden lg:table-cell">Owner</TH><TH className="hidden lg:table-cell text-right">Budget</TH><TH className="hidden md:table-cell">Next follow-up</TH><TH className="hidden xl:table-cell">Created</TH></tr>
                        </THead>
                        <TBody>
                            {list.items.map((l) => {
                                const due = l.next_follow_up_at && new Date(l.next_follow_up_at).getTime() < now;
                                return (
                                    <TR key={l.id}>
                                        <TD className="max-w-72 font-medium">
                                            <Link className="block truncate hover:underline" href={href(`/leads/${l.id}`)}>{l.title}</Link>
                                            {(l.source_type || l.sla_due_at) && (
                                                <div className="mt-1 flex flex-wrap gap-1 font-normal">
                                                    <SourceBadge type={l.source_type} name={l.source_name} />
                                                    <SlaBadge lead={l} now={now} />
                                                </div>
                                            )}
                                        </TD>
                                        <TD className="hidden max-w-48 truncate sm:table-cell">{l.contact_name ?? "—"}</TD>
                                        <TD><StatusBadge value={l.status} /></TD>
                                        <TD className="hidden md:table-cell">{l.temperature !== "unclassified" ? <StatusBadge value={l.temperature} /> : <span className="text-muted-foreground">—</span>}</TD>
                                        <TD className="hidden max-w-40 truncate lg:table-cell">{l.owner_name ?? <span className="text-warning">Unassigned</span>}</TD>
                                        <TD className="hidden whitespace-nowrap text-right tabular-nums lg:table-cell">{formatMoney(l.budget_minor, l.currency)}</TD>
                                        <TD className={cn("hidden whitespace-nowrap md:table-cell", due ? "font-medium text-danger" : "text-muted-foreground")}>{l.next_follow_up_at ? `${due ? "Overdue · " : ""}${relativeTime(l.next_follow_up_at)}` : "—"}</TD>
                                        <TD className="hidden whitespace-nowrap text-muted-foreground xl:table-cell">{relativeTime(l.created_at)}</TD>
                                    </TR>
                                );
                            })}
                        </TBody>
                    </Table>
                    <LoadMore hasMore={Boolean(list.hasNextPage)} loading={list.isFetchingNextPage} onClick={() => list.fetchNextPage()} />
                </>
            )}
        </>
    );
}
