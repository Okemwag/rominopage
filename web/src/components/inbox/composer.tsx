"use client";

import { ATTACHMENT_ACCEPT, MAX_ATTACHMENT_BYTES, formatLeft, inboxKeys, renderTemplate, sendAttachment, windowState, type Conversation, type Message, type Template } from "@/components/inbox/data";
import { Field } from "@/components/forms/field";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent } from "@/components/ui/dialog";
import { Input, Select } from "@/components/ui/input";
import { useOrg } from "@/components/workspace/org-context";
import { useNow } from "@/hooks/use-now";
import { api, shouldRotateKey, unwrap } from "@/lib/api/client";
import { ApiError, errorMessage } from "@/lib/api/errors";
import { cn } from "@/lib";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { FileText, LayoutTemplate, Paperclip, SendHorizontal, X } from "lucide-react";
import { useId, useRef, useState } from "react";
import { toast } from "sonner";

/**
 * One idempotency key per message being composed: a retry of the same
 * content after a network error reuses it; edited content gets a new key,
 * so the server never answers with the earlier version.
 */
function useClientId() {
    const ref = useRef({ content: "", id: crypto.randomUUID() });
    return {
        get: (content: string) => {
            if (ref.current.content !== content) ref.current = { content, id: crypto.randomUUID() };
            return ref.current.id;
        },
        rotate: () => { ref.current = { content: "", id: crypto.randomUUID() }; },
    };
}

function useAfterSend(c: Conversation) {
    const { orgId } = useOrg();
    const queryClient = useQueryClient();
    return (e?: unknown) => {
        void queryClient.invalidateQueries({ queryKey: inboxKeys.messages(orgId, c.id) });
        void queryClient.invalidateQueries({ queryKey: ["org", orgId, "conversations"] });
        // Sending bumps the conversation's version; a policy error means its window changed.
        void queryClient.invalidateQueries({ queryKey: inboxKeys.one(orgId, c.id) });
        if (e instanceof ApiError && e.code === "MESSAGE_POLICY_VIOLATION") return;
    };
}

/** Sends a text message ("Send again" uses it too, always with a fresh key). */
export function useSendText(c: Conversation) {
    const { path } = useOrg();
    const after = useAfterSend(c);
    return useMutation({
        mutationFn: (text: string) =>
            unwrap(api.POST("/v1/organizations/{organization_id}/conversations/{conversation_id}/messages", {
                params: { path: { ...path, conversation_id: c.id } }, body: { text, client_message_id: crypto.randomUUID() },
            })),
        onSuccess: () => after(),
        onError: (e) => { after(e); toast.error(errorMessage(e)); },
    });
}

