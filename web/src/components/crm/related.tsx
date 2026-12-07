"use client";

import { Button } from "@/components/ui/button";
import { Card, CardHeader } from "@/components/ui/card";
import { useOrg } from "@/components/workspace/org-context";
import { StatusBadge } from "@/components/workspace/status";
import { api, unwrap, unwrapList } from "@/lib/api/client";
import { errorMessage } from "@/lib/api/errors";
import { formatDateTime, formatMoney } from "@/lib/format";
import { cn } from "@/lib";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { CheckCircle2, Circle } from "lucide-react";
import Link from "next/link";
import { toast } from "sonner";
import { TaskCreateDialog } from "@/components/crm/tasks/task-create";

type Filter = { contact_id?: string; company_id?: string; lead_id?: string; deal_id?: string };

export function RelatedLeads({ query }: { query: Pick<Filter, "contact_id"> }) {
    const { path, orgId, href } = useOrg();
    const leads = useQuery({
        queryKey: ["org", orgId, "leads", "related", query],
        queryFn: () => unwrapList(api.GET("/v1/organizations/{organization_id}/leads", { params: { path, query: { ...query, limit: 20 } } })),
    });
    const items = leads.data?.items ?? [];
    return (
        <Card>
            <CardHeader title="Leads" />
            {items.length === 0 ? <p className="p-4 text-sm text-muted-foreground">{leads.isPending ? "Loading…" : "No leads."}</p> : (
                <ul className="divide-y divide-border">
                    {items.map((l) => (
                        <li key={l.id} className="flex items-center gap-2 px-4 py-3 text-sm">
                            <Link href={href(`/leads/${l.id}`)} className="min-w-0 flex-1 truncate hover:underline">{l.title}</Link>
                            <StatusBadge value={l.status} />
                        </li>
                    ))}
                </ul>
            )}
        </Card>
    );
}

export function RelatedDeals({ query }: { query: Pick<Filter, "contact_id" | "company_id"> }) {
    const { path, orgId, href } = useOrg();
    const deals = useQuery({
        queryKey: ["org", orgId, "deals", "related", query],
        queryFn: () => unwrapList(api.GET("/v1/organizations/{organization_id}/deals", { params: { path, query: { ...query, limit: 20 } } })),
    });
    const items = deals.data?.items ?? [];
    return (
        <Card>
            <CardHeader title="Deals" />
            {items.length === 0 ? <p className="p-4 text-sm text-muted-foreground">{deals.isPending ? "Loading…" : "No deals."}</p> : (
                <ul className="divide-y divide-border">
                    {items.map((d) => (
                        <li key={d.id} className="flex items-center gap-2 px-4 py-3 text-sm">
                            <Link href={href(`/deals/${d.id}`)} className="min-w-0 flex-1 truncate hover:underline">{d.title}</Link>
                            <span className="tabular-nums">{formatMoney(d.value_minor, d.currency)}</span>
                            <StatusBadge value={d.status} />
                        </li>
                    ))}
                </ul>
            )}
        </Card>
    );
}

export function RelatedTasks({ query }: { query: Filter }) {
    const { path, orgId, org, can } = useOrg();
    const queryClient = useQueryClient();
    const tasks = useQuery({
        queryKey: ["org", orgId, "tasks", "related", query],
        queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/tasks", { params: { path, query } })),
    });
    const items = tasks.data ?? [];
    const complete = async (id: string) => {
        try {
            await unwrap(api.POST("/v1/organizations/{organization_id}/tasks/{task_id}/complete", { params: { path: { ...path, task_id: id } } }));
            await Promise.all(["tasks", "calendar", "timeline"].map((k) => queryClient.invalidateQueries({ queryKey: ["org", orgId, k] })));
            await queryClient.invalidateQueries({ queryKey: ["org", orgId, "leads"] });
        } catch (e) {
            toast.error(errorMessage(e));
        }
    };
    return (
        <Card>
            <CardHeader title="Tasks" action={can("task.manage") && <TaskCreateDialog defaults={query} compact />} />
            {items.length === 0 ? <p className="p-4 text-sm text-muted-foreground">{tasks.isPending ? "Loading…" : "No tasks. Add the next follow-up so nothing slips."}</p> : (
                <ul className="divide-y divide-border">
                    {items.map((t) => {
                        const done = t.status === "completed" || t.status === "cancelled";
                        return (
                            <li key={t.id} className="flex items-center gap-2 px-4 py-2.5 text-sm">
                                <Button variant="ghost" size="icon" disabled={done || !can("task.manage")} aria-label={done ? `${t.title}: done` : `Complete ${t.title}`} onClick={() => complete(t.id)}>
                                    {done ? <CheckCircle2 className="text-success" /> : <Circle />}
                                </Button>
                                <span className={cn("min-w-0 flex-1 truncate", done && "text-muted-foreground line-through")}>{t.title}</span>
                                <span className={cn("whitespace-nowrap text-xs", t.is_overdue ? "font-medium text-danger" : "text-muted-foreground")}>
                                    {t.is_overdue ? "Overdue · " : ""}{t.due_at ? formatDateTime(t.due_at, org.timezone) : ""}
                                </span>
                            </li>
                        );
                    })}
                </ul>
            )}
        </Card>
    );
}
