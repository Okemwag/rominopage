"use client";

import { OFFLINE_REFETCH_MS, useLiveConnected } from "@/components/workspace/live-updates";
import { Composer, useSendText } from "@/components/inbox/composer";
import { formatLeft, inboxKeys, mediaUrl, windowState, type Conversation, type Message } from "@/components/inbox/data";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/card";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuLabel, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { Select } from "@/components/ui/input";
import { ConfirmButton } from "@/components/workspace/confirm";
import { useOrg } from "@/components/workspace/org-context";
import { EmptyState, QueryError } from "@/components/workspace/states";
import { useNow } from "@/hooks/use-now";
import { api, unwrap, unwrapList } from "@/lib/api/client";
import { ApiError, errorMessage } from "@/lib/api/errors";
import { useMembers } from "@/lib/api/hooks";
import { formatDateTime, formatTime, zonedDateKey, zonedParts, zonedToUtc } from "@/lib/format";
import { cn } from "@/lib";
import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { AlertTriangle, ArrowDown, ArrowLeft, Check, CheckCheck, CheckCircle2, Clock, Download, FileText, MessageCircleOff, RotateCcw, TimerReset, UserRound } from "lucide-react";
import Link from "next/link";
import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { toast } from "sonner";

export function Thread({ conversationId }: { conversationId: string }) {
    const { orgId, path, href } = useOrg();
    const live = useLiveConnected();
    const conv = useQuery({
        refetchInterval: live ? false : OFFLINE_REFETCH_MS,
        queryKey: inboxKeys.one(orgId, conversationId),
        queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/conversations/{conversation_id}", { params: { path: { ...path, conversation_id: conversationId } } })),
        retry: (n, e) => !(e instanceof ApiError && e.status === 404) && n < 2,
    });
    useMarkRead(conv.data);

    if (conv.isPending) return <div className="space-y-3 p-6"><Skeleton className="h-12 w-1/2" /><Skeleton className="h-64 w-full" /></div>;
    if (conv.isError) {
        const gone = conv.error instanceof ApiError && conv.error.status === 404;
        return (
            <div className="flex h-full items-center justify-center p-6">
                {gone ? <EmptyState icon={MessageCircleOff} title="Conversation not available" description="It doesn't exist, or it was assigned to someone else."
                    action={<Button asChild variant="outline"><Link href={href("/inbox")}>Back to inbox</Link></Button>} />
                    : <QueryError error={conv.error} retry={() => conv.refetch()} />}
            </div>
        );
    }
    const c = conv.data;
    return (
        <div className="flex h-full">
            <div className="flex min-w-0 flex-1 flex-col">
                <ThreadHeader c={c} />
                <Messages c={c} />
                <Composer c={c} />
            </div>
            <Details c={c} />
        </div>
    );
}

/** Opening a thread with unread messages marks it read. */
function useMarkRead(c: Conversation | undefined) {
    const { orgId, path } = useOrg();
    const queryClient = useQueryClient();
    const unread = c?.unread_count ?? 0;
    const id = c?.id;
    useEffect(() => {
        if (!id || unread === 0) return;
        void api.POST("/v1/organizations/{organization_id}/conversations/{conversation_id}/read", { params: { path: { ...path, conversation_id: id } } })
            .then(() => {
                void queryClient.invalidateQueries({ queryKey: ["org", orgId, "conversations"] });
                // Marking read bumps the version that assign and status send back.
                void queryClient.invalidateQueries({ queryKey: inboxKeys.one(orgId, id) });
            });
    }, [id, unread, orgId, path, queryClient]);
}

function useConversationUpdate(c: Conversation) {
    const { orgId } = useOrg();
    const queryClient = useQueryClient();
    return (next: Conversation) => {
        queryClient.setQueryData(inboxKeys.one(orgId, c.id), next);
        void queryClient.invalidateQueries({ queryKey: ["org", orgId, "conversations"] });
    };
}

function conflict(e: unknown, refetch: () => void) {
    if (e instanceof ApiError && e.code === "VERSION_CONFLICT") {
        toast.error("Someone else changed this conversation. It has been refreshed; try again.");
        refetch();
        return;
    }
    toast.error(errorMessage(e));
}