export function Composer({ c }: { c: Conversation }) {
    const { orgId, path, can } = useOrg();
    const now = useNow(30_000);
    const win = windowState(c, now);
    const after = useAfterSend(c);
    const clientId = useClientId();
    const [text, setText] = useState("");
    const [file, setFile] = useState<File | null>(null);
    const [templateOpen, setTemplateOpen] = useState(false);
    const fileInput = useRef<HTMLInputElement>(null);
    const hintId = useId();

    const send = useMutation({
        mutationFn: (): Promise<Message | null> => file
            ? sendAttachment(orgId, c.id, file, text.trim(), clientId.get(`${file.name}|${file.size}|${file.lastModified}|${text.trim()}`))
            : unwrap(api.POST("/v1/organizations/{organization_id}/conversations/{conversation_id}/messages", {
                params: { path: { ...path, conversation_id: c.id } }, body: { text: text.trim(), client_message_id: clientId.get(text.trim()) },
            })),
        onSuccess: () => { setText(""); setFile(null); clientId.rotate(); after(); },
        onError: (e) => { if (shouldRotateKey(e)) clientId.rotate(); after(e); toast.error(errorMessage(e)); },
    });

    if (!can("conversation.reply")) {
        return <p className="border-t border-border px-5 py-4 text-sm text-muted-foreground">Your role can read this conversation but not reply.</p>;
    }

    const pick = (f: File | undefined) => {
        if (!f) return;
        if (f.size > MAX_ATTACHMENT_BYTES) { toast.error("Attachments can be up to 5 MB."); return; }
        setFile(f);
    };
    const canSend = (text.trim() !== "" || file !== null) && !send.isPending;
    const submit = () => { if (canSend) send.mutate(); };

    if (!win.open) {
        return (
            <div className="border-t border-border p-3 md:p-4">
                <div className="mx-auto flex max-w-3xl flex-wrap items-center gap-3 rounded-xl border border-warning/40 bg-warning/10 p-3 text-sm">
                    <p className="min-w-0 flex-1">
                        {c.window_expires_at
                            ? <>More than 24 hours have passed since {c.contact_name} last wrote, so WhatsApp only allows an approved template. Their reply reopens the conversation.</>
                            : <>{c.contact_name} hasn’t written yet. Start the conversation with an approved template.</>}
                        {(text.trim() || file) && <span className="mt-1 block text-muted-foreground">Your unsent {file ? "attachment" : "reply"} stays here while this conversation is open, and can be sent if they write again.</span>}
                    </p>
                    <Button variant="blue" className="h-11" onClick={() => setTemplateOpen(true)}><LayoutTemplate /> Choose a template</Button>
                </div>
                <TemplateDialog c={c} open={templateOpen} onOpenChange={setTemplateOpen} />
            </div>
        );
    }

    return (
        <div className="border-t border-border p-3 md:p-4">
            <form className="mx-auto max-w-3xl" onSubmit={(e) => { e.preventDefault(); submit(); }}>
                {file && (
                    <div className="mb-2 flex items-center gap-2 rounded-lg border border-border bg-muted/40 px-3 py-2 text-sm">
                        <FileText className="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
                        <span className="min-w-0 flex-1 truncate">{file.name}</span>
                        <button type="button" className="flex size-8 items-center justify-center rounded-md hover:bg-muted" aria-label={`Remove ${file.name}`} onClick={() => setFile(null)}><X className="size-4" /></button>
                    </div>
                )}
                <div className="flex items-end gap-2">
                    <input ref={fileInput} type="file" accept={ATTACHMENT_ACCEPT} className="hidden" tabIndex={-1} aria-hidden="true" onChange={(e) => { pick(e.target.files?.[0]); e.target.value = ""; }} />
                    <Button type="button" variant="ghost" size="iconlg" className="size-11 shrink-0 hover:translate-y-0" aria-label="Attach a photo or document" onClick={() => fileInput.current?.click()}><Paperclip /></Button>
                    <Button type="button" variant="ghost" size="iconlg" className="size-11 shrink-0 hover:translate-y-0" aria-label="Send a template" onClick={() => setTemplateOpen(true)}><LayoutTemplate /></Button>
                    <label htmlFor={`${hintId}-text`} className="sr-only">{file ? "Caption" : "Message"}</label>
                    <textarea id={`${hintId}-text`} aria-describedby={hintId} rows={1} value={text} maxLength={file ? 1024 : 4096}
                        placeholder={file ? "Add a caption (optional)" : "Write a reply…"}
                        onChange={(e) => setText(e.target.value)}
                        onKeyDown={(e) => {
                            // Enter sends; Shift+Enter starts a new line (and phones keep their return key).
                            if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing && window.matchMedia("(pointer: fine)").matches) { e.preventDefault(); submit(); }
                        }}
                        onPaste={(e) => { const f = e.clipboardData.files?.[0]; if (f) { e.preventDefault(); pick(f); } }}
                        className="max-h-40 min-h-11 flex-1 resize-none rounded-xl border border-input bg-background px-3.5 py-2.5 text-[15px] [field-sizing:content] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand" />
                    <Button type="submit" variant="blue" size="iconlg" className="size-11 shrink-0" disabled={!canSend} aria-label="Send"><SendHorizontal /></Button>
                </div>
                <p id={hintId} className={cn("mt-1.5 text-xs", win.msLeft < 2 * 3_600_000 ? "text-warning" : "text-muted-foreground")}>
                    Free replies for {formatLeft(win.msLeft)} more · Shift+Enter for a new line
                </p>
            </form>
            <TemplateDialog c={c} open={templateOpen} onOpenChange={setTemplateOpen} />
        </div>
    );
}

