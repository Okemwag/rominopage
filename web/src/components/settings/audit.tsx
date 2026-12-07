"use client";

import { NoAccess } from "@/components/settings/nav";
import { Input } from "@/components/ui/input";
import { Table, TBody, TD, TH, THead, TR } from "@/components/ui/table";
import { useOrg } from "@/components/workspace/org-context";
import { EmptyState, ListSkeleton, LoadMore, PageHeader, QueryError } from "@/components/workspace/states";
import { api, unwrapList } from "@/lib/api/client";
import { usePagedList } from "@/lib/api/hooks";
import { formatDateTime, humanize } from "@/lib/format";
import { useFilters } from "@/lib/use-filters";
import { ScrollText } from "lucide-react";

export function AuditSettings() {
    const { path, org, can } = useOrg();
    const filters = useFilters(["action", "resource_type"] as const);
    const query = { action: filters.values.action || undefined, resource_type: filters.values.resource_type || undefined };
    const list = usePagedList(["audit", query], (cursor) => unwrapList(api.GET("/v1/organizations/{organization_id}/audit-logs", { params: { path, query: { ...query, cursor, limit: 50 } } })), can("audit.read"));
    if (!can("audit.read")) return <NoAccess what="the audit log" />;
    return (
        <>
            <PageHeader title="Audit log" description="Security-relevant changes: sign-ins, roles, merges, exports, privacy requests and settings." />
            <div className="mb-4 flex flex-wrap gap-2">
                <Input aria-label="Filter by action" placeholder="Action, e.g. contact.merged" className="w-64" defaultValue={filters.values.action} onBlur={(e) => filters.set({ action: e.target.value.trim() })} onKeyDown={(e) => e.key === "Enter" && filters.set({ action: e.currentTarget.value.trim() })} />
                <Input aria-label="Filter by record type" placeholder="Record type, e.g. lead" className="w-48" defaultValue={filters.values.resource_type} onBlur={(e) => filters.set({ resource_type: e.target.value.trim() })} onKeyDown={(e) => e.key === "Enter" && filters.set({ resource_type: e.currentTarget.value.trim() })} />
            </div>
            {list.isPending ? <ListSkeleton /> : list.isError ? <QueryError error={list.error} retry={() => list.refetch()} /> : list.items.length === 0 ? (
                <EmptyState icon={ScrollText} title="No matching entries" />
            ) : (
                <>
                    <Table label="Audit log">
                        <THead><tr><TH>When</TH><TH>Who</TH><TH>Action</TH><TH className="hidden md:table-cell">Record</TH><TH className="hidden lg:table-cell">Changes</TH></tr></THead>
                        <TBody>
                            {list.items.map((a) => (
                                <TR key={a.id}>
                                    <TD className="whitespace-nowrap text-muted-foreground">{formatDateTime(a.occurred_at, org.timezone)}</TD>
                                    <TD>{a.actor_name ?? humanize(a.actor_type)}</TD>
                                    <TD><code className="text-xs">{a.action}</code></TD>
                                    <TD className="hidden md:table-cell">{humanize(a.resource_type)}{a.resource_id && <span className="block font-mono text-[11px] text-muted-foreground">{a.resource_id.slice(0, 8)}</span>}</TD>
                                    <TD className="hidden max-w-md lg:table-cell">
                                        <ul className="space-y-0.5 text-xs">
                                            {Object.entries(a.changes ?? {}).slice(0, 4).map(([k, c]) => {
                                                const ch = c as { before?: unknown; after?: unknown };
                                                const show = (v: unknown) => (v === undefined || v === null ? "—" : typeof v === "object" ? JSON.stringify(v) : String(v));
                                                return <li key={k} className="truncate"><span className="text-muted-foreground">{k}:</span> {ch.before !== undefined ? `${show(ch.before)} → ` : ""}{show(ch.after)}</li>;
                                            })}
                                        </ul>
                                    </TD>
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