function ThreadHeader({ c }: { c: Conversation }) {
    const { orgId, path, href, can, org } = useOrg();
    const queryClient = useQueryClient();
    const update = useConversationUpdate(c);
    const refetch = () => void queryClient.invalidateQueries({ queryKey: inboxKeys.one(orgId, c.id) });
    const cid = { ...path, conversation_id: c.id };
    const status = useMutation({
        mutationFn: (body: { status: "open" | "resolved" | "snoozed"; snoozed_until?: string }) =>
            unwrap(api.POST("/v1/organizations/{organization_id}/conversations/{conversation_id}/status", { params: { path: cid }, body: { ...body, expected_version: c.version } })),
        onSuccess: (next, body) => {
            update(next);
            toast.success(body.status === "resolved" ? "Resolved. A new message from the customer reopens it." : body.status === "snoozed" ? "Snoozed. It comes back to you at the chosen time." : "Reopened.");
        },
        onError: (e) => conflict(e, refetch),
    });
    const assign = useMutation({
        mutationFn: (membershipId: string) =>
            unwrap(api.POST("/v1/organizations/{organization_id}/conversations/{conversation_id}/assign", { params: { path: cid }, body: { membership_id: membershipId || undefined, expected_version: c.version } })),
        onSuccess: (next) => { update(next); toast.success(next.assignee_name ? `Assigned to ${next.assignee_name}.` : "Unassigned."); },
        onError: (e) => conflict(e, refetch),
    });
    const tz = org.timezone;
    // Recomputed each time the menu opens, so "in 3 hours" stays true.
    const [menuOpenedAt, setMenuOpenedAt] = useState(() => Date.now());
    const snoozeOptions = useMemo(() => {
        const now = new Date(menuOpenedAt);
        const p = zonedParts(now, tz);
        const at = (daysAhead: number, hour: number) => zonedToUtc(p.year, p.month, p.day + daysAhead, hour, 0, tz);
        const daysToMonday = ((7 - p.weekday) % 7) || 7;
        return [
            { label: "In 3 hours", at: new Date(now.getTime() + 3 * 3_600_000) },
            { label: "Tomorrow, 9:00", at: at(1, 9) },
            { label: "Monday, 9:00", at: at(daysToMonday, 9) },
        ];
    }, [tz, menuOpenedAt]);
    const closed = c.status === "resolved" || c.status === "snoozed";
    const canReply = can("conversation.reply");

    return (
        <header className="flex flex-wrap items-center gap-2 border-b border-border px-3 py-2.5 md:px-5">
            <Button asChild variant="ghost" size="iconlg" className="lg:hidden hover:translate-y-0"><Link href={href("/inbox")} aria-label="Back to conversations"><ArrowLeft /></Link></Button>
            {/* A minimum width keeps the name readable; the actions wrap below it on phones. */}
            <div className="min-w-[11rem] flex-1">
                {/* On phones the list (and its heading) is hidden while a thread is open. */}
                <h1 className="sr-only lg:hidden">Inbox</h1>
                <h2 className="truncate text-base font-semibold">
                    <Link href={href(`/contacts/${c.contact_id}`)} className="hover:underline underline-offset-4">{c.contact_name}</Link>
                </h2>
                <p className="truncate text-xs text-muted-foreground">{c.customer_address} · via {c.business_number}</p>
            </div>
            {can("conversation.assign") && (
                <label className="flex items-center gap-2">
                    <span className="sr-only">Assigned to</span>
                    <UserRound className="hidden size-4 text-muted-foreground sm:block" aria-hidden="true" />
                    <AssigneeSelect value={c.assigned_membership_id ?? ""} disabled={assign.isPending} onChange={(v) => assign.mutate(v)} />
                </label>
            )}
            {canReply && (closed ? (
                <Button variant="outline" className="h-10" disabled={status.isPending} onClick={() => status.mutate({ status: "open" })}><RotateCcw /> Reopen</Button>
            ) : (
                <>
                    <DropdownMenu onOpenChange={(o) => { if (o) setMenuOpenedAt(Date.now()); }}>
                        <DropdownMenuTrigger asChild>
                            <Button variant="outline" className="h-10" disabled={status.isPending}><TimerReset /> <span className="hidden sm:inline">Snooze</span></Button>
                        </DropdownMenuTrigger>
                        <DropdownMenuContent align="end">
                            <DropdownMenuLabel>Bring it back</DropdownMenuLabel>
                            {snoozeOptions.map((o) => (
                                <DropdownMenuItem key={o.label} onSelect={() => status.mutate({ status: "snoozed", snoozed_until: o.at.toISOString() })}>
                                    {o.label}<span className="ml-auto pl-4 text-xs text-muted-foreground">{formatDateTime(o.at.toISOString(), tz)}</span>
                                </DropdownMenuItem>
                            ))}
                        </DropdownMenuContent>
                    </DropdownMenu>
                    <Button variant="outline" className="h-10" disabled={status.isPending} onClick={() => status.mutate({ status: "resolved" })}><CheckCircle2 /> <span className="hidden sm:inline">Resolve</span></Button>
                </>
            ))}
        </header>
    );
}