/** Choosing a template and filling its values, with a live preview. */
export function TemplateFields({ templates, value, onChange }: {
    templates: Template[];
    value: { key: string; params: string[] };
    onChange: (v: { key: string; params: string[] }) => void;
}) {
    const selected = templates.find((t) => `${t.name}|${t.language}` === value.key);
    return (
        <div className="space-y-4">
            <Field label="Template" required hint={templates.length === 0 ? "No approved templates yet. Create them in WhatsApp Manager, then refresh them in Settings → WhatsApp." : undefined}>
                {(p) => (
                    <Select {...p} value={value.key} onChange={(e) => {
                        const t = templates.find((x) => `${x.name}|${x.language}` === e.target.value);
                        onChange({ key: e.target.value, params: Array.from({ length: t?.params ?? 0 }, () => "") });
                    }}>
                        <option value="">Choose…</option>
                        {templates.map((t) => <option key={`${t.name}|${t.language}`} value={`${t.name}|${t.language}`}>{t.name.replace(/_/g, " ")} ({t.language})</option>)}
                    </Select>
                )}
            </Field>
            {selected && value.params.map((v, i) => (
                <Field key={i} label={`Value {{${i + 1}}}`} required>
                    {(p) => <Input {...p} value={v} maxLength={1024} onChange={(e) => onChange({ ...value, params: value.params.map((x, j) => (j === i ? e.target.value.replace(/[\n\t]/g, " ") : x)) })} />}
                </Field>
            ))}
            {selected && (
                <div>
                    <p className="text-xs font-medium text-muted-foreground">Preview</p>
                    <p className="mt-1 whitespace-pre-wrap rounded-xl border border-brand/25 bg-brand/10 p-3 text-sm">{renderTemplate(selected.body, value.params)}</p>
                </div>
            )}
        </div>
    );
}

export function templateInput(templates: Template[], value: { key: string; params: string[] }) {
    const t = templates.find((x) => `${x.name}|${x.language}` === value.key);
    if (!t) return undefined;
    return { name: t.name, language: t.language, params: value.params.map((p) => p.trim()) };
}

function TemplateDialog({ c, open, onOpenChange }: { c: Conversation; open: boolean; onOpenChange: (o: boolean) => void }) {
    const { orgId, path } = useOrg();
    const after = useAfterSend(c);
    const clientId = useClientId();
    const [value, setValue] = useState({ key: "", params: [] as string[] });
    const templates = useQuery({
        queryKey: inboxKeys.templates(orgId, c.id),
        queryFn: () => unwrap(api.GET("/v1/organizations/{organization_id}/conversations/{conversation_id}/templates", { params: { path: { ...path, conversation_id: c.id } } })),
        enabled: open,
    });
    const body = templateInput(templates.data ?? [], value);
    const ready = body && body.params.every((p) => p !== "");
    const send = useMutation({
        mutationFn: () => unwrap(api.POST("/v1/organizations/{organization_id}/conversations/{conversation_id}/messages", {
            params: { path: { ...path, conversation_id: c.id } }, body: { template: body!, client_message_id: clientId.get(JSON.stringify(body)) },
        })),
        onSuccess: () => { clientId.rotate(); after(); setValue({ key: "", params: [] }); onOpenChange(false); toast.success("Template sent."); },
        onError: (e) => { if (shouldRotateKey(e)) clientId.rotate(); after(e); toast.error(errorMessage(e)); },
    });
    return (
        <Dialog open={open} onOpenChange={onOpenChange}>
            <DialogContent title="Send a template" description={`Approved WhatsApp templates can be sent to ${c.contact_name} at any time.`}>
                {templates.isPending ? <p className="text-sm text-muted-foreground">Loading templates…</p>
                    : templates.isError ? <p role="alert" className="text-sm text-danger">{errorMessage(templates.error)}</p>
                    : <TemplateFields templates={templates.data} value={value} onChange={setValue} />}
                <div className="mt-6 flex justify-end gap-2">
                    <Button variant="outline" onClick={() => onOpenChange(false)}>Cancel</Button>
                    <Button variant="blue" disabled={!ready || send.isPending} onClick={() => send.mutate()}>{send.isPending ? "Sending…" : "Send template"}</Button>
                </div>
            </DialogContent>
        </Dialog>
    );
}
