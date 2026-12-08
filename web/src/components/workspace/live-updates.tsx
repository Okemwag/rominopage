"use client";

import { useOrg } from "@/components/workspace/org-context";
import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useSyncExternalStore } from "react";

/** Event types the API streams (ADR 0008 §9). Events carry IDs only. */
type StreamEvent = { type: string; resource_type: string; resource_id: string; data?: { conversation_id?: string } };

/**
 * Keeps the workspace live: one EventSource per open workspace, turning
 * server events into cache invalidations. After a dropped connection the
 * browser reconnects with Last-Event-ID, so missed events are replayed.
 */
// Whether the stream is connected, for queries that poll while it isn't.
let connected = false;
const listeners = new Set<() => void>();
function setConnected(value: boolean) {
    if (value === connected) return;
    connected = value;
    for (const l of listeners) l();
}

/** True while live updates arrive; inbox queries poll when it's false. */
export function useLiveConnected() {
    return useSyncExternalStore((cb) => { listeners.add(cb); return () => listeners.delete(cb); }, () => connected, () => false);
}

/** How often inbox data is refetched while live updates are down. */
export const OFFLINE_REFETCH_MS = 30_000;

export function LiveUpdates() {
    const { orgId } = useOrg();
    const queryClient = useQueryClient();

    useEffect(() => {
        if (typeof EventSource === "undefined") return;
        let source: EventSource | undefined;
        let retry: ReturnType<typeof setTimeout> | undefined;
        let failures = 0;
        let stopped = false;
        // Bursts (a webhook with several messages) collapse into one refetch per key.
        const pending = new Map<string, unknown[]>();
        let timer: ReturnType<typeof setTimeout> | undefined;
        const invalidate = (key: unknown[]) => {
            pending.set(JSON.stringify(key), key);
            timer ??= setTimeout(() => {
                timer = undefined;
                for (const k of pending.values()) void queryClient.invalidateQueries({ queryKey: k });
                pending.clear();
            }, 250);
        };
        const handle = (e: MessageEvent<string>) => {
            let ev: StreamEvent;
            try { ev = JSON.parse(e.data) as StreamEvent; } catch { return; }
            switch (ev.type) {
                case "conversation.updated":
                    invalidate(["org", orgId, "conversations"]);
                    invalidate(["org", orgId, "conversation", ev.resource_id]);
                    break;
                case "message.created":
                case "message.updated":
                    if (ev.data?.conversation_id) invalidate(["org", orgId, "messages", ev.data.conversation_id]);
                    invalidate(["org", orgId, "conversations"]);
                    break;
                case "notification.created":
                    invalidate(["org", orgId, "notifications"]);
                    break;
            }
        };
        const types = ["conversation.updated", "message.created", "message.updated", "notification.created"];
        // EventSource retries dropped connections itself, but gives up for
        // good after an HTTP error (an API restart answers 502). Then open a
        // new one with backoff and refetch what may have been missed.
        const connect = () => {
            const es = new EventSource(`/api/v1/organizations/${orgId}/events`);
            source = es;
            for (const t of types) es.addEventListener(t, handle as EventListener);
            es.onopen = () => {
                setConnected(true);
                if (failures > 0) {
                    invalidate(["org", orgId, "conversations"]);
                    invalidate(["org", orgId, "conversation"]);
                    invalidate(["org", orgId, "messages"]);
                    invalidate(["org", orgId, "notifications"]);
                }
                failures = 0;
            };
            es.onerror = () => {
                setConnected(false);
                if (es.readyState !== EventSource.CLOSED || stopped) return;
                failures++;
                retry = setTimeout(connect, Math.min(30_000, 1000 * 2 ** Math.min(failures, 5)));
            };
        };
        connect();
        return () => {
            stopped = true;
            setConnected(false);
            source?.close();
            if (retry) clearTimeout(retry);
            if (timer) clearTimeout(timer);
        };
    }, [orgId, queryClient]);

    return null;
}
