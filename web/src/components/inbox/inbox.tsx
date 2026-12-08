"use client";

import { OFFLINE_REFETCH_MS, useLiveConnected } from "@/components/workspace/live-updates";
import { inboxKeys, type Conversation } from "@/components/inbox/data";
import { Thread } from "@/components/inbox/thread";
import { SearchInput } from "@/components/crm/pickers";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/card";
import { useOrg } from "@/components/workspace/org-context";
import { EmptyState, QueryError } from "@/components/workspace/states";
import { api, unwrapList } from "@/lib/api/client";
import { useNow } from "@/hooks/use-now";
import { initials, relativeTime } from "@/lib/format";
import { useFilters } from "@/lib/use-filters";
import { cn } from "@/lib";
import { useInfiniteQuery } from "@tanstack/react-query";
import { BellOff, Inbox as InboxIcon, Lock, MessageCircle } from "lucide-react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useLayoutEffect, useRef } from "react";

const KEYS = ["view", "q"] as const;

type View = { key: string; label: string; assignOnly?: boolean };
const VIEWS: View[] = [
    { key: "", label: "Open" },
    { key: "mine", label: "Mine" },
    { key: "unassigned", label: "Unassigned", assignOnly: true },
    { key: "unread", label: "Unread" },
    { key: "snoozed", label: "Snoozed" },
    { key: "resolved", label: "Resolved" },
];

function viewQuery(view: string) {
    switch (view) {
        case "mine": return { mine: "true" };
        case "unassigned": return { unassigned: "true" };
        case "unread": return { unread: "true" };
        case "snoozed": return { view: "snoozed" };
        case "resolved": return { view: "resolved" };
        default: return {};
    }
}

/**
 * The unified inbox (SPEC §12): conversation list, thread and details side
 * by side on wide screens; list then thread on phones.
 */
export function Inbox({ conversationId }: { conversationId?: string }) {
    const { can } = useOrg();
    if (!can("conversation.read")) {
        return <EmptyState icon={Lock} title="No access to the inbox" description="Your role can't read conversations. Ask an owner or admin." />;
    }
    return <InboxLayout conversationId={conversationId} />;
}

/** Sizes el to the rest of the viewport below it (whatever banners sit above). */
function useFillViewport(ref: React.RefObject<HTMLDivElement | null>) {
    useLayoutEffect(() => {
        const el = ref.current;
        if (!el) return;
        const fit = () => {
            const top = el.getBoundingClientRect().top + window.scrollY;
            el.style.height = `${Math.max(448, window.innerHeight - top)}px`;
        };
        fit();
        const observer = new ResizeObserver(fit);
        observer.observe(document.body);
        window.addEventListener("resize", fit);
        return () => { observer.disconnect(); window.removeEventListener("resize", fit); };
    }, [ref]);
}

function InboxLayout({ conversationId }: { conversationId?: string }) {
    const { can, href } = useOrg();
    const box = useRef<HTMLDivElement>(null);
    useFillViewport(box);
    return (
        // Fills the viewport under the header: the list and the thread scroll on their own.
        <div ref={box} className="-mx-4 -my-6 flex h-[calc(100dvh-4rem)] md:-mx-8 md:-my-8 xl:-mx-10">
            <section aria-label="Conversations" className={cn("flex w-full min-w-0 flex-col border-r border-border lg:w-[23rem] lg:shrink-0", conversationId && "hidden lg:flex")}>
                <ConversationList activeId={conversationId} />
            </section>
            <div className={cn("min-w-0 flex-1", !conversationId && "hidden lg:block")}>
                {conversationId ? <Thread key={conversationId} conversationId={conversationId} /> : (
                    <div className="flex h-full items-center justify-center p-8">
                        <EmptyState icon={MessageCircle} title="Pick a conversation" description="Choose a conversation on the left to read and reply."
                            action={can("integration.manage") ? <Button asChild variant="outline"><Link href={href("/settings/whatsapp")}>WhatsApp settings</Link></Button> : undefined} />
                    </div>
                )}
            </div>
        </div>
    );
}

