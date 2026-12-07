"use client";

import { Button } from "@/components/ui/button";
import { Card, CardHeader, Skeleton } from "@/components/ui/card";
import { useOrg } from "@/components/workspace/org-context";
import { PageHeader } from "@/components/workspace/states";
import { StatusBadge } from "@/components/workspace/status";
import { api, unwrap, unwrapList } from "@/lib/api/client";
import { formatDateTime, formatMoney, relativeTime } from "@/lib/format";
import { cn } from "@/lib";
import { useQuery } from "@tanstack/react-query";
import { AlarmClock, Briefcase, CheckSquare, KanbanSquare, UserX } from "lucide-react";
import Link from "next/link";

/** Counts are exact up to 100 and shown as "100+" beyond, until the reporting module (Phase 4). */
function countLabel(n: number, more: boolean) {
    return more ? `${n}+` : String(n);
}

export function Dashboard() {
    const { path, orgId, href, org, me, can } = useOrg();
    const unassigned = useLeadCount({ unassigned: "true" });
    const followUps = useLeadCount({ follow_up_due: "true" });
    const recent = useQuery({ queryKey: ["org", orgId, "leads", "dash", "recent"], queryFn: () => unwrapList(api.GET("/v1/organizations/{organization_id}/leads", { params: { path, query: { limit: 6 } } })), enabled: can("lead.read") });
    const forecast = useQuery({ queryKey: ["org", orgId, "deals", "forecast"], queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/deals/forecast", { params: { path } })), enabled: can("deal.read") });
    const myTasks = useQuery({ queryKey: ["org", orgId, "tasks", "dash"], queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/tasks", { params: { path, query: { mine: "true", open: "true" } } })), enabled: can("task.read") });

    const endOfToday = new Date();
    endOfToday.setHours(23, 59, 59, 999);
    const dueToday = (myTasks.data ?? []).filter((t) => t.due_at && new Date(t.due_at) <= endOfToday);
    const overdue = dueToday.filter((t) => t.is_overdue).length;
    const primary = forecast.data?.find((f) => f.currency === org.currency) ?? forecast.data?.[0];
    const firstName = me.full_name.split(" ")[0];

    return (
        <>
            <PageHeader title={`Karibu, ${firstName}`} description="What needs your attention today." />
            <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
                <Stat icon={KanbanSquare} label="Open pipeline" loading={forecast.isPending} href={href("/deals")}
                    value={primary ? formatMoney(primary.value_minor, primary.currency, { compact: true }) : formatMoney("0", org.currency)}
                    note={primary ? `${primary.deal_count} ${primary.deal_count === 1 ? "deal" : "deals"} · weighted ${formatMoney(primary.weighted_minor, primary.currency, { compact: true })}` : "No open deals"} />
                <Stat icon={UserX} label="Unassigned leads" loading={unassigned.isPending} href={href("/leads?view=unassigned")} tone={unassigned.data?.items.length ? "warning" : undefined}
                    value={countLabel(unassigned.data?.items.length ?? 0, Boolean(unassigned.data?.nextCursor))} note="Waiting for an owner" />
                <Stat icon={AlarmClock} label="Follow-ups due" loading={followUps.isPending} href={href("/leads?view=follow_up")} tone={followUps.data?.items.length ? "danger" : undefined}
                    value={countLabel(followUps.data?.items.length ?? 0, Boolean(followUps.data?.nextCursor))} note="Lead follow-up time has passed" />
                <Stat icon={CheckSquare} label="My tasks today" loading={myTasks.isPending} href={href("/tasks")} tone={overdue ? "danger" : undefined}
                    value={String(dueToday.length)} note={overdue ? `${overdue} overdue` : "Nothing overdue"} />
            </div>
            <div className="mt-6 grid gap-6 lg:grid-cols-2">
                <Card>
                    <CardHeader title="My tasks due" action={<Button asChild variant="ghost" size="xs"><Link href={href("/tasks")}>All tasks</Link></Button>} />
                    <ul className="divide-y divide-border">
                        {dueToday.slice(0, 8).map((t) => (
                            <li key={t.id} className="flex items-center gap-2 px-4 py-3 text-sm">
                                <span className="min-w-0 flex-1 truncate">{t.title}</span>
                                <span className={cn("whitespace-nowrap text-xs", t.is_overdue ? "font-medium text-danger" : "text-muted-foreground")}>{t.is_overdue ? "Overdue · " : ""}{formatDateTime(t.due_at, org.timezone)}</span>
                            </li>
                        ))}
                        {!myTasks.isPending && dueToday.length === 0 && <li className="px-4 py-6 text-center text-sm text-muted-foreground">No tasks due today.</li>}
                    </ul>
                </Card>
                <Card>
                    <CardHeader title="Newest leads" action={<Button asChild variant="ghost" size="xs"><Link href={href("/leads")}>All leads</Link></Button>} />
                    <ul className="divide-y divide-border">
                        {(recent.data?.items ?? []).map((l) => (
                            <li key={l.id} className="flex items-center gap-2 px-4 py-3 text-sm">
                                <Link className="min-w-0 flex-1 truncate hover:underline" href={href(`/leads/${l.id}`)}>{l.title}<span className="text-muted-foreground"> · {l.contact_name}</span></Link>
                                <StatusBadge value={l.status} />
                                <span className="hidden whitespace-nowrap text-xs text-muted-foreground sm:inline">{relativeTime(l.created_at)}</span>
                            </li>
                        ))}
                        {!recent.isPending && (recent.data?.items.length ?? 0) === 0 && (
                            <li className="px-4 py-6 text-center text-sm text-muted-foreground">
                                No leads yet. <Link className="underline underline-offset-4" href={href("/leads?new=1")}>Add your first lead</Link>.
                            </li>
                        )}
                    </ul>
                </Card>
            </div>
        </>
    );
}

function useLeadCount(query: { unassigned?: string; follow_up_due?: string }) {
    const { path, orgId, can } = useOrg();
    return useQuery({
        queryKey: ["org", orgId, "leads", "dash", query],
        queryFn: () => unwrapList(api.GET("/v1/organizations/{organization_id}/leads", { params: { path, query: { ...query, limit: 100 } } })),
        enabled: can("lead.read"),
    });
}

function Stat({ icon: Icon, label, value, note, href, loading, tone }: { icon: typeof Briefcase; label: string; value: string; note: string; href: string; loading: boolean; tone?: "warning" | "danger" }) {
    return (
        <Link href={href} className="group rounded-xl border border-border bg-card p-4 transition-colors hover:border-brand/50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand">
            <p className="flex items-center gap-2 text-sm text-muted-foreground"><Icon className="size-4" aria-hidden="true" /> {label}</p>
            {loading ? <Skeleton className="mt-2 h-8 w-24" /> : <p className={cn("mt-1 text-2xl font-semibold tabular-nums", tone === "warning" && "text-warning", tone === "danger" && "text-danger")}>{value}</p>}
            <p className="mt-1 text-xs text-muted-foreground">{note}</p>
        </Link>
    );
}