function AssigneeSelect({ value, onChange, disabled }: { value: string; onChange: (v: string) => void; disabled?: boolean }) {
    const members = useMembers();
    return (
        <Select aria-label="Assigned to" className="h-10 w-44 sm:w-48" value={value} disabled={disabled} onChange={(e) => onChange(e.target.value)}>
            <option value="">Unassigned</option>
            {members.data?.filter((m) => m.status === "active").map((m) => <option key={m.id} value={m.id}>{m.full_name}</option>)}
        </Select>
    );
}

function Messages({ c }: { c: Conversation }) {
    const { orgId, path, org } = useOrg();
    const live = useLiveConnected();
    const list = useInfiniteQuery({
        refetchInterval: live ? false : OFFLINE_REFETCH_MS,
        queryKey: inboxKeys.messages(orgId, c.id),
        queryFn: ({ pageParam }) => unwrapList(api.GET("/v1/organizations/{organization_id}/conversations/{conversation_id}/messages", {
            params: { path: { ...path, conversation_id: c.id }, query: { cursor: pageParam, limit: 50 } },
        })),
        initialPageParam: undefined as string | undefined,
        getNextPageParam: (last) => last.nextCursor,
    });
    // The API pages newest first; the thread reads oldest to newest.
    const messages = useMemo(() => (list.data?.pages.flatMap((p) => p.items) ?? []).slice().reverse(), [list.data]);
    const scroller = useRef<HTMLDivElement>(null);
    const lastId = messages.at(-1)?.id;
    // Follow new messages only when the reader is already at the bottom (or
    // just sent one); someone reading history isn't pulled away.
    const atBottom = useRef(true);
    const last = messages.at(-1);
    const [unseen, setUnseen] = useState(false);
    const toBottom = () => {
        const el = scroller.current;
        if (el) {
            el.scrollTop = el.scrollHeight;
            // The button disappears; keep keyboard focus in the thread.
            el.focus({ preventScroll: true });
        }
        setUnseen(false);
    };
    useLayoutEffect(() => {
        const el = scroller.current;
        if (!el) return;
        if (atBottom.current || last?.direction === "outbound") el.scrollTop = el.scrollHeight;
        // Depends on the scroll position, known only after layout.
        // eslint-disable-next-line react-hooks/set-state-in-effect
        else if (last?.direction === "inbound") setUnseen(true);
        // eslint-disable-next-line react-hooks/exhaustive-deps -- runs per new last message
    }, [lastId]);
    // Screen readers hear new customer messages, not every page load.
    const [announcement, setAnnouncement] = useState("");
    const announced = useRef<string | undefined>(undefined);
    useEffect(() => {
        if (!last) return;
        if (announced.current !== undefined && announced.current !== last.id && last.direction === "inbound") {
            setAnnouncement(`New message from ${c.contact_name}: ${last.body || "attachment"}`);
        }
        announced.current = last.id;
    }, [last, c.contact_name]);

    // A date line above the first message of each day.
    const dayStarts = useMemo(() => {
        const starts = new Set<string>();
        let day = "";
        for (const m of messages) {
            const key = zonedDateKey(m.created_at, org.timezone);
            if (key !== day) starts.add(m.id);
            day = key;
        }
        return starts;
    }, [messages, org.timezone]);
    return (
        <div className="relative flex min-h-0 flex-1 flex-col">
            {unseen && (
                <Button variant="blue" className="absolute inset-x-0 bottom-3 z-10 mx-auto h-11 w-fit rounded-full shadow-lg" onClick={toBottom}>
                    <ArrowDown /> New messages
                </Button>
            )}
            <div ref={scroller} className="min-h-0 flex-1 overflow-y-auto bg-muted/20 px-3 py-4 md:px-6" role="log" aria-label={`Messages with ${c.contact_name}`} aria-live="off" tabIndex={-1}
                onScroll={(e) => {
                    const el = e.currentTarget;
                    atBottom.current = el.scrollHeight - el.scrollTop - el.clientHeight < 80;
                    if (atBottom.current && unseen) setUnseen(false);
                }}>
                <p className="sr-only" aria-live="polite">{announcement}</p>
                {list.isPending ? <div className="space-y-3">{Array.from({ length: 4 }, (_, i) => <Skeleton key={i} className={cn("h-12 w-2/3", i % 2 && "ml-auto")} />)}</div>
                    : list.isError ? <QueryError error={list.error} retry={() => list.refetch()} />
                    : (
                        <ol className="mx-auto max-w-3xl space-y-2">
                            {list.hasNextPage && (
                                <li className="pb-2 text-center">
                                    <Button variant="outline" size="sm" disabled={list.isFetchingNextPage} onClick={() => list.fetchNextPage()}>{list.isFetchingNextPage ? "Loading…" : "Load earlier messages"}</Button>
                                </li>
                            )}
                            {messages.length === 0 && <li className="py-10 text-center text-sm text-muted-foreground">No messages yet.</li>}
                            {messages.map((m) => {
                                return (
                                    <li key={m.id}>
                                        {dayStarts.has(m.id) && (
                                            <p className="my-3 text-center text-xs font-medium text-muted-foreground">
                                                {new Intl.DateTimeFormat("en-KE", { weekday: "long", day: "numeric", month: "long", timeZone: org.timezone }).format(new Date(m.created_at))}
                                            </p>
                                        )}
                                        <Bubble m={m} c={c} />
                                    </li>
                                );
                            })}
                        </ol>
                    )}
            </div>
        </div>
    );
}

