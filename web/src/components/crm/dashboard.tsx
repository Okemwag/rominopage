"use client";

import { useNow } from "@/hooks/use-now";
import { SlaBadge, SourceBadge } from "@/components/crm/leads/lead-badges";
import { useInboxCounts } from "@/components/inbox/data";
import { Button } from "@/components/ui/button";
import { Card, CardHeader, Skeleton } from "@/components/ui/card";
import { useOrg } from "@/components/workspace/org-context";
import { QueryError } from "@/components/workspace/states";
import { StatusBadge } from "@/components/workspace/status";
import { api, unwrap, unwrapList } from "@/lib/api/client";
import { useMembers } from "@/lib/api/hooks";
import { formatDateTime, formatMoney, relativeTime } from "@/lib/format";
import { cn } from "@/lib";
import { useChecklistStore } from "@/stores/ui-store";
import { useQuery } from "@tanstack/react-query";
import {
    AlarmClock, ArrowRight, Briefcase, Check, CheckSquare, Facebook, FileText, KanbanSquare, MessageCircle, Route, Shuffle, UserPlus, Users, UserX, X,
    type LucideIcon,
} from "lucide-react";
import Link from "next/link";
import { useEffect, useState } from "react";

/** Counts are exact up to 100 and shown as "100+" beyond, until the reporting module (Phase 4). */
function countLabel(n: number, more: boolean) {
    return more ? `${n}+` : String(n);
}