function ConversationList({ activeId }: { activeId?: string }) {
    const { orgId, path, href, can, org } = useOrg();
    const filters = useFilters(KEYS);
    const params = useSearchParams();
    const { view, q } = filters.values;
    const query = { ...viewQuery(view), q: q || undefined };
    // Live updates keep the list fresh; poll only while they're down.
    const live = useLiveConnected();
    const list = useInfiniteQuery({
        refetchInterval: live ? false : OFFLINE_REFETCH_MS,
        queryKey: inboxKeys.list(orgId, query),
        queryFn: ({ pageParam }) => unwrapList(api.GET("/v1/organizations/{organization_id}/conversations", { params: { path, query: { ...query, cursor: pageParam, limit: 50 } } })),
        initialPageParam: undefined as string | undefined,
        getNextPageParam: (last) => last.nextCursor,
    });
    const items = list.data?.pages.flatMap((p) => p.items) ?? [];
    const now = useNow(60_000);
    const qs = params.toString();

    return (
        <>
            <div className="space-y-3 border-b border-border p-4">
                <h1 className="text-xl font-semibold">Inbox</h1>
                <SearchInput label="Search conversations" placeholder="Search name or number" value={q} onChange={(v) => filters.set({ q: v })} />
                <nav aria-label="Inbox views" className="-mx-1 flex gap-1 overflow-x-auto px-1 pb-1">
                    {VIEWS.filter((v) => !v.assignOnly || can("conversation.assign")).map((v) => (
                        <button key={v.key} type="button" aria-pressed={view === v.key} onClick={() => filters.set({ view: v.key })}
                            className={cn("min-h-9 whitespace-nowrap rounded-full border px-3 text-sm", view === v.key ? "border-brand bg-brand/10 text-foreground" : "border-border text-muted-foreground hover:text-foreground")}>
                            {v.label}
                        </button>
                    ))}
                </nav>
            </div>
            <div className="min-h-0 flex-1 overflow-y-auto">
                {list.isPending ? (
                    <ul aria-label="Loading conversations" className="space-y-1 p-2">{Array.from({ length: 6 }, (_, i) => <li key={i}><Skeleton className="h-16 w-full" /></li>)}</ul>
                ) : list.isError ? (
                    <div className="p-4"><QueryError error={list.error} retry={() => list.refetch()} /></div>
                ) : items.length === 0 ? (
                    <div className="p-4">
                        <EmptyState icon={view === "snoozed" ? BellOff : InboxIcon}
                            title={q ? "No matching conversations" : view ? "Nothing here" : "No conversations yet"}
                            description={q || view ? "Try another view or search." : "When customers message your WhatsApp Business number, their conversations appear here."} />
                    </div>
                ) : (
                    <ul className="divide-y divide-border">
                        {items.map((c) => <ConversationRow key={c.id} c={c} active={c.id === activeId} href={href(`/inbox/${c.id}${qs ? `?${qs}` : ""}`)} now={now} mine={c.assigned_membership_id === org.membership_id} />)}
                        {list.hasNextPage && (
                            <li className="p-3 text-center">
                                <Button variant="outline" size="sm" disabled={list.isFetchingNextPage} onClick={() => list.fetchNextPage()}>{list.isFetchingNextPage ? "Loading…" : "Load more"}</Button>
                            </li>
                        )}
                    </ul>
                )}
            </div>
        </>
    );
}

function ConversationRow({ c, active, href, now, mine }: { c: Conversation; active: boolean; href: string; now: number; mine: boolean }) {
    const unread = c.unread_count > 0;
    const preview = c.last_message_preview || (c.last_message_direction ? "" : "No messages yet");
    return (
        <li>
            <Link href={href} aria-current={active ? "page" : undefined}
                className={cn("flex min-h-[4.5rem] gap-3 px-4 py-3 hover:bg-muted/50 focus-visible:bg-muted/50 focus-visible:outline-none", active && "bg-muted")}>
                <span aria-hidden="true" className="flex size-11 shrink-0 items-center justify-center rounded-full bg-success/15 text-sm font-semibold text-success">{initials(c.contact_name)}</span>
                <span className="min-w-0 flex-1">
                    <span className="flex items-baseline gap-2">
                        <span className={cn("truncate", unread ? "font-semibold" : "font-medium")}>{c.contact_name}</span>
                        <span className={cn("ml-auto shrink-0 text-xs", unread ? "font-medium text-success" : "text-muted-foreground")}>{relativeTime(c.last_message_at, now)}</span>
                    </span>
                    <span className="mt-0.5 flex items-center gap-2">
                        <span className={cn("truncate text-sm", unread ? "text-foreground" : "text-muted-foreground")}>
                            {c.last_message_direction === "outbound" && "You: "}{preview}
                        </span>
                        {unread && <span className="ml-auto min-w-5 shrink-0 rounded-full bg-success px-1.5 text-center text-[11px] font-semibold leading-5 text-background">{c.unread_count}<span className="sr-only"> unread</span></span>}
                    </span>
                    <span className="mt-1 flex flex-wrap gap-x-2 text-xs text-muted-foreground">
                        {!c.assigned_membership_id ? <span className="text-warning">Unassigned</span> : !mine && <span className="truncate">{c.assignee_name}</span>}
                        {c.status === "snoozed" && c.snoozed_until && <span>Snoozed until {new Date(c.snoozed_until).toLocaleString("en-KE", { weekday: "short", hour: "numeric", minute: "2-digit" })}</span>}
                        {c.status === "resolved" && <span>Resolved</span>}
                    </span>
                </span>
            </Link>
        </li>
    );
}