const STATUS_LABEL: Record<string, string> = {
    queued: "Queued", sending: "Sending", accepted: "Sent to WhatsApp", sent: "Sent", delivered: "Delivered", read: "Read", failed: "Not delivered", unknown: "Not confirmed",
};

function StatusIcon({ status }: { status: string }) {
    const cls = "size-3.5";
    switch (status) {
        case "queued": case "sending": return <Clock className={cls} aria-hidden="true" />;
        case "accepted": case "sent": return <Check className={cls} aria-hidden="true" />;
        case "delivered": return <CheckCheck className={cls} aria-hidden="true" />;
        case "read": return <CheckCheck className={cn(cls, "text-info")} aria-hidden="true" />;
        default: return <AlertTriangle className={cn(cls, "text-danger")} aria-hidden="true" />;
    }
}

function Bubble({ m, c }: { m: Message; c: Conversation }) {
    const { org } = useOrg();
    const out = m.direction === "outbound";
    const problem = m.status === "failed" || m.status === "unknown";
    return (
        <div className={cn("flex", out ? "justify-end" : "justify-start")}>
            <div className={cn("max-w-[85%] rounded-2xl px-3.5 py-2 text-[15px] shadow-sm sm:max-w-[70%]",
                out ? "rounded-br-md border border-brand/25 bg-brand/15" : "rounded-bl-md border border-border bg-card",
                problem && "border-danger/50")}>
                {m.template_name && <p className="mb-1 text-xs font-medium text-muted-foreground">Template · {m.template_name}</p>}
                {m.media && <Attachment m={m} c={c} />}
                {m.body ? <p className="whitespace-pre-wrap break-words">{m.body}</p>
                    : !m.media && <p className="italic text-muted-foreground">{m.message_type === "unsupported" ? "This message type isn’t supported yet. Open WhatsApp on your phone to see it." : `[${m.message_type}]`}</p>}
                <p className={cn("mt-1 flex items-center justify-end gap-1 text-[11px] text-muted-foreground")}>
                    {out && m.sender_name && <span className="mr-1 truncate">{m.sender_name}</span>}
                    <time dateTime={m.created_at}>{formatTime(m.created_at, org.timezone)}</time>
                    {out && <><span title={STATUS_LABEL[m.status] ?? m.status}><StatusIcon status={m.status} /></span><span className="sr-only">{STATUS_LABEL[m.status] ?? m.status}</span></>}
                </p>
                {out && problem && <SendProblem m={m} c={c} />}
            </div>
        </div>
    );
}

function SendProblem({ m, c }: { m: Message; c: Conversation }) {
    const send = useSendText(c);
    const now = useNow();
    const win = windowState(c, now);
    const resendable = m.message_type === "text" && Boolean(m.body) && win.open;
    const label = m.status === "unknown" ? "WhatsApp didn’t confirm this message. It may or may not have arrived." : (m.error_detail || "WhatsApp couldn’t deliver this message.");
    return (
        <div className="mt-2 space-y-1.5 border-t border-danger/30 pt-2 text-xs">
            <p className="text-danger">{m.status === "unknown" ? label : m.error_detail || label}</p>
            {send.isSuccess ? <p className="text-muted-foreground">Sent again below.</p> : resendable && (m.status === "unknown" ? (
                <ConfirmButton title="Send this message again?" description="WhatsApp may already have delivered the first one, so the customer could see it twice." confirmLabel="Send again" destructive={false}
                    size="xs" onConfirm={() => send.mutateAsync(m.body).then(() => undefined)}>Send again</ConfirmButton>
            ) : (
                <Button size="xs" variant="outline" disabled={send.isPending} onClick={() => send.mutate(m.body)}>Send again</Button>
            ))}
        </div>
    );
}