export function Dashboard() {
    const { path, orgId, href, org, me, can } = useOrg();
    const overdueReplies = useLeadCount({ sla_breached: "true" });
    const unassigned = useLeadCount({ unassigned: "true" });
    const followUps = useLeadCount({ follow_up_due: "true" });
    const recent = useQuery({ queryKey: ["org", orgId, "leads", "dash", "recent"], queryFn: () => unwrapList(api.GET("/v1/organizations/{organization_id}/leads", { params: { path, query: { limit: 6 } } })), enabled: can("lead.read") });
    const forecast = useQuery({ queryKey: ["org", orgId, "deals", "forecast"], queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/deals/forecast", { params: { path } })), enabled: can("deal.read") });
    const myTasks = useQuery({ queryKey: ["org", orgId, "tasks", "dash"], queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/tasks", { params: { path, query: { mine: "true", open: "true" } } })), enabled: can("task.read") });
    const inbox = useInboxCounts();
    const now = useNow();
    const unreadChats = (inbox.data?.unread_mine ?? 0) + (inbox.data?.unread_unassigned ?? 0);

    const endOfToday = new Date(now);
    endOfToday.setHours(23, 59, 59, 999);
    const dueToday = (myTasks.data ?? []).filter((t) => t.due_at && new Date(t.due_at) <= endOfToday);
    const overdue = dueToday.filter((t) => t.is_overdue).length;
    const primary = forecast.data?.find((f) => f.currency === org.currency) ?? forecast.data?.[0];
    const firstName = me.full_name.split(" ")[0];
    const today = new Intl.DateTimeFormat("en-KE", { weekday: "long", day: "numeric", month: "long", timeZone: org.timezone }).format(now);

    return (
        <div className="space-y-10">
            <header className="flex flex-wrap items-end justify-between gap-4">
                <div>
                    <p className="text-sm font-medium text-muted-foreground">{today}</p>
                    <h1 className="mt-1 text-3xl font-semibold tracking-tight">Karibu, {firstName}</h1>
                    <p className="mt-2 text-muted-foreground">Here’s what needs your attention today.</p>
                </div>
            </header>

            <GettingStarted hasLeads={(recent.data?.items.length ?? 0) > 0} />

            <section aria-labelledby="dash-stats">
                <h2 id="dash-stats" className="sr-only">Key numbers</h2>
                <div className="grid gap-5 sm:grid-cols-2 xl:grid-cols-[repeat(auto-fit,minmax(12rem,1fr))]">
                    {can("deal.read") && (
                        <Stat icon={KanbanSquare} tone="brand" label="Open pipeline" query={forecast} href={href("/deals")}
                            value={primary ? formatMoney(primary.value_minor, primary.currency, { compact: true }) : formatMoney("0", org.currency)}
                            note={primary ? `${primary.deal_count} ${primary.deal_count === 1 ? "deal" : "deals"} · weighted ${formatMoney(primary.weighted_minor, primary.currency, { compact: true })}` : "No open deals"} />
                    )}
                    {can("conversation.read") && (
                        <Stat icon={MessageCircle} label="Unread conversations" query={inbox} href={href("/inbox?view=unread")}
                            tone={unreadChats ? "warning" : "success"} value={String(unreadChats)}
                            note={unreadChats ? `${inbox.data?.unread_unassigned ? `${inbox.data.unread_unassigned} unassigned · ` : ""}customers waiting for a reply` : "Every customer message read"} />
                    )}
                    {can("lead.read") && (
                        <>
                            <Stat icon={AlarmClock} label="Replies overdue" query={overdueReplies} href={href("/leads?view=overdue")}
                                tone={overdueReplies.data?.items.length ? "danger" : "success"}
                                value={countLabel(overdueReplies.data?.items.length ?? 0, Boolean(overdueReplies.data?.nextCursor))}
                                note={overdueReplies.data?.items.length ? "New leads past their reply time" : "Every new lead answered in time"} />
                            <Stat icon={UserX} label="Unassigned leads" query={unassigned} href={href("/leads?view=unassigned")}
                                tone={unassigned.data?.items.length ? "warning" : "neutral"}
                                value={countLabel(unassigned.data?.items.length ?? 0, Boolean(unassigned.data?.nextCursor))} note="Waiting for an owner" />
                        </>
                    )}
                    {can("task.read") && (
                        <Stat icon={CheckSquare} label="My tasks today" query={myTasks} href={href("/tasks")}
                            tone={overdue ? "danger" : "neutral"}
                            value={String(dueToday.length)} note={overdue ? `${overdue} overdue` : followUps.data?.items.length ? `${countLabel(followUps.data.items.length, Boolean(followUps.data.nextCursor))} lead follow-ups due` : "Nothing overdue"} />
                    )}
                </div>
            </section>

            <QuickActions />

            <div className="grid gap-6 lg:grid-cols-2">
                {can("lead.read") && <Card>
                    <CardHeader className="px-6 py-4" title="Newest leads" action={<Button asChild variant="ghost" size="xs"><Link href={href("/leads")}>All leads <ArrowRight /></Link></Button>} />
                    <ul className="divide-y divide-border">
                        {(recent.data?.items ?? []).map((l) => (
                            <li key={l.id} className="flex items-center gap-3 px-6 py-4 text-sm">
                                <div className="min-w-0 flex-1">
                                    <Link className="block truncate font-medium hover:underline" href={href(`/leads/${l.id}`)}>{l.title}</Link>
                                    <div className="mt-1.5 flex flex-wrap items-center gap-1.5 text-xs text-muted-foreground">
                                        <span className="truncate">{l.contact_name}</span>
                                        <SourceBadge type={l.source_type} name={l.source_name} />
                                        <SlaBadge lead={l} now={now} />
                                    </div>
                                </div>
                                <StatusBadge value={l.status} />
                                <span className="hidden whitespace-nowrap text-xs text-muted-foreground sm:inline">{relativeTime(l.created_at, now)}</span>
                            </li>
                        ))}
                        {recent.isPending && Array.from({ length: 3 }, (_, i) => <li key={i} className="px-6 py-4"><Skeleton className="h-10 w-full" /></li>)}
                        {recent.isError && <li className="px-6 py-6"><QueryError error={recent.error} retry={() => recent.refetch()} /></li>}
                        {recent.isSuccess && recent.data.items.length === 0 && (
                            <li className="px-6 py-10 text-center text-sm text-muted-foreground">
                                No leads yet. <Link className="font-medium text-foreground underline underline-offset-4" href={href("/leads?new=1")}>Add your first lead</Link>.
                            </li>
                        )}
                    </ul>
                </Card>}
                {can("task.read") && <Card>
                    <CardHeader className="px-6 py-4" title="My tasks due" action={<Button asChild variant="ghost" size="xs"><Link href={href("/tasks")}>All tasks <ArrowRight /></Link></Button>} />
                    <ul className="divide-y divide-border">
                        {dueToday.slice(0, 8).map((t) => (
                            <li key={t.id} className="flex items-center gap-3 px-6 py-4 text-sm">
                                <span className="min-w-0 flex-1 truncate">{t.title}</span>
                                <span className={cn("whitespace-nowrap text-xs", t.is_overdue ? "font-medium text-danger" : "text-muted-foreground")}>{t.is_overdue ? "Overdue · " : ""}{formatDateTime(t.due_at, org.timezone)}</span>
                            </li>
                        ))}
                        {myTasks.isPending && Array.from({ length: 2 }, (_, i) => <li key={i} className="px-6 py-4"><Skeleton className="h-8 w-full" /></li>)}
                        {myTasks.isError && <li className="px-6 py-6"><QueryError error={myTasks.error} retry={() => myTasks.refetch()} /></li>}
                        {myTasks.isSuccess && dueToday.length === 0 && <li className="px-6 py-10 text-center text-sm text-muted-foreground">No tasks due today.</li>}
                    </ul>
                </Card>}
            </div>
        </div>
    );
}

function useLeadCount(query: { unassigned?: string; follow_up_due?: string; sla_breached?: string }) {
    const { path, orgId, can } = useOrg();
    return useQuery({
        queryKey: ["org", orgId, "leads", "dash", query],
        queryFn: () => unwrapList(api.GET("/v1/organizations/{organization_id}/leads", { params: { path, query: { ...query, limit: 100 } } })),
        enabled: can("lead.read"),
    });
}

type Tone = "brand" | "success" | "warning" | "danger" | "neutral";
const TILE: Record<Tone, string> = {
    brand: "bg-brand/15 text-brand",
    success: "bg-success/15 text-success",
    warning: "bg-warning/15 text-warning",
    danger: "bg-danger/15 text-danger",
    neutral: "bg-muted text-foreground",
};

/** A large icon tile; size and spacing per the workspace's dashboard design. */
function IconTile({ icon: Icon, tone = "neutral", className }: { icon: LucideIcon; tone?: Tone; className?: string }) {
    return (
        <span className={cn("flex size-14 shrink-0 items-center justify-center rounded-2xl", TILE[tone], className)} aria-hidden="true">
            <Icon className="size-7" strokeWidth={1.75} />
        </span>
    );
}

/** A key number. Failures never read as good news: an errored query shows a dash. */
function Stat({ icon, label, value, note, href, query, tone }: {
    icon: LucideIcon; label: string; value: string; note: string; href: string; tone: Tone;
    query: { isPending: boolean; isError: boolean };
}) {
    const loading = query.isPending;
    if (query.isError) {
        tone = "neutral";
        value = "—";
        note = "Couldn’t load this number. Refresh to try again.";
    }
    const valueTone = tone === "danger" ? "text-danger" : tone === "warning" ? "text-warning" : "";
    return (
        <Link href={href} className="group flex flex-col gap-5 rounded-2xl border border-border bg-card p-6 transition-colors hover:border-brand/50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand">
            <div className="flex items-start justify-between gap-3">
                <IconTile icon={icon} tone={tone} />
                <ArrowRight className="size-5 text-muted-foreground opacity-0 transition-opacity group-hover:opacity-100 group-focus-visible:opacity-100" aria-hidden="true" />
            </div>
            <div>
                <p className="text-sm font-medium text-muted-foreground">{label}</p>
                {loading ? <Skeleton className="mt-2 h-9 w-28" /> : <p className={cn("mt-1 truncate text-3xl font-semibold tabular-nums tracking-tight", valueTone)}>{value}</p>}
                <p className="mt-2 text-sm text-muted-foreground">{note}</p>
            </div>
        </Link>
    );
}

function QuickActions() {
    const { href, can } = useOrg();
    const actions = [
        { show: can("lead.create"), icon: Briefcase, label: "Add a lead", to: "/leads?new=1" },
        { show: can("contact.create"), icon: Users, label: "Add a contact", to: "/contacts" },
        { show: can("task.manage"), icon: CheckSquare, label: "Plan a follow-up", to: "/tasks" },
        { show: can("integration.manage"), icon: MessageCircle, label: "Connect WhatsApp", to: "/settings/whatsapp" },
        { show: can("integration.manage"), icon: Facebook, label: "Connect Facebook", to: "/settings/integrations" },
        { show: can("integration.manage") || can("campaign.manage"), icon: FileText, label: "Create a website form", to: "/settings/web-forms" },
    ].filter((a) => a.show);
    if (actions.length === 0) return null;
    return (
        <section aria-labelledby="dash-actions">
            <h2 id="dash-actions" className="mb-4 text-lg font-semibold">Quick actions</h2>
            <ul className="grid grid-cols-2 gap-4 sm:grid-cols-3 xl:grid-cols-6">
                {actions.map((a) => (
                    <li key={a.label}>
                        <Link href={href(a.to)} className="flex h-full flex-col items-center gap-3 rounded-2xl border border-border bg-card px-4 py-6 text-center text-sm font-medium transition-colors hover:border-brand/50 hover:bg-muted/30 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand">
                            <IconTile icon={a.icon} tone="brand" />
                            {a.label}
                        </Link>
                    </li>
                ))}
            </ul>
        </section>
    );
}

/**
 * Onboarding checklist (owners and admins). Each step is derived from real
 * data, so it ticks itself; it can be hidden once the team is up and running.
 */
function GettingStarted({ hasLeads }: { hasLeads: boolean }) {
    const { path, orgId, href, can } = useOrg();
    const hidden = useChecklistStore((s) => s.hidden.includes(orgId));
    const hide = useChecklistStore((s) => s.hide);
    // The store hydrates from localStorage after mount, so the first client
    // render matches the server's.
    const [hydrated, setHydrated] = useState(false);
    useEffect(() => {
        void Promise.resolve(useChecklistStore.persist.rehydrate()).then(() => setHydrated(true));
    }, []);
    const manager = can("integration.manage");
    const members = useMembers();
    const invites = useQuery({ queryKey: ["org", orgId, "invitations"], queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/invitations", { params: { path } })), enabled: can("member.read") && !hidden });
    const integrations = useQuery({ queryKey: ["org", orgId, "integrations"], queryFn: () => unwrapList(api.GET("/v1/organizations/{organization_id}/integrations", { params: { path } })), enabled: manager && !hidden });
    const forms = useQuery({ queryKey: ["org", orgId, "web-forms"], queryFn: () => unwrapList(api.GET("/v1/organizations/{organization_id}/web-forms", { params: { path } })), enabled: manager && !hidden });
    const rules = useQuery({ queryKey: ["org", orgId, "assignment-rules"], queryFn: () => unwrapList(api.GET("/v1/organizations/{organization_id}/assignment-rules", { params: { path } })), enabled: manager && !hidden });
    if (!manager || (hydrated && hidden)) return null;
    if (!hydrated || members.isPending || integrations.isPending || forms.isPending || rules.isPending) return <Skeleton className="h-64 w-full rounded-2xl" />;

    const connected = (integrations.data?.items ?? []).some((i) => i.status === "connected") || (forms.data?.items.length ?? 0) > 0;
    const steps: { done: boolean; icon: LucideIcon; title: string; body: string; to: string; cta: string }[] = [
        { done: true, icon: Check, title: "Create your workspace", body: "Your pipeline and qualification questions are ready for your industry.", to: "/settings/pipelines", cta: "Review pipeline" },
        { done: (members.data?.filter((m) => m.status === "active").length ?? 0) > 1 || (invites.data?.length ?? 0) > 0, icon: UserPlus, title: "Invite your team", body: "Add the reps who will answer leads.", to: "/settings/members", cta: "Invite people" },
        { done: connected, icon: Route, title: "Connect a lead source", body: "Facebook and Instagram lead ads, or a form on your website.", to: "/integrations", cta: "Connect a source" },
        { done: (rules.data?.items.length ?? 0) > 0, icon: Shuffle, title: "Set up auto-assignment", body: "New leads go straight to the right person, with a reply timer.", to: "/settings/assignment", cta: "Create a rule" },
        { done: hasLeads, icon: Briefcase, title: "Capture your first lead", body: "Add one by hand, or send a test from your form.", to: "/leads?new=1", cta: "Add a lead" },
    ];
    const done = steps.filter((s) => s.done).length;
    const next = steps.find((s) => !s.done);
    return (
        <section aria-labelledby="getting-started" className="rounded-2xl border border-brand/30 bg-gradient-to-br from-brand/10 via-card to-card p-6 md:p-8">
            <div className="flex flex-wrap items-start justify-between gap-4">
                <div>
                    <h2 id="getting-started" className="text-xl font-semibold">{done === steps.length ? "You're all set up" : "Get set up to never miss a lead"}</h2>
                    <p className="mt-1 text-sm text-muted-foreground">{done} of {steps.length} steps done</p>
                </div>
                <Button variant="ghost" size="sm" onClick={() => hide(orgId)} aria-label="Hide the setup checklist"><X /> Hide</Button>
            </div>
            <div className="mt-5 h-2 overflow-hidden rounded-full bg-muted" role="progressbar" aria-label="Setup progress" aria-valuemin={0} aria-valuemax={steps.length} aria-valuenow={done}>
                <div className="h-full rounded-full bg-brand transition-all" style={{ width: `${(done / steps.length) * 100}%` }} />
            </div>
            <ol className="mt-6 grid gap-4 md:grid-cols-2 xl:grid-cols-5">
                {steps.map((s, i) => {
                    const current = s === next;
                    return (
                        <li key={s.title} className={cn("flex flex-col gap-4 rounded-2xl border bg-card p-5", current ? "border-brand/60 shadow-[0_0_0_1px_hsl(var(--brand)/0.25)]" : "border-border", s.done && "opacity-80")}>
                            <div className="flex items-center gap-3">
                                <IconTile icon={s.done ? Check : s.icon} tone={s.done ? "success" : current ? "brand" : "neutral"} className="size-12 [&>svg]:size-6" />
                                <span className="text-xs font-medium uppercase tracking-wide text-muted-foreground">{s.done ? "Done" : `Step ${i + 1}`}</span>
                            </div>
                            <div className="flex-1">
                                <h3 className={cn("font-medium", s.done && "line-through decoration-muted-foreground/60")}>{s.title}</h3>
                                <p className="mt-1 text-sm text-muted-foreground">{s.body}</p>
                            </div>
                            {!s.done && <Button asChild size="sm" variant={current ? "blue" : "outline"} className="self-start"><Link href={href(s.to)}>{s.cta}</Link></Button>}
                        </li>
                    );
                })}
            </ol>
        </section>
    );
}
