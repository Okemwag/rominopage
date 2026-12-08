"use client";

import { z } from "zod";
import { OFFLINE_REFETCH_MS, useLiveConnected } from "@/components/workspace/live-updates";
import { useOrg } from "@/components/workspace/org-context";
import { api, unwrap, type Schemas } from "@/lib/api/client";
import { toApiError } from "@/lib/api/errors";
import { useQuery } from "@tanstack/react-query";

export type Conversation = Schemas["Conversation"];
export type Message = Schemas["Message"];
export type Template = Schemas["Template"];

/**
 * Query keys. Everything inbox-related sits under ["org", id, "conversations"]
 * or ["org", id, "messages", conversationId], which the live-updates stream
 * invalidates.
 */
export const inboxKeys = {
    list: (orgId: string, filters: Record<string, unknown>) => ["org", orgId, "conversations", "list", filters] as const,
    counts: (orgId: string) => ["org", orgId, "conversations", "counts"] as const,
    one: (orgId: string, id: string) => ["org", orgId, "conversation", id] as const,
    messages: (orgId: string, id: string) => ["org", orgId, "messages", id] as const,
    templates: (orgId: string, id: string) => ["org", orgId, "conversation", id, "templates"] as const,
};

export function useInboxCounts() {
    const { orgId, path, can } = useOrg();
    const live = useLiveConnected();
    return useQuery({
        queryKey: inboxKeys.counts(orgId),
        queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/conversations/counts", { params: { path } })),
        enabled: can("conversation.read"),
        // The stream keeps this fresh; polling is the fallback if it drops.
        refetchInterval: live ? 120_000 : OFFLINE_REFETCH_MS,
    });
}

/** Free-form replies are allowed until the window closes (24 h after the customer last wrote). */
export function windowState(c: Pick<Conversation, "window_expires_at">, now: number): { open: boolean; msLeft: number } {
    if (!c.window_expires_at) return { open: false, msLeft: 0 };
    const left = new Date(c.window_expires_at).getTime() - now;
    return { open: left > 0, msLeft: Math.max(0, left) };
}

export function formatLeft(ms: number): string {
    const minutes = Math.floor(ms / 60_000);
    if (minutes < 60) return `${minutes} min`;
    const hours = Math.floor(minutes / 60);
    return `${hours} h ${minutes % 60} min`;
}

/**
 * Sends an attachment (multipart), which openapi-fetch's JSON typing doesn't
 * cover. Returns null when the API accepted it but the reply isn't the
 * expected shape: the message went out, and the thread refetch shows it.
 */
export async function sendAttachment(orgId: string, conversationId: string, file: File, caption: string, clientMessageId: string): Promise<Message | null> {
    const form = new FormData();
    form.set("file", file);
    if (caption) form.set("text", caption);
    form.set("client_message_id", clientMessageId);
    const res = await fetch(`/api/v1/organizations/${orgId}/conversations/${conversationId}/messages`, { method: "POST", body: form, credentials: "same-origin" });
    const json = await res.json().catch(() => null);
    if (!res.ok) throw toApiError(res.status, json);
    const parsed = sentMessage.safeParse(json);
    return parsed.success ? (parsed.data.data as Message) : null;
}

const nullableString = z.string().nullable();
/** The API's Message (backend/internal/conversation/conversation.go). */
export const messageSchema = z.object({
    id: z.string(),
    conversation_id: z.string(),
    direction: z.enum(["inbound", "outbound"]),
    message_type: z.string(),
    body: z.string(),
    status: z.string(),
    sender_name: nullableString,
    template_name: nullableString,
    media: z.object({ mime_type: z.string(), filename: z.string().optional(), size: z.number().optional(), status: z.string() }).nullable(),
    error_code: nullableString,
    error_detail: nullableString,
    created_at: z.string(),
    sent_at: nullableString,
    delivered_at: nullableString,
    read_at: nullableString,
});

const sentMessage = z.object({ data: messageSchema });

export function mediaUrl(orgId: string, conversationId: string, messageId: string): string {
    return `/api/v1/organizations/${orgId}/conversations/${conversationId}/messages/${messageId}/media`;
}

/** Fills a template body's {{n}} placeholders for the preview. */
export function renderTemplate(body: string, params: string[]): string {
    return body.replace(/\{\{\s*(\d+)\s*\}\}/g, (match, n: string) => params[Number(n) - 1]?.trim() || match);
}

export const ATTACHMENT_ACCEPT = "image/jpeg,image/png,application/pdf,.doc,.docx,.xls,.xlsx,.txt";
export const MAX_ATTACHMENT_BYTES = 5 * 1024 * 1024;
