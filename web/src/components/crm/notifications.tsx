"use client";

import { Button } from "@/components/ui/button";
import { useOrg } from "@/components/workspace/org-context";
import { EmptyState, ListSkeleton, PageHeader, QueryError } from "@/components/workspace/states";
import { api, unwrap } from "@/lib/api/client";
import { errorMessage } from "@/lib/api/errors";
import { relativeTime } from "@/lib/format";
import { cn } from "@/lib";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Bell } from "lucide-react";
import Link from "next/link";
import { toast } from "sonner";

const ENTITY_PATHS: Record<string, string> = { lead: "leads", deal: "deals", contact: "contacts", company: "companies", task: "tasks" };

export function NotificationsPage() {
    const { path, orgId, href } = useOrg();
    const queryClient = useQueryClient();
    const list = useQuery({ queryKey: ["org", orgId, "notifications", "all"], queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/notifications", { params: { path } })) });
    const refresh = () => queryClient.invalidateQueries({ queryKey: ["org", orgId, "notifications"] });
    const read = async (id: string) => {
        try { await unwrap(api.POST("/v1/organizations/{organization_id}/notifications/{notification_id}/read", { params: { path: { ...path, notification_id: id } } })); await refresh(); }
        catch (e) { toast.error(errorMessage(e)); }
    };
    return (
        <>
            <PageHeader title="Notifications" description="Assignments, reminders and changes to your records." actions={(list.data?.unread_count ?? 0) > 0 && (
                <Button variant="outline" onClick={async () => { try { await unwrap(api.POST("/v1/organizations/{organization_id}/notifications/read-all", { params: { path } })); await refresh(); } catch (e) { toast.error(errorMessage(e)); } }}>Mark all read</Button>
            )} />
            {list.isPending ? <ListSkeleton /> : list.isError ? <QueryError error={list.error} retry={() => list.refetch()} /> : list.data.items.length === 0 ? (
                <EmptyState icon={Bell} title="No notifications" description="You'll hear about new assignments and reminders here." />
            ) : (
                <ul className="divide-y divide-border rounded-xl border border-border">
                    {list.data.items.map((n) => {
                        const target = n.entity_type && n.entity_id && ENTITY_PATHS[n.entity_type] ? href(n.entity_type === "task" ? "/tasks" : `/${ENTITY_PATHS[n.entity_type]}/${n.entity_id}`) : null;
                        return (
                            <li key={n.id} className={cn("flex items-start gap-3 px-4 py-3", !n.read_at && "bg-brand/5")}>
                                <span aria-hidden="true" className={cn("mt-1.5 size-2 shrink-0 rounded-full", n.read_at ? "bg-transparent" : "bg-brand")} />
                                <div className="min-w-0 flex-1">
                                    <p className="text-sm font-medium">{n.title}{!n.read_at && <span className="sr-only"> (unread)</span>}</p>
                                    {n.body && <p className="text-sm text-muted-foreground">{n.body}</p>}
                                    <p className="mt-1 text-xs text-muted-foreground">{relativeTime(n.created_at)}</p>
                                </div>
                                {target && <Button asChild size="sm" variant="ghost"><Link href={target} onClick={() => !n.read_at && read(n.id)}>Open</Link></Button>}
                                {!n.read_at && <Button size="sm" variant="ghost" onClick={() => read(n.id)}>Mark read</Button>}
                            </li>
                        );
                    })}
                </ul>
            )}
        </>
    );
}