function formatSize(bytes?: number) {
    if (!bytes) return "";
    return bytes < 1024 * 1024 ? `${Math.max(1, Math.round(bytes / 1024))} KB` : `${(bytes / 1024 / 1024).toFixed(1)} MB`;
}

function Attachment({ m, c }: { m: Message; c: Conversation }) {
    const { orgId } = useOrg();
    const media = m.media!;
    if (media.status === "pending") return <p className="mb-1 flex items-center gap-2 text-sm text-muted-foreground"><Clock className="size-4" aria-hidden="true" /> Downloading attachment…</p>;
    if (media.status === "failed") return <p className="mb-1 flex items-center gap-2 text-sm text-danger"><AlertTriangle className="size-4" aria-hidden="true" /> The attachment couldn’t be downloaded.</p>;
    const url = mediaUrl(orgId, c.id, m.id);
    if (media.mime_type.startsWith("image/")) {
        return (
            <a href={url} target="_blank" rel="noopener" className="mb-1 block overflow-hidden rounded-lg">
                {/* eslint-disable-next-line @next/next/no-img-element -- private, access-checked media isn't optimizable */}
                <img src={url} alt={m.body ? `Image: ${m.body}` : `Image from ${m.direction === "inbound" ? c.contact_name : "you"}`} loading="lazy" className="max-h-72 w-auto rounded-lg object-cover" />
            </a>
        );
    }
    if (media.mime_type.startsWith("audio/")) return <audio controls src={url} className="mb-1 max-w-full" />;
    if (media.mime_type.startsWith("video/")) return <video controls src={url} className="mb-1 max-h-72 max-w-full rounded-lg" />;
    return (
        <a href={url} download={media.filename || undefined} className="mb-1 flex items-center gap-3 rounded-lg border border-border bg-background/60 p-2.5 text-sm hover:bg-muted">
            <FileText className="size-8 shrink-0 text-muted-foreground" aria-hidden="true" />
            <span className="min-w-0 flex-1"><span className="block truncate font-medium">{media.filename || "Document"}</span><span className="text-xs text-muted-foreground">{formatSize(media.size)}</span></span>
            <Download className="size-4 shrink-0" aria-hidden="true" /><span className="sr-only">Download</span>
        </a>
    );
}

function Details({ c }: { c: Conversation }) {
    const { href } = useOrg();
    const now = useNow();
    const w = windowState(c, now);
    return (
        <aside aria-label="Conversation details" className="hidden w-72 shrink-0 space-y-5 overflow-y-auto border-l border-border p-5 xl:block">
            <section>
                <h3 className="text-xs font-medium uppercase tracking-wide text-muted-foreground">Contact</h3>
                <Link href={href(`/contacts/${c.contact_id}`)} className="mt-1 block font-medium hover:underline">{c.contact_name}</Link>
                <p className="text-sm text-muted-foreground">{c.customer_address}</p>
            </section>
            {c.lead_id && (
                <section>
                    <h3 className="text-xs font-medium uppercase tracking-wide text-muted-foreground">Lead</h3>
                    <Link href={href(`/leads/${c.lead_id}`)} className="mt-1 block text-sm font-medium hover:underline">Open the lead</Link>
                </section>
            )}
            <section>
                <h3 className="text-xs font-medium uppercase tracking-wide text-muted-foreground">Assigned to</h3>
                <p className="mt-1 text-sm">{c.assignee_name ?? <span className="text-warning">Unassigned</span>}</p>
            </section>
            <section>
                <h3 className="text-xs font-medium uppercase tracking-wide text-muted-foreground">Reply window</h3>
                <p className="mt-1 text-sm">
                    {w.open ? <Badge tone={w.msLeft < 2 * 3_600_000 ? "warning" : "success"}>Open · {formatLeft(w.msLeft)} left</Badge> : <Badge tone="neutral">Templates only</Badge>}
                </p>
                <p className="mt-2 text-xs text-muted-foreground">WhatsApp allows free replies for 24 hours after the customer’s last message. After that, start again with an approved template.</p>
            </section>
            <section>
                <h3 className="text-xs font-medium uppercase tracking-wide text-muted-foreground">Business number</h3>
                <p className="mt-1 text-sm">{c.business_number}</p>
            </section>
        </aside>
    );
}
